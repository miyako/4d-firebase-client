# FirebaseTools 4D Component — Complete Developer Specification

**Status:** Normative implementation specification  
**Revision:** 1.1 (consolidated from the attached proposals)  
**Date:** 30 December 2026  
**Repository / component / package:** `firebase-tools`  
**4D class-store namespace:** `FirebaseTools`  
**Protocol:** 1  
**Primary implementation:** Go agent + pinned official Firebase CLI executable  
**Target host:** 4D 21 LTS and later

This document is the developer handoff and single source of truth. Requirements using
**MUST**, **MUST NOT**, **SHOULD**, **SHOULD NOT**, and **MAY** are normative.
The attached proposals were reviewed and consolidated. Where they conflict, the
decisions below govern; do not combine incompatible alternatives or silently change
the architecture.

## Consolidation decisions

1. **Architecture:** use a CLI-backed 4D component, not a native 4D plug-in.
   4D launches one bundled `firebase-agent`; the agent supervises the pinned,
   official Firebase CLI for finite commands and owns RTDB streaming.
2. **Realtime transport:** use the documented Realtime Database REST streaming
   (SSE) API in the Go agent. Do not use a Node.js SSE helper, an undocumented
   WebSocket protocol, or a CLI polling loop.
3. **Implementation language:** ship one Go implementation for the agent
   (standard library only, CGO disabled). Do not ship competing Rust, Go, and
   Node implementations.
4. **Upstream CLI:** bundle the upstream standalone Firebase CLI as an immutable,
   hash-verified asset. Do not silently fall back to a system `firebase` on PATH,
   npm, or a runtime download. The adoption gates are release blockers.
5. **Public API:** use the `FirebaseTools` namespace and the `Tools`,
   `Projects`, `Apps`, `Database`, `Firestore`, `Functions`, `Auth`,
   `RemoteConfig`, `Extensions`, `RealtimeClient`, and `Subscription` facades
   defined below. Generic process execution remains internal (`_CLI`,
   `_Process`, `_Agent`, etc.).
6. **Authentication:** finite CLI operations use an isolated profile and
   supported service-account / Application Default Credentials flow. Realtime
   supports service-account credentials and Firebase Auth ID-token / refresh
   token flows as specified in section 10. Legacy database secrets and
   `FIREBASE_TOKEN` are not supported.
7. **Scope:** v1 is database-centric. The release catalog in section 6 is
   authoritative. Deploy, hosting, emulator lifecycle, interactive login,
   Firestore CRUD, and arbitrary CLI passthrough are not part of v1.
8. **Platform promise:** 4D 21 LTS+, macOS universal agent, Windows x64 agent.
   Windows ARM64 is unsupported. The upstream asset must independently pass
   architecture and signing gates before packaging.
9. **Safety model:** destructive methods require explicit host confirmation;
   every operation has bounded input/output, explicit timeouts, redaction,
   and structured errors. Writes are never automatically retried.
10. **Source precedence:** the attached `meta.md` proposal supplies the
    most complete normative protocol, security, catalog, and release model.
    Strong compatible details from the Claude, Gemini, GPT, and Grok proposals
    are retained through the class API, worker lifecycle, REST/SSE behavior,
    test fixtures, and acceptance requirements. Conflicting alternatives are
    intentionally not merged.

## Developer execution rule

Implement in the phases and gates specified below. Do not begin feature coding
until adoption gates G1–G8 pass and the evidence is committed. If an upstream
CLI flag, output envelope, binary architecture, signature, or 4D worker behavior
does not match this document, stop and amend the specification with evidence.
Do not guess, silently substitute a different executable, or mark an untested
platform as supported.

---

# firebase-tools 4D Component: Implementation Specification

Status: normative draft for implementation
Version of this specification: 1.0
Date: 2026-12-30
Repository: `firebase-tools`
Component namespace: `FirebaseTools`
Agent CLI basename: `firebase-agent`
Upstream executable basename: `firebase` on macOS, `firebase.exe` on Windows

## 0. How to read this document

### 0.1 Normative language

MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are normative. A requirement with an
identifier such as `FIN-014` is testable. Where this document and a reference
implementation disagree, this document wins until amended. Where this document
states an upstream `firebase-tools` flag, section 3 gate G7 requires the
implementer to verify it against the pinned binary's own `--help` output before
writing catalog code. A discrepancy stops work on that command until this
document or the catalog is amended. Guessing a flag is a defect.

### 0.2 Decisions taken

The sketch left five decisions open. This specification resolves them as
follows. Changing any of them requires amending this section first.

| ID | Decision | Resolution |
| --- | --- | --- |
| D1 | Identity | Repository `firebase-tools`, namespace `FirebaseTools`, agent `firebase-agent` |
| D2 | Bundling | Bundle the pinned upstream standalone binary, subject to gates G1 to G6. If a gate fails, stop and re-scope. Do not silently ship an agent-only component under this name |
| D3 | Auth | Service account and Firebase Auth ID token are both v1. Refresh-token exchange is v1. Legacy database secret and `FIREBASE_TOKEN` are rejected |
| D4 | 4D floor | 4D 21 LTS and later. Project `compatibilityVersion` 2100. Compiler pin is the free macOS ARM64 tool4d 21.1 pin used by the dashboard reference |
| D5 | Scope | Database-centric. Deploy, serve, emulators, login and init are out of scope for every release defined here |

### 0.3 Reference implementations

These are pattern sources, not code to copy blindly. Each rule taken from them
is restated normatively in this document.

- Template: https://github.com/miyako/4d-component-template
  CLI-backed component structure, `_CLI` and `_Process` classes, protocol 1
  finite JSON contract, Build / CI workflow contract,
  prefix-free component versions, acceptance evidence model.
- Dashboard: https://github.com/miyako/dashboard
  Long-running Go agent, NDJSON frames with epoch and sequence, cooperative
  callback worker, generation-bound facade, `stop()` and `terminate()`
  semantics, debug-log padding defence, separately installed `workers`
  support component.
- QuickDraw external-asset adaptation, as described in the template family:
  pinned upstream release asset in `cli/asset-lock.json`, byte-for-byte copy,
  runtime hash verification, no re-signing, no PATH discovery, no runtime
  download, translated execution reported separately from native execution.

### 0.4 External references

- Firebase CLI commands and authentication:
  https://github.com/firebase/firebase-tools
- Firebase Realtime Database REST retrieving data and streaming:
  https://firebase.google.com/docs/database/rest/retrieve-data
- Firebase Realtime Database REST authentication:
  https://firebase.google.com/docs/database/rest/auth
- Firebase Auth import and export with the CLI:
  https://firebase.google.com/docs/auth/admin/import-users
- 4D SystemWorker class:
  https://developer.4d.com/docs/API/SystemWorkerClass

## 1. Product definition

### 1.1 What this component is

`GEN-001` The component MUST be a CLI-backed 4D component. Host code calls
component classes. Component classes launch bundled native executables through
`4D.SystemWorker`. It MUST NOT be a native 4D plug-in and MUST NOT contain,
load or deploy a plug-in inside the component.

`GEN-002` The component has two planes:

1. Finite plane. Synchronous, closed-catalog wrapping of the pinned upstream
   `firebase` executable, supervised by the component's own Go agent.
2. Realtime plane. Asynchronous Realtime Database subscription implemented by
   the Go agent speaking REST streaming (Server-Sent Events) directly. The
   upstream CLI has no subscribe command, so this plane MUST NOT be described
   as wrapping one.

`GEN-003` The component MUST NOT expose an arbitrary argv passthrough, shell
execution, or a generic `run` method.

### 1.2 Goals

- Give 4D host code a class-based, typed-by-convention API for a defined subset
  of Firebase CLI operations, with deterministic result and error objects.
- Give 4D host code realtime Realtime Database subscriptions with explicit
  lifecycle, resync semantics and backpressure behaviour.
- Ship as one Dependency Manager installable component ZIP containing both
  executables for macOS universal and Windows x64.
- Fail closed on missing, mismatched or unverifiable executables.
- Never leak credentials or tokens into argv, logs, status objects or the 4D
  debug log.

### 1.3 Non-goals

The following are out of scope. Implementing any of them requires a new
specification section, not a catalog addition.

- `login`, `logout`, `login:ci`, `login:add`, `login:list`, `login:use`:
  interactive and browser-driven. Authentication is by service account,
  Application Default Credentials already present in the profile folder, ID
  token, or refresh token.
- `init`, `use`, `open`, `help`: interactive or host-project mutation.
- `deploy`, `serve`, `emulators:start`, `emulators:exec`,
  `setup:emulators:*`: long-running, child-process spawning, port binding,
  emulator downloads, Java runtime dependency.
- `projects:create`, `projects:addfirebase`, `apps:create`,
  `database:instances:create`: provisioning and billing side effects.
- `firestore:delete`, `hosting:disable`, `database:profile`: destructive or
  file-producing long operations not needed by the target use case.
- `auth:import`: its hash parameters would have to travel in upstream argv,
  where any local process list can read them. Out of scope until upstream
  offers a file or environment channel.
- Firestore document CRUD, Cloud Storage, Cloud Messaging, Data Connect,
  App Hosting, Extensions install and configure, Remote Config publish.
  These are SDK or deploy surfaces, not this component.
- The undocumented Realtime Database WebSocket wire protocol. Only documented
  REST streaming is used.
- Windows ARM64 native execution. x64 emulation is not a supported promise.
- Automatic retry of any write operation.

### 1.4 Releases defined by this specification

| Release | Contents |
| --- | --- |
| 0.1.0 | Finite: version, capabilities, projects list, apps list and sdkconfig, full database group. Realtime: subscribe, unsubscribe, materialization, both auth models |
| 0.2.0 | Finite additions: firestore indexes, functions list and log, remoteconfig get and versions list, extensions list and info, auth export |
| 0.3.0 | Finite additions behind destructive confirmation: remoteconfig rollback. Nothing else is pre-approved |

`GEN-004` A release MUST NOT claim a command that is not in the inventory in
section 6 for that release.

## 2. Architecture

### 2.1 Executables

| Executable | Origin | Language | Targets | Signed by |
| --- | --- | --- | --- | --- |
| `firebase-agent` / `firebase-agent.exe` | This repository, `cli/` | Go, standard library only | macOS universal (x86_64 + arm64), Windows x64 | Component signing policy |
| `firebase` / `firebase.exe` | Upstream `firebase-tools` standalone release asset | Upstream | As shipped, verified by gate G1 | Upstream only. MUST NOT be re-signed, stripped, patched or renamed internally |

`ARCH-001` Both executables MUST live side by side in
`Resources/bin/macOS/` and `Resources/bin/Windows/` inside the component
package.

`ARCH-002` The agent MUST locate the upstream executable as a sibling of its
own executable file, by exact basename for the platform. It MUST NOT search
PATH, the current directory, the host project, or any registry or preference.

`ARCH-003` 4D code MUST launch only the agent. 4D code MUST NOT launch the
upstream executable directly. The agent is the single supervisor for finite
commands and the single owner of realtime connections.

Rationale: `4D.SystemWorker` takes a command-line Text, not an argv
Collection. Launching only the agent with a fixed subcommand means no user
data, path, token or JSON payload ever enters a command line. The agent
receives everything else on stdin and builds upstream argv as a real array.

### 2.2 Trust boundaries

- Host 4D code is trusted to supply options, but every option is validated as
  if untrusted, because host code commonly forwards user input.
- The agent is trusted code from this repository.
- The upstream executable is pinned and hash-verified, but its stdout, stderr
  and exit behaviour are untrusted input and MUST be bounded, parsed
  defensively and redacted.
- Network responses from Firebase endpoints are untrusted input. Sizes,
  redirects, event names and JSON structure MUST be validated.
- Credentials files are read only by the agent. 4D code MUST NOT read, parse
  or log a service account private key.

### 2.3 Repository layout

```
firebase-tools/
  AGENTS.md
  README.md
  LICENSE
  package.json                  name and version metadata, tool4d pin
  template.json                 initialization and release identity
  release-policy.json           signing policy
  support-components.json       pinned workers support component
  workflow-contract.json
  contracts/
    README.md
    finite-request.schema.json
    finite-result.schema.json
    agent-frames.schema.json
    host-events.schema.json
    command-catalog.json
    error-codes.json
    asset-lock.schema.json
    upstream-help/              captured --help from the pinned binary
  cli/
    asset-lock.json             upstream pin, section 15.2
    go.mod
    main.go                     dispatch: exec, serve, --version, inspect
    protocol.go                 frame types, validation, bounds
    redact.go                   secret redaction
    catalog.go                  closed command catalog, argv builders
    exec.go                     upstream supervision, envelope normalization
    env.go                      child environment and profile layout
    auth.go                     service account JWT, token cache, refresh
    realtime.go                 SSE client, reconnect, subscription registry
    sse.go                      Server-Sent Events parser
    tree.go                     put and patch materialization
    validate.go                 project, path, URL and option validation
    *_test.go
  component/firebase-tools/
    Project/
      firebase-tools.4DProject
      Sources/
        Classes/
          _CLI.4dm
          _Process.4dm
          _Agent.4dm
          _Context.4dm
          _Validate.4dm
          Tools.4dm
          Projects.4dm
          Apps.4dm
          Database.4dm
          Firestore.4dm
          Functions.4dm
          Auth.4dm
          RemoteConfig.4dm
          Extensions.4dm
          RealtimeClient.4dm
          Subscription.4dm
        Methods/
          _CaptureError.4dm
      Sources/dependencies.json   declares the workers support component
    Documentation/Classes/        one .md per public class, section 17
    Resources/
      bin/macOS/firebase-agent
      bin/macOS/firebase
      bin/Windows/firebase-agent.exe
      bin/Windows/firebase.exe
      licenses/firebase-tools/macos/...
      licenses/firebase-tools/windows/...
      logo.png
      logo.svg
  assets/                         icon sources
  scripts/                        initialize, import upstream, build, accept
  tests/
    cli-contract.json             finite vectors
    fakefirebase/                 Go stub used as upstream in tests
    sse-fixtures/                 recorded event streams
    host/contract.json            host assertion registry
    host/                         source and compiled host fixtures
  tooling/compiler/               Compile project driver
  .github/workflows/
    build.yml
    ci.yml
```

`ARCH-004` The component, project, catalog and release ZIP names MUST equal
the repository basename, `firebase-tools`. The namespace `FirebaseTools` is
independent and is declared as the component class store name in settings.

`ARCH-005` The only support component dependency is `workers`, pinned in
`support-components.json` with release archive URL, source tag and SHA256,
following the dashboard pattern. The `tcp` support component MUST NOT be
declared; the agent opens no listening socket. Dependency Manager resolves
the declared dependency. Manual `Components/` installation MUST be documented
as requiring both `.4dbase` packages, because 4D ignores nested dependency
declarations on that path.

## 3. Adoption gates

No feature code is written until G1 to G7 pass with recorded evidence in
`contracts/adoption-gates.md`. Each gate is pass or fail. There is no
conditional pass.

| Gate | Check | Pass condition |
| --- | --- | --- |
| G1 Architecture | `file` and `lipo -verify_arch` on the pinned `firebase-tools-macos` asset; PE header check on `firebase-tools-win.exe` | macOS asset contains both x86_64 and arm64, or this specification is amended to a single-architecture promise with Rosetta reported as translated. Windows asset is x64 |
| G2 Signing | `codesign --verify --deep --strict` and `spctl --assess` on macOS; Authenticode verification on Windows | Both upstream signatures valid and attributable to the upstream publisher. If either is absent, bundling stops |
| G3 Size | Byte size of both assets and of the assembled component ZIP | Recorded in the gate file and accepted explicitly by the maintainer. No implicit acceptance |
| G4 Licenses | Upstream LICENSE and embedded runtime notices for both assets | Complete notice set identified and committed under `Resources/licenses/`. Legal review recorded |
| G5 Profile isolation | Run `projects:list --json` and `login:list` equivalents with the agent environment from section 7.6 on both platforms; snapshot the real home directory before and after | Upstream writes only inside the supplied profile folder. Any write outside is a fail until the environment mapping is corrected |
| G6 JSON envelope | Run every 0.1.0 catalog command against a disposable Firebase project with `--json --non-interactive`; capture stdout, stderr and exit code | Every command emits one parseable JSON envelope on stdout, prompts never appear, and the envelope shape matches section 7.5. Commands that emit plain text are reclassified `outputKind: text` in the catalog or removed |
| G7 Help capture | Capture `firebase --help` and `firebase <command> --help` for every catalog command from the pinned binary into `contracts/upstream-help/` | Every flag used in section 6 exists with the documented arity. Discrepancies amend section 6 before coding |
| G8 Realtime transport | Subscribe to a disposable database with service account auth and with ID token auth; mutate data; revoke the token; tighten rules | Initial `put`, delta `put`, `patch`, `keep-alive`, `auth_revoked` and `cancel` all observed and recorded as fixtures with secrets removed |

## 4. Identity, versioning and platforms

`VER-001` Component versions and tags are prefix-free SemVer: `0.1.0`, never
`v0.1.0`. The version in `template.json`, `package.json`, the release tag and
the agent `--version` response MUST agree exactly.

`VER-002` The upstream version is independent and always written with its
upstream `v` prefix, for example `v15.22.1`, in `cli/asset-lock.json`,
capabilities output and documentation. Component version and upstream version
MUST never be conflated.

`VER-003` Protocol version is the integer `1` in every frame and result.
Unknown protocol versions MUST be rejected, not negotiated down.

| Surface | Specification |
| --- | --- |
| 4D host | 21 LTS and later. `compatibilityVersion` 2100 |
| Host installation | Dependency Manager GitHub dependency, or manual `Components/` copy including `workers` |
| macOS agent | Universal x86_64 + arm64, minimum macOS follows the 4D host requirement |
| Windows agent | x64, static, no runtime dependency |
| macOS upstream | As verified by G1 |
| Windows upstream | x64 |
| Windows ARM64 | Unsupported. No native artifact, no emulation promise |
| Go | Source minimum 1.23, CI pin recorded in `template.json`, standard library only, CGO disabled |
| Python tooling | 3.10 or later locally, CI pin recorded in `template.json` |

`VER-004` Host code selects the target explicitly, following the template
convention. Valid target values are exactly `macOS-universal` and
`Windows-x64`. There is no auto-detection fallback that guesses.

## 5. Host API

All public classes live in the `FirebaseTools` namespace. Internal classes use
the underscore prefix, which is a convention only; 4D shares classes through
the namespace, so documentation MUST state that underscore classes are not
supported host API.

### 5.1 Result and error objects

`API-001` Every finite method returns a result Object and MUST NOT throw,
alert, or install a global error handler. Programmer errors such as invalid
options return the same result shape as runtime errors.

Success:

```json
{
  "ok": true,
  "command": "database.get",
  "value": { },
  "valueKind": "json",
  "exitCode": 0,
  "stdout": "",
  "stderr": "",
  "stdoutTruncated": false,
  "stderrTruncated": false,
  "durationMs": 412,
  "upstreamVersion": "v15.22.1",
  "agentVersion": "0.1.0"
}
```

Failure:

```json
{
  "ok": false,
  "command": "database.get",
  "error": {
    "code": "firebase_error",
    "message": "Permission denied",
    "details": { "upstreamStatus": "error" }
  },
  "exitCode": 1,
  "stdout": "",
  "stderr": "",
  "stdoutTruncated": false,
  "stderrTruncated": false,
  "durationMs": 388,
  "upstreamVersion": "v15.22.1",
  "agentVersion": "0.1.0"
}
```

`API-002` `value` MUST be the last property constructed in a success result
object, and `error.details` the last in a failure result, so that payload data
sits beyond the argument prefix recorded by the 4D debug log. See section
12.3.

`API-003` `stdout` contains only non-envelope diagnostic lines emitted by
upstream outside its JSON envelope, redacted and capped at 64 KiB. It MUST NOT
duplicate the payload already present in `value`. For commands classified
`sensitive` in the catalog, `stdout` MUST be the empty string and
`stdoutRedacted` MUST be true. `stderr` is redacted and capped at 64 KiB.
Nonempty stderr alone MUST NOT make a result a failure.

`API-004` Error codes are a closed set defined in `contracts/error-codes.json`
and section 7.7. Host code may switch on `error.code`. `error.message` is
human-readable, redacted, and MUST NOT be parsed by host code.
`error.details` is optional, structured, and MUST NOT contain secrets, tokens,
credentials file contents, or full request URLs with query strings.

### 5.2 Tools facade and context

```4d
var $target : Text
$target:="macOS-universal"
If (Is Windows)
	$target:="Windows-x64"
End if

var $fb : cs.FirebaseTools.Tools
$fb:=cs.FirebaseTools.Tools.new($target; {\
	project: "my-project"; \
	cwd: Folder(fk database folder).folder("firebase"); \
	profile: Folder(fk user preferences folder).folder("firebase-tools"); \
	credentials: File("/path/to/service-account.json"); \
	timeoutMs: 30000})
```

Constructor: `Tools.new($target : Text; $options : Object)`

| Option | Type | Required | Rule |
| --- | --- | --- | --- |
| `project` | Text | For project-scoped commands | Firebase project ID, section 11.1. Commands that do not need a project MUST NOT require it |
| `cwd` | 4D.Folder | Yes | Must exist. Upstream runs here and may read `firebase.json` and `.firebaserc`. The component MUST NOT create or modify files in `cwd` except explicit output files requested by the host |
| `profile` | 4D.Folder | Yes | Agent creates it if absent. All upstream config and cache state is redirected here, section 7.6. MUST NOT be inside the component package |
| `credentials` | 4D.File | No | Service account key file. Only its path is passed to the agent. If absent, Application Default Credentials in the profile are used |
| `account` | Text | No | Upstream account selector, passed as `--account`. Validated as an email-shaped string, section 11.5 |
| `timeoutMs` | Integer | No | Default per-command timeout override. Bounded 1000 to 600000 |
| `proxy` | Object | No | `{https : Text; http : Text; noProxy : Text}`. URLs validated, credentials in proxy URLs are redacted from all output |
| `debug` | Boolean | No | Default false. When true, agent diagnostics on stderr are preserved in `stderr`. Secrets are still redacted. Upstream `--debug` MUST NOT be passed, because it logs request headers |

`API-005` The constructor MUST NOT launch any process, touch the network, or
verify executable hashes. Verification is lazy on first use and cached per
instance, section 14.2.

`API-006` Group accessors are computed properties returning group objects
bound to the same context:

```4d
$fb.projects   // cs.FirebaseTools.Projects
$fb.apps       // cs.FirebaseTools.Apps
$fb.database   // cs.FirebaseTools.Database
$fb.firestore  // cs.FirebaseTools.Firestore
$fb.functions  // cs.FirebaseTools.Functions
$fb.auth       // cs.FirebaseTools.Auth
$fb.remoteConfig // cs.FirebaseTools.RemoteConfig
$fb.extensions // cs.FirebaseTools.Extensions
```

Each group object MAY also be constructed directly with the same
`($target; $options)` signature. Both paths MUST behave identically.

`API-007` `Tools.version()` returns a result whose value is
`{agent : Text; upstream : Text; protocol : Integer; catalog : Integer}`.
It MUST be answered by the agent without invoking upstream, using the version
recorded at packaging time, then confirmed against the upstream binary hash.
A separate `Tools.verify()` MUST invoke `firebase --version` through the
finite plane and fail with `asset_mismatch` if the reported version differs
from the lock.

`API-008` `Tools.capabilities()` returns a result whose value lists the
catalog command identifiers available in this build, the target, both
versions, protocol version, and realtime limits from section 8.6. Host code
MUST be able to feature-test from this object alone.

### 5.3 Finite method signatures

All methods return the result Object of section 5.1. `$options` is always
optional and always the last parameter. Unknown option keys MUST be rejected
with `invalid_arguments`, never ignored.

Projects:

```4d
Function list($options : Object) : Object
```

Apps:

```4d
Function list($platform : Text; $options : Object) : Object
// $platform: "IOS", "ANDROID", "WEB", or "" for all
Function sdkConfig($platform : Text; $appId : Text; $options : Object) : Object
// options: {outputFile : 4D.File; overwrite : Boolean}
```

Database:

```4d
Function get($path : Text; $options : Object) : Object
// options: {instance : Text; shallow : Boolean;
//           orderBy : Text; orderByKey : Boolean; orderByValue : Boolean;
//           limitToFirst : Integer; limitToLast : Integer;
//           startAt : Variant; endAt : Variant; equalTo : Variant;
//           outputFile : 4D.File; overwrite : Boolean; timeoutMs : Integer}
Function set($path : Text; $value : Variant; $options : Object) : Object
// options: {instance : Text; disableTriggers : Boolean;
//           force : Boolean; confirmProject : Text; confirmRoot : Boolean}
Function push($path : Text; $value : Variant; $options : Object) : Object
// options: {instance : Text; disableTriggers : Boolean}
Function update($path : Text; $value : Object; $options : Object) : Object
// options: as set
Function remove($path : Text; $options : Object) : Object
// options: as set
Function instancesList($options : Object) : Object
Function settingsGet($path : Text; $options : Object) : Object
Function settingsSet($path : Text; $value : Variant; $options : Object) : Object
// options: as set
```

`API-009` For `set`, `push` and `update`, `$value` may be an Object,
Collection, Text, Real, Boolean or Null. As an alternative, `options.inputFile`
may name a 4D.File containing UTF-8 JSON. Exactly one of `$value` and
`inputFile` MUST be supplied; the method signature uses `$value` Null plus
`inputFile` for the file form. The agent MUST validate the JSON before
invoking upstream.

`API-010` `database.get` with `outputFile` MUST write the exact upstream JSON
bytes to that file and return value `{file : Text; bytes : Integer;
sha256 : Text}` with no `value` payload duplication. Without `outputFile`,
the parsed JSON is returned in `value`. This is the escape route for payloads
above the frame limit and for integers beyond the safe range, section 11.6.

Firestore, Functions, RemoteConfig, Extensions, Auth (0.2.0):

```4d
// Firestore
Function indexes($options : Object) : Object
// Functions
Function list($options : Object) : Object
Function log($options : Object) : Object
// options: {only : Collection /* of Text */; lines : Integer}
// RemoteConfig
Function get($options : Object) : Object
// options: {version : Integer; outputFile : 4D.File; overwrite : Boolean}
Function versionsList($options : Object) : Object
Function rollback($version : Integer; $options : Object) : Object
// 0.3.0, options: {force : Boolean; confirmProject : Text}
// Extensions
Function list($options : Object) : Object
Function info($name : Text; $options : Object) : Object
// $name: "publisher/extension" or "publisher/extension@x.y.z"
// Auth
Function export($outputFile : 4D.File; $options : Object) : Object
// options: {format : Text /* "json" or "csv" */; overwrite : Boolean;
//           force : Boolean; confirmProject : Text}
```

`API-011` `auth.export` output contains password hashes and salts. It is
classified `sensitive`, requires destructive confirmation, returns only
`{file; bytes; sha256; format}`, and MUST NOT return account data in `value`.

`API-012` `apps.sdkConfig` returns value
`{platform : Text; appId : Text; format : Text; text : Text}` where format is
`json` for ANDROID, `plist` for IOS and `javascript` for WEB, unless
`outputFile` is supplied, in which case it returns the file receipt form.
It is classified `sensitive`; `stdout` is suppressed.

### 5.4 Destructive confirmation

`API-013` The following require both `force : True` and
`confirmProject` exactly equal to the context project:
`database.set`, `database.update`, `database.remove`,
`database.settingsSet`, `auth.export`, `remoteConfig.rollback`.
Missing or mismatched confirmation MUST fail with `invalid_arguments` before
any process is launched. There is no context-level default that pre-confirms.

`API-014` `database.set`, `database.update` and `database.remove` at path
`/` additionally require `confirmRoot : True`.

`API-015` `database.push` is additive and does not require confirmation.
It MUST NOT be retried automatically. If it fails after upstream may have
committed, the error details MUST include `commitState : "unknown"`. The same
rule applies to every write that fails with `timeout`, `launch_failed` after
spawn, or `nonzero_exit` without a parseable envelope.

### 5.5 RealtimeClient and Subscription

```4d
var $client : cs.FirebaseTools.RealtimeClient
$client:=cs.FirebaseTools.RealtimeClient.new($target)

var $handlers : Object
$handlers:=New object(\
	"onEvent"; Formula(On_firebase_event($1; $2)); \
	"onStatus"; Formula(On_firebase_status($1; $2)); \
	"onAuthRefresh"; Formula(On_firebase_auth_refresh($1; $2)))

var $sub : cs.FirebaseTools.Subscription
$sub:=$client.subscribe({\
	id: "rooms"; \
	databaseURL: "https://my-project-default-rtdb.firebaseio.com"; \
	path: "/rooms/42"; \
	auth: {kind: "serviceAccount"; credentials: File("/path/to/key.json")}; \
	materialize: True}; $handlers)
```

Constructor: `RealtimeClient.new($target : Text; $options : Object)` where
options may set `profile` Folder, `proxy` Object, `maxFrameBytes` Integer and
`debug` Boolean, with the same rules as section 5.2.

`subscribe($options : Object; $handlers : Object) : cs.FirebaseTools.Subscription`

| Option | Type | Required | Rule |
| --- | --- | --- | --- |
| `id` | Text | No | Subscription identifier, unique per client. Default is a generated UUID. Pattern section 11.5 |
| `databaseURL` | Text | Yes | Section 11.3 |
| `path` | Text | Yes | Section 11.2. Root `/` is allowed |
| `auth` | Object | Yes | Section 10.3. Exactly one kind |
| `materialize` | Boolean | No | Default false, section 8.5 |
| `allowEmulator` | Boolean | No | Default false. Required for loopback http URLs |
| `reconnect` | Object | No | `{maxAttempts : Integer; baseDelayMs : Integer; maxDelayMs : Integer}`. `maxAttempts` 0 means unlimited. Defaults 0, 1000, 60000 |

Handlers object:

| Handler | Required | Signature |
| --- | --- | --- |
| `onEvent` | Yes | `Formula(Method($event; $subscription))` |
| `onStatus` | Yes | `Formula(Method($status; $subscription))` |
| `onAuthRefresh` | Only for `idToken` auth with `refresh : True` | `Formula(Method($request; $subscription))` returning Text token or `{idToken : Text; expiresAt : Text}` |

`API-016` `subscribe` MUST return immediately. It MUST NOT block waiting for
the first event, token exchange or network connection. Validation failures
are delivered asynchronously as a terminal `onStatus` with state `failed`,
and the returned Subscription reports that state. `subscribe` MUST NOT throw.

`API-017` One RealtimeClient owns one agent process and multiplexes its
subscriptions. A client is bound to one target. Multiple clients may exist,
for different database URLs or auth identities. Duplicate subscription `id`
on the same client MUST fail the new subscription with
`invalid_arguments` and MUST NOT disturb the existing one.

Subscription object:

```4d
$sub.id          // Text
$sub.path        // Text, normalized
$sub.state       // Text, section 8.7
$sub.epoch       // Text
$sub.stop()      // Object result, idempotent
$sub.value()     // Variant, materialized value copy, or Null if not materialized
```

`API-018` `Subscription.stop()` MUST be idempotent and safe to call from any
process, including inside `onEvent`. It unsubscribes that subscription only.
When the last subscription of a client stops, the client stops its agent.

`API-019` `RealtimeClient.stop()` stops all subscriptions and the agent.
`RealtimeClient.new($target).terminate()` on a fresh facade MUST stop every
active client of that target in this application instance, for use in
`On Exit` and `On Server Shutdown`. A stale facade from a previous generation
MUST NOT stop a replacement client. Generation is identified by epoch.

`API-020` Starting a realtime client requires a worker process created with
`CALL WORKER`, because `4D.SystemWorker` callbacks are not delivered in a
`New process` context. Documentation MUST show the `CALL WORKER` pattern and
guard against starting on remote clients unintentionally:

```4d
// On Startup, standalone or server only as appropriate
If (Application type#4D Remote mode)
	CALL WORKER("FirebaseTools"; "Start_firebase_subscription")
End if
```

### 5.6 Event and status objects

Event object passed to `onEvent`, properties constructed in this order:

```json
{
  "padding": "<512 spaces>",
  "kind": "event",
  "subscription": "rooms",
  "epoch": "9f2c...",
  "seq": 7,
  "event": "put",
  "path": "/",
  "resync": true,
  "receivedAt": "2026-12-30T03:00:00.000Z",
  "data": { }
}
```

- `event` is `put` or `patch`. `keep-alive` is never delivered to host code.
- `path` is relative to the subscribed path, exactly as received, normalized
  to start with `/`.
- `resync` is true only for the first `put` after each (re)connection.
- `data` is the parsed JSON payload, constructed last. It may be Null,
  meaning the location was deleted or does not exist.
- When `materialize` is true and the materialized value is within the frame
  limit, `value` follows `data` as the final property. When it exceeds the
  limit, `valueOmitted : True` is set and `value` is absent.

Status object passed to `onStatus`:

```json
{
  "padding": "<512 spaces>",
  "kind": "status",
  "subscription": "rooms",
  "epoch": "9f2c...",
  "seq": 8,
  "state": "reconnecting",
  "attempt": 2,
  "nextAttemptAt": "2026-12-30T03:00:04.000Z",
  "error": { "code": "network_error", "message": "..." }
}
```

States: `starting`, `running`, `reconnecting`, `failed`, `stopped`.
`running` MUST NOT be delivered before the agent has completed token
acquisition and received the first upstream event, which is then delivered as
an `onEvent` with `resync : True` immediately after. Terminal states are
`failed` and `stopped`. Exactly one terminal status MUST be delivered per
subscription.

`API-021` Event and status objects are immutable snapshots. The component
MUST NOT mutate an object after delivering it. Host mutation of a delivered
object MUST NOT affect component state, which requires constructing fresh
objects per delivery rather than reusing shared objects.

`API-022` Callbacks run on the cooperative worker
`FirebaseTools.callbacks.<epoch>`, never on the UI process and never on the
SystemWorker callback context directly. Listener and handler objects are
copied across workers. Host code that needs results in the original owner
MUST use shared objects or dispatch to its own worker. This MUST be stated in
class documentation with an example.

`API-023` A callback MUST return promptly. If `onEvent` blocks, events queue
under the bounds of section 8.6 and then overflow explicitly. The component
MUST NOT drop, coalesce or reorder events to relieve a slow callback.

`API-024` Callback exceptions MUST be contained. The exception is recorded in
the next status object as `callbackError : {message : Text}` and delivery
continues. A throwing callback MUST NOT kill the agent, the callback worker,
or other subscriptions.

## 6. Command inventory

`CAT-001` `contracts/command-catalog.json` is the machine-readable form of
this table and MUST be generated from, or checked against, `cli/catalog.go`
by a test. Drift fails CI.

Global upstream flags appended by the agent to every finite invocation, in
this order, after command-specific arguments:
`--json --non-interactive`, plus `--project <id>` when the command is
project-scoped, plus `--account <account>` when configured.
`CAT-002` The agent MUST NOT pass `--token`, `--debug`, `--force` except
where a catalog row says so, or any flag not in the catalog row.

| Command ID | 4D method | Upstream argv template | Phase | Timeout default | Class |
| --- | --- | --- | --- | --- | --- |
| `tools.version` | `Tools.version` | none, agent-answered | 0.1.0 | 5s | read |
| `tools.verify` | `Tools.verify` | `--version` | 0.1.0 | 15s | read |
| `projects.list` | `Projects.list` | `projects:list` | 0.1.0 | 30s | read |
| `apps.list` | `Apps.list` | `apps:list [PLATFORM]` | 0.1.0 | 30s | read |
| `apps.sdkconfig` | `Apps.sdkConfig` | `apps:sdkconfig PLATFORM APP_ID` | 0.1.0 | 30s | sensitive read |
| `database.get` | `Database.get` | `database:get PATH [--instance I] [--shallow] [--order-by KEY \| --order-by-key \| --order-by-value] [--limit-to-first N] [--limit-to-last N] [--start-at JSON] [--end-at JSON] [--equal-to JSON]` | 0.1.0 | 30s | sensitive read |
| `database.set` | `Database.set` | `database:set PATH [--instance I] [--disable-triggers] --confirm`, JSON on stdin | 0.1.0 | 60s | destructive write |
| `database.push` | `Database.push` | `database:push PATH [--instance I] [--disable-triggers]`, JSON on stdin | 0.1.0 | 60s | write |
| `database.update` | `Database.update` | `database:update PATH [--instance I] [--disable-triggers] --confirm`, JSON object on stdin | 0.1.0 | 60s | destructive write |
| `database.remove` | `Database.remove` | `database:remove PATH [--instance I] --confirm` | 0.1.0 | 60s | destructive write |
| `database.instances.list` | `Database.instancesList` | `database:instances:list` | 0.1.0 | 30s | read |
| `database.settings.get` | `Database.settingsGet` | `database:settings:get PATH [--instance I]` | 0.1.0 | 30s | read |
| `database.settings.set` | `Database.settingsSet` | `database:settings:set PATH VALUE [--instance I] --confirm` | 0.1.0 | 60s | destructive write |
| `firestore.indexes` | `Firestore.indexes` | `firestore:indexes` | 0.2.0 | 60s | read |
| `functions.list` | `Functions.list` | `functions:list` | 0.2.0 | 60s | read |
| `functions.log` | `Functions.log` | `functions:log [--only a,b] [--lines N]` | 0.2.0 | 60s | sensitive read, text |
| `remoteconfig.get` | `RemoteConfig.get` | `remoteconfig:get [--version N]` | 0.2.0 | 30s | sensitive read |
| `remoteconfig.versions.list` | `RemoteConfig.versionsList` | `remoteconfig:versions:list` | 0.2.0 | 30s | read |
| `remoteconfig.rollback` | `RemoteConfig.rollback` | `remoteconfig:rollback --version_number N` | 0.3.0 | 60s | destructive write |
| `extensions.list` | `Extensions.list` | `ext:list` | 0.2.0 | 60s | read |
| `extensions.info` | `Extensions.info` | `ext:info NAME` | 0.2.0 | 30s | read |
| `auth.export` | `Auth.export` | `auth:export FILE --format json\|csv` | 0.2.0 | 300s | sensitive, destructive confirmation |

Notes on individual rows:

- `CAT-003` `database.get` query options: at most one of `orderBy`,
  `orderByKey`, `orderByValue`. `limitToFirst`, `limitToLast`, `startAt`,
  `endAt` and `equalTo` require an ordering option. `shallow` MUST NOT be
  combined with ordering or filtering. `startAt`, `endAt` and `equalTo`
  values are JSON-encoded by the agent into a single argv element. The agent
  MUST NOT accept pre-encoded JSON text from host code for these options.
- `CAT-004` `database.settings.set` value travels in argv upstream. It is
  therefore restricted to Boolean, Real, or Text of at most 256 characters
  matching `^[A-Za-z0-9_ .!=<>|&()+-]+$`, which covers rule expressions such
  as `auth != null` and rejects quotes and shell metacharacters. Larger or
  richer values are `invalid_arguments`.
- `CAT-005` `functions.log` `lines` defaults to 50, bounded 1 to 1000.
  `only` entries are validated as function names, section 11.5, joined by
  the agent. Host code MUST NOT supply a pre-joined string.
- `CAT-006` `auth.export` the agent passes a temporary file path inside the
  profile folder to upstream, then moves the result to the host output file
  only on success, computing bytes and SHA256. A failed export MUST NOT leave
  a partial file at the host path.
- `CAT-007` Every row's flag spelling and arity is subject to gate G7. The
  `--confirm`, `--disable-triggers`, `--order-by` family and
  `--version_number` spellings in particular MUST be confirmed against
  `contracts/upstream-help/` for the pinned version before catalog code is
  written.

## 7. Finite plane protocol

### 7.1 Agent invocation

```
firebase-agent exec        request on stdin, result on stdout
firebase-agent serve       NDJSON frames both ways, section 8
firebase-agent --version   one JSON line, exit 0
firebase-agent inspect --text <literal>
                           quoting probe, echoes {"protocol":1,"text":...}
```

`FIN-001` 4D launches the agent with a command line consisting of the quoted
absolute executable path and exactly one fixed subcommand token. No other
data enters the command line. Quoting follows the template `_Process`
implementation and MUST round-trip paths containing spaces, quotes,
backslashes and non-ASCII characters on both platforms, verified by native
host tests, not shell tests.

`FIN-002` `inspect` exists only as a transport and quoting probe for host
contract tests. It is not host API.

### 7.2 Request frame

One JSON object on stdin, UTF-8, terminated by LF, then stdin is closed.
Maximum size 16 MiB. Schema: `contracts/finite-request.schema.json`.

```json
{
  "padding": "<512 spaces>",
  "protocol": 1,
  "id": "3f6b0f62-...",
  "command": "database.get",
  "args": { "path": "/rooms/42", "shallow": true },
  "options": {
    "target": "macOS-universal",
    "project": "my-project",
    "cwd": "/absolute/path",
    "profile": "/absolute/path",
    "credentialsFile": "/absolute/path/key.json",
    "account": "user@example.com",
    "timeoutMs": 30000,
    "proxy": { "https": "http://proxy.example:8080" }
  }
}
```

`FIN-003` `padding` is the first property and contains exactly 512 spaces.
It exists so that paths and payloads sit beyond the argument prefix recorded
by the 4D debug log, section 12.3. The agent MUST ignore its content and
MUST reject a request where `padding` is not first if it can detect order;
in practice Go map decoding cannot, so 4D construction order is the control
and is covered by host test.

`FIN-004` Unknown fields at any level MUST be rejected with
`invalid_arguments`. Duplicate JSON keys MUST be rejected. Numbers MUST be
safe integers where the schema says integer.

`FIN-005` `args` carries command arguments exactly as validated by 4D and
re-validated by the agent. The agent MUST NOT trust 4D validation. Every
rule in section 11 is enforced in both places from the same contract file.

### 7.3 Execution

`FIN-006` The agent resolves the upstream sibling executable, verifies its
SHA256 against the provenance data compiled into the agent at packaging time,
and only then spawns it. Hash mismatch is `asset_mismatch`, exit code
absent, no spawn. Verification MUST happen on every finite invocation; the
cost is accepted and measured in acceptance. Caching verification across
invocations is prohibited because the agent process is short-lived anyway.

`FIN-007` Upstream is spawned with an argv array, no shell, stdin as a pipe
carrying the JSON payload for write commands or closed immediately otherwise,
stdout and stderr as pipes read concurrently with caps: stdout 16 MiB,
stderr 1 MiB retained with truncation flags. Reading MUST continue draining
after the cap so upstream never blocks on a full pipe.

`FIN-008` Timeout: the agent enforces `timeoutMs` with a context deadline.
On expiry it terminates the upstream process group on macOS and the process
tree on Windows, waits up to 5 seconds for exit, then force-kills. The
result is `timeout` with `commitState : "unknown"` for writes. 4D sets the
SystemWorker timeout to `ceil(timeoutMs/1000) + 10` seconds as a backstop
only; the agent deadline is authoritative.

`FIN-009` There is no cancellation of a synchronous finite call from the
calling 4D process. Host code needing cancellable long operations must not
use this plane. This limitation MUST be documented.

### 7.4 Result frame

Exactly one JSON object on stdout, LF terminated, UTF-8, maximum 16 MiB,
matching section 5.1. Diagnostics go to stderr only.

`FIN-010` Agent exit codes: `0` when a well-formed result object was
produced, including upstream failure results. `2` for a malformed request,
with one error JSON object on stderr and empty stdout. `3` for internal
agent failure, same stderr form. 4D maps exit 2 and 3 to result objects with
codes `invalid_arguments` and `agent_failed` respectively, preserving the
redacted stderr message.

### 7.5 Upstream envelope normalization

`FIN-011` With `--json`, upstream is expected to emit one envelope object of
the form `{"status":"success","result":...}` or
`{"status":"error","error":...}`. Gate G6 confirms the exact shape per
command. Normalization rules:

1. Scan stdout for the envelope. Non-envelope lines before or after it are
   diagnostic stdout under section 5.1 rules.
2. `status : "success"` with exit code 0 produces `ok : True` and
   `value` set to `result`, preserved as raw JSON through the agent so
   number lexemes survive.
3. `status : "error"` produces `ok : False`, code `firebase_error`, message
   extracted from the envelope error field after redaction, details carrying
   only allowlisted scalar fields.
4. Exit code nonzero with no parseable envelope produces `nonzero_exit`.
5. Exit code 0 with no parseable envelope produces `malformed_protocol`,
   except catalog rows marked `outputKind : text`, where stdout becomes
   `value : {text : ...}` and `valueKind : "text"`.
6. Output containing an interactive prompt marker, or upstream exiting
   because a prompt was required in non-interactive mode, produces
   `prompt_required`. The marker list is pinned in the catalog from gate G6
   captures.
7. Authentication failure signatures pinned from G6 captures map to
   `auth_failed`; permission signatures map to `permission_denied`. Signature
   matching is on redacted text and MUST be covered by stub tests. Unmatched
   errors remain `firebase_error`. The agent MUST NOT invent a more specific
   code than the evidence supports.

### 7.6 Child environment and profile

`FIN-012` The agent constructs the upstream environment from an allowlist.
It MUST NOT inherit the full 4D process environment. Allowlisted pass-through
variables: `SystemRoot`, `WINDIR`, `TEMP`, `TMP`, `LANG`, `LC_ALL`. Everything
else is set explicitly:

| Variable | Value |
| --- | --- |
| `HOME` | profile folder |
| `USERPROFILE` | profile folder, Windows |
| `XDG_CONFIG_HOME` | `profile/config` |
| `XDG_CACHE_HOME` | `profile/cache` |
| `APPDATA` | `profile/AppData/Roaming`, Windows |
| `LOCALAPPDATA` | `profile/AppData/Local`, Windows |
| `GOOGLE_APPLICATION_CREDENTIALS` | credentials file path, when configured |
| `CI` | `true` |
| `NO_COLOR` | `1` |
| `FORCE_COLOR` | `0` |
| `FIREBASE_TOKEN` | explicitly unset. If present in the inherited environment it MUST NOT propagate |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` | only from validated `options.proxy` |

`FIN-013` The agent creates profile subdirectories before spawn, with
owner-only permissions where the platform supports it. Current directory is
`options.cwd`. `PATH` is set to the platform system default only; upstream
finite commands MUST NOT depend on host PATH tools. If gate G5 shows a
catalog command spawning a PATH tool, that command is removed or the tool
dependency is documented and pinned. It is never silently inherited.

`FIN-014` 4D passes no paths or secrets through SystemWorker `variables`,
because 4D environment values cannot contain `=` and paths legitimately can.
All configuration travels in the stdin request frame. SystemWorker options
set only `dataType : "text"`, `encoding : "UTF-8"`, `timeout`, `hideWindow`
true on Windows, and `currentDirectory` to the profile folder.

### 7.7 Error codes

Closed set. Adding a code requires amending this table and
`contracts/error-codes.json` together.

| Code | Meaning | Retry guidance |
| --- | --- | --- |
| `invalid_arguments` | Host options, args or frame failed validation | Fix input |
| `unsupported_target` | Target value invalid or mismatched with platform | Fix input |
| `missing_executable` | Agent or upstream file absent | Reinstall component |
| `asset_mismatch` | Hash or version differs from lock | Reinstall, investigate |
| `launch_failed` | Spawn failed | Investigate host |
| `agent_failed` | Internal agent failure | Report with stderr |
| `timeout` | Deadline exceeded, process tree killed | Writes: commit unknown |
| `nonzero_exit` | Upstream failed without envelope | Inspect stderr |
| `malformed_protocol` | Upstream or agent output unparseable | Report |
| `prompt_required` | Upstream needed interaction | Fix configuration |
| `output_too_large` | Cap exceeded | Narrow query or use outputFile |
| `firebase_error` | Upstream reported an error | Inspect message |
| `auth_failed` | Credentials missing, invalid or expired | Fix credentials |
| `permission_denied` | Authenticated but not allowed | Fix IAM or rules |
| `network_error` | Transport failure, realtime plane | Automatic reconnect |
| `queue_overflow` | Event queue bound exceeded | Resync follows |
| `frame_too_large` | Realtime frame bound exceeded | Narrow subscription path |
| `cancelled` | Stopped by host | None |

## 8. Realtime plane protocol

### 8.1 Transport between 4D and agent

`RT-001` `firebase-agent serve` speaks UTF-8 NDJSON on stdin and stdout. One
JSON object per LF-terminated frame. Diagnostics on stderr only. Maximum
frame size is `maxFrameBytes`, default 4 MiB, configurable 64 KiB to 16 MiB.
4D accumulates arbitrary `onData` chunks until LF and MUST reject oversized
frames without attempting to parse them.

`RT-002` Every frame carries `protocol : 1`. Agent-to-4D frames additionally
carry `epoch`, a UUID generated per agent process, and `seq`, a safe integer
starting at 1 and increasing by exactly 1 per frame. 4D MUST fail the client
explicitly on epoch mismatch, sequence gap, replay, unknown kind or unknown
field. 4D-to-agent frames carry `seq` with the same rule in the opposite
direction, starting at 1 for `hello`.

`RT-003` A stdin protocol error is fatal to the agent: it emits one terminal
error frame if stdout is still writable, then exits 2. It MUST NOT skip a
malformed frame and continue.

### 8.2 Frames from 4D to agent

| Kind | Fields | Rule |
| --- | --- | --- |
| `hello` | `padding`, `protocol`, `seq:1`, `profile`, `proxy?`, `maxFrameBytes`, `debug` | MUST be first. Agent replies `ready` |
| `subscribe` | `padding`, `protocol`, `seq`, `subscription`, `databaseURL`, `path`, `auth`, `materialize`, `allowEmulator`, `reconnect` | Auth object per section 10.3. Padding first because it may contain a token |
| `unsubscribe` | `protocol`, `seq`, `subscription` | Idempotent. Unknown id is ignored, not an error |
| `authRefreshResult` | `padding`, `protocol`, `seq`, `requestId`, `idToken?`, `expiresAt?`, `error?` | Response to `authRefreshRequest`, section 10.3 |
| `stop` | `protocol`, `seq` | Graceful shutdown of all subscriptions, then exit 0 |

### 8.3 Frames from agent to 4D

| Kind | Fields | Rule |
| --- | --- | --- |
| `ready` | `protocol`, `epoch`, `seq`, `version`, `upstreamVersion` | Sent once after valid `hello` |
| `status` | `padding`, `protocol`, `epoch`, `seq`, `subscription`, `state`, `attempt?`, `nextAttemptAt?`, `error?` | Mirrors section 5.6 status object |
| `event` | `padding`, `protocol`, `epoch`, `seq`, `subscription`, `event`, `path`, `resync`, `receivedAt`, `data`, `value?`, `valueOmitted?` | `data` and `value` are raw JSON payloads, last properties |
| `authRefreshRequest` | `protocol`, `epoch`, `seq`, `requestId`, `subscription`, `reason` | `reason` is `expiring` or `revoked`. Agent waits 10 seconds for the result frame |
| `error` | `protocol`, `epoch`, `seq`, `subscription?`, `error` | Non-terminal protocol or subscription error not tied to a state change. Terminal subscription failure is a `status` with state `failed` |

`RT-004` Field order in agent frames MUST place `padding` first where shown
and payload fields last. The agent constructs frames with ordered encoding,
not maps, to guarantee this.

### 8.4 Subscription sharing

`RT-005` Subscriptions with identical normalized database URL, path and auth
identity share one upstream SSE connection, reference counted. Auth identity
is kind plus credentials file path, or kind plus token subject claim when
decodable, or kind alone for unauthenticated. Tokens themselves MUST NOT be
used as map keys in logs or diagnostics.

`RT-006` Each subscription receives its own event and status frames with its
own sequence of deliveries. A subscription joining a shared connection that
is already running MUST receive a synthesized initial `put` at `/` with
`resync : True` carrying the current materialized value, which requires the
agent to maintain the tree for shared connections regardless of the
`materialize` option. If that value exceeds the frame limit, the joining
subscription fails with `frame_too_large` and existing subscriptions are
unaffected.

### 8.5 Materialization

`RT-007` The agent maintains a JSON tree per upstream connection:

- `put` at relative path P with data D: replace the subtree at P with D.
  D Null deletes the subtree. Deleting the last child of an object removes
  the object itself, matching Realtime Database semantics where empty
  objects do not exist.
- `patch` at relative path P with data object D: for each key K in D,
  replace the child P/K with D[K]. D[K] Null deletes that child. Keys in D
  are single child names, not paths. A key containing `/` is a protocol
  error from upstream and MUST fail the subscription with
  `malformed_protocol`, because silently interpreting it either way corrupts
  the tree.
- Arrays in Realtime Database are objects with integer-like keys. The agent
  MUST preserve the JSON form received and MUST NOT convert objects to arrays
  or the reverse.

`RT-008` With `materialize : True`, each event frame carries the full
current tree as `value` when its encoded size fits the frame limit,
otherwise `valueOmitted : True`. `Subscription.value()` in 4D returns a deep
copy of the last materialized value received. With `materialize : False`,
`value()` returns Null and host code owns tree maintenance from deltas.

`RT-009` Tree numbers are decoded with `json.Decoder.UseNumber` and
re-encoded preserving lexemes. Duplicate keys in upstream data: last wins in
the tree, and the delta frame preserves the raw bytes received.

### 8.6 Bounds and backpressure

| Bound | Default | Behaviour on exceed |
| --- | --- | --- |
| Frame size, either direction | 4 MiB | Subscription fails `frame_too_large`, terminal |
| Per-subscription queued events in agent | 256 events or 16 MiB | `queue_overflow` status, connection closed, automatic resubscribe and resync. Not terminal unless reconnect attempts exhaust |
| Per-subscription queued callbacks in 4D | 256 events | Same overflow path, signalled to the agent by unsubscribe and resubscribe of that subscription |
| Subscriptions per client | 64 | New subscription fails `invalid_arguments` |
| Upstream connections per client | 64 | As above |
| Stderr retained per agent | 1 MiB ring | Oldest discarded, truncation noted in diagnostics |

`RT-010` Events MUST NOT be coalesced, sampled or dropped silently. Overflow
is always an explicit status followed by resync or terminal failure.

### 8.7 Lifecycle state machine

Per subscription:

```
starting -> running -> reconnecting -> running -> ...
starting -> failed
running -> failed
reconnecting -> failed        (attempts exhausted, cancel, terminal auth)
any non-terminal -> stopped   (host stop, client stop, agent exit)
```

`RT-011` Agent process exit for any reason MUST deliver terminal `stopped`
status, or `failed` with `agent_failed` if exit was abnormal, to every
non-terminal subscription, exactly once. 4D detects exit through
`onTerminate`. There is no automatic agent restart. Host code subscribes
again explicitly if it wants a new generation.

`RT-012` `stop` frame, then stdin EOF, is the graceful path. The agent
closes upstream connections, emits terminal statuses, and exits 0 within
5 seconds. 4D waits that long, then calls SystemWorker `terminate()`.
`terminate()` from a fresh facade follows the same path through the workers
registry.

## 9. Realtime Database SSE transport

### 9.1 Request construction

`SSE-001` Request URL is `{databaseURL}/{encodedPath}.json` where the root
path produces `{databaseURL}/.json`. Each path segment is percent-encoded
individually. Query string contains only `auth` when ID token auth is used.
Service account access tokens MUST be sent as `Authorization: Bearer` header,
never in the URL. Unauthenticated requests send neither.

`SSE-002` Headers: `Accept: text/event-stream`, `Cache-Control: no-cache`,
`User-Agent: firebase-tools-4d/<agentVersion>`. No other custom headers.

`SSE-003` Redirects: follow at most 5, only status 307 and 308, only to
hosts matching `*.firebaseio.com` or `*.firebasedatabase.app`, or the same
loopback host in emulator mode. Any other redirect is terminal
`network_error` with details naming the rejected host only, never the full
URL. The `Authorization` header MUST be re-sent only to allowlisted hosts.

`SSE-004` HTTP client timeouts: dial 10s, TLS handshake 10s, response header
30s, no total timeout. TLS verification MUST NOT be disabled. Proxy from
options applies. Keep-alive watchdog: if no event of any kind, including
`keep-alive`, arrives for 90 seconds, the connection is declared dead and
reconnect begins. The watchdog interval is not host-configurable in v1.

### 9.2 SSE parsing

`SSE-005` Parser rules, following the EventSource protocol:

- Lines end with LF, CRLF or CR. A blank line dispatches the event.
- `event: <name>` sets the event name. `data: <text>` appends a data line;
  multiple data lines join with LF. Lines starting with `:` are comments and
  are ignored. Unknown fields are ignored. A single leading space after the
  colon is stripped.
- Maximum single line 1 MiB, maximum accumulated data `maxFrameBytes`.
  Exceeding either fails the subscription with `frame_too_large`.
- Data payload MUST be valid UTF-8 JSON for `put` and `patch`, of the form
  `{"path": "...", "data": ...}` with exactly those two keys. `path` MUST
  start with `/` and pass section 11.2 segment rules, except that upstream
  may send paths below the subscribed location containing keys the host
  could not have written through this component; forbidden-character checks
  therefore apply to host-supplied paths, while upstream paths are checked
  only for control characters and depth.
- Event names other than `put`, `patch`, `keep-alive`, `cancel`,
  `auth_revoked` are ignored and counted in diagnostics. They MUST NOT be
  delivered to host code.

### 9.3 Event mapping and reconnect

| Upstream | Agent behaviour |
| --- | --- |
| First `put` after connect | Deliver with `resync : True`, state becomes `running` |
| Subsequent `put`, `patch` | Apply to tree, deliver with `resync : False` |
| `keep-alive` | Reset watchdog only |
| `cancel` | Terminal `failed`, code `permission_denied`. No reconnect |
| `auth_revoked` | Refresh credential once, reconnect. Second revocation without an intervening successful `put` is terminal `failed`, code `auth_failed` |
| HTTP 401 or 403 before stream | Same as `auth_revoked` for 401; terminal `permission_denied` for 403 with service account auth; refresh-then-retry once for 403 with ID token auth |
| HTTP 5xx, network error, watchdog expiry, clean EOF | Reconnect with backoff |
| HTTP 400, 404 | Terminal `failed`, code `firebase_error` |

`SSE-006` Backoff: delay is `min(maxDelayMs, baseDelayMs * 2^attempt)` with
full jitter, attempt counting from 1, reset after a successful first `put`.
Status `reconnecting` carries `attempt` and `nextAttemptAt`. Exhausting
`maxAttempts` when nonzero is terminal `failed` with the last error.

`SSE-007` Every reconnect is a fresh GET. The agent MUST NOT attempt to
resume from a sequence position; the protocol has none. The first `put`
after reconnect is the resync, and host documentation MUST say that changes
during disconnection are visible only as the new snapshot, never as missed
deltas.

## 10. Authentication

### 10.1 Finite plane

`AUTH-001` Finite commands authenticate exactly as upstream does with the
agent environment: service account via `GOOGLE_APPLICATION_CREDENTIALS`, or
Application Default Credentials found in the isolated profile. The component
MUST NOT implement its own login, token storage or credential prompting.

`AUTH-002` If `FIREBASE_TOKEN` is present in the 4D process environment, the
agent MUST NOT propagate it and SHOULD surface a one-time diagnostic in
`stderr` of the first result stating it was ignored.

### 10.2 Service account token exchange, realtime plane

`AUTH-003` The agent reads the service account JSON file itself. Required
fields: `type` equal to `service_account`, `client_email`, `private_key`,
`private_key_id`, `token_uri`. `token_uri` MUST be
`https://oauth2.googleapis.com/token`; any other value is `auth_failed`,
because honouring an arbitrary token endpoint from a file is a credential
exfiltration path.

`AUTH-004` JWT: header `{alg : "RS256", typ : "JWT", kid : private_key_id}`,
claims `iss` and `sub` equal to `client_email`, `aud` equal to the token
URI, `scope` equal to
`https://www.googleapis.com/auth/firebase.database https://www.googleapis.com/auth/userinfo.email`,
`iat` now, `exp` now plus 3600 seconds. Sign RSASSA-PKCS1-v1_5 with SHA-256
using only the Go standard library. Exchange by POST form
`grant_type=urn:ietf:params:oauth:grant-type:jwt-bearer` and `assertion`.
Cache the access token until 300 seconds before expiry. Refresh proactively
before expiry while subscriptions are active; a refresh failure while
connected does not kill the stream until `auth_revoked` or reconnect.

`AUTH-005` Service account auth bypasses Realtime Database Security Rules.
Class documentation MUST state this in the first paragraph of the auth
section and MUST state that service account keys must never ship inside a
distributed client application. The component cannot detect that misuse and
MUST NOT claim to.

### 10.3 Realtime auth objects

Exactly one of:

```json
{ "kind": "serviceAccount", "credentialsFile": "/absolute/path/key.json" }
{ "kind": "idToken", "idToken": "...", "expiresAt": "2026-12-30T04:00:00Z", "refresh": true }
{ "kind": "refreshToken", "refreshToken": "...", "apiKey": "..." }
{ "kind": "none" }
```

In 4D, `credentialsFile` is supplied as a 4D.File in
`auth.credentials` and converted to a path by the component. All other forms
are plain values.

- `idToken`: sent as `auth` query parameter. `expiresAt` is optional; when
  present the agent requests refresh 300 seconds before expiry when
  `refresh : True`, or fails terminally at expiry when false. Refresh uses
  the `authRefreshRequest` frame; the host handler returns a new token
  within 10 seconds. A handler error, timeout or empty token is terminal
  `auth_failed` after the current stream ends or is revoked, whichever is
  first.
- `refreshToken`: agent exchanges at
  `https://securetoken.googleapis.com/v1/token?key=<apiKey>` with form
  `grant_type=refresh_token`. The returned ID token is cached and refreshed
  300 seconds before expiry. The refresh token and API key exist only in
  agent memory and the initial subscribe frame.
- `none`: no credential. Allowed only as an explicit choice. Documentation
  MUST warn that this works only where rules permit public read.

`AUTH-006` Legacy database secrets MUST be rejected. There is no auth kind
that accepts one, and a token that is not JWT-shaped where a JWT is expected
is `invalid_arguments`.

## 11. Validation rules

Enforced in 4D for fast failure and again in the agent as the authority.
Shared vectors live in `tests/validation-vectors.json` and MUST be run by
both test suites.

### 11.1 Project ID

`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`. Instance names:
`^[a-z0-9][a-z0-9-]{0,62}$`.

### 11.2 Database paths

- Text, starts with `/`, no trailing slash except root `/` itself.
- Segments separated by `/`, none empty, depth at most 32.
- Segment: UTF-8, at most 768 bytes, MUST NOT contain `.`, `$`, `#`, `[`,
  `]`, `/`, or control characters U+0000 to U+001F and U+007F.
- No `.` or `..` segments, no backslash, no percent-encoded input. Host code
  supplies literal keys; encoding is the agent's job. A segment containing
  `%` followed by two hex digits is rejected as ambiguous.
- Settings paths additionally MUST end with a segment starting with `.`
  such as `.read`, `.write`, `.indexOn`, `.validate`, which is the single
  exception to the dot rule, and only in the final segment.

### 11.3 Database URL

- Scheme `https`, host matching `*.firebaseio.com` or
  `*.firebasedatabase.app`, no userinfo, no query, no fragment, port absent
  or 443, path empty or `/`.
- Emulator form, only with `allowEmulator : True`: scheme `http`, host
  `127.0.0.1`, `localhost` or `[::1]`, explicit port, optional single query
  parameter `ns` with an instance-name value. The agent appends `ns` to the
  streaming request. Emulator mode MUST be reported in status objects as
  `emulator : True` so it cannot be mistaken for production.

### 11.4 App ID and platform

Platform is exactly `IOS`, `ANDROID` or `WEB`, case-sensitive at the 4D API
even though upstream is case-insensitive. App ID:
`^1:[0-9]+:(ios|android|web):[0-9a-f]+$`, and the platform segment MUST match
the platform argument lowercased.

### 11.5 Names and identifiers

- Subscription id: `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`.
- Function name: `^[A-Za-z0-9_-]{1,63}$`.
- Extension name: `^[a-z0-9-]+/[a-z0-9-]+(@[0-9]+\.[0-9]+\.[0-9]+)?$`.
- Account: single `@`, no spaces or control characters, at most 254
  characters. Full RFC validation is explicitly not attempted.
- Remote Config version and rollback version: positive safe integers.

### 11.6 JSON values

- Values crossing from 4D are converted with `JSON Stringify`. Undefined
  properties, 4D functions, pictures, blobs and dates that do not convert to
  plain JSON MUST be detected by a round-trip check in 4D and rejected with
  `invalid_arguments` naming the property path.
- Object keys in written data MUST pass the segment rules of section 11.2 at
  every depth, depth at most 32. The agent re-checks after decoding.
- Numbers: 4D Real values that are integral and beyond 2^53 in magnitude
  MUST be rejected on write with guidance to use `inputFile`. On read, such
  numbers arrive in `value` as 4D Real with possible precision loss; this
  MUST be documented, with `outputFile` as the exact-bytes alternative.
- `database.update` value MUST be a JSON object, not an array or primitive.
  Its keys may be child names only in v1; multi-path update keys containing
  `/` are rejected until a specification amendment defines their validation.

### 11.7 Files and folders

- `cwd` and `profile` folders MUST exist or, for `profile` only, be
  creatable. `credentials` and `inputFile` MUST exist and be readable.
- `outputFile` parent folder MUST exist. Existing output file requires
  `overwrite : True`. The agent writes to a temporary sibling file and
  renames, so a failure never truncates an existing output.
- Paths passed to the agent are absolute platform paths derived from 4D File
  and Folder objects via `.platformPath`. Host code MUST NOT supply raw path
  text for files or folders.

## 12. Security and privacy

### 12.1 Process execution

`SEC-001` No shell anywhere: not in 4D, not in the agent, not for upstream.
No `cmd /c`, no `sh -c`, no string-built command lines containing data.

`SEC-002` The only command line 4D builds is the quoted agent path plus a
fixed subcommand. The only argv the agent builds is from the catalog.
Host-supplied strings appear only as single argv elements after validation,
or on stdin, or in frames.

### 12.2 Secrets

`SEC-003` The following MUST never appear in argv, command lines, logs,
status or event objects, error messages or details, acceptance evidence, or
test fixtures: service account private keys, access tokens, ID tokens,
refresh tokens, API keys, proxy passwords, auth export contents, sdkconfig
contents beyond the explicit return value.

`SEC-004` Redaction is applied in the agent to every byte of upstream stdout
and stderr before it leaves the agent, and again in 4D to agent stderr.
Redaction patterns, pinned in `cli/redact.go` with tests: JWT-shaped strings,
`auth=` and `access_token=` query values, `Authorization: Bearer` values,
PEM blocks, JSON fields named `private_key`, `access_token`, `id_token`,
`refresh_token`, `passwordHash`, `salt`, and proxy URL userinfo. Redaction
replaces with `[redacted]` and MUST NOT change line structure.

### 12.3 4D debug log

`SEC-005` With debug log recording at parameter level, 4D records the first
100 characters of command, method and callback arguments. Therefore: request
frames carry leading padding, result payloads are last properties, event
`data` is last, tokens travel only inside padded frames, and the component
never passes a token or payload as a standalone argument to any command or
method. Host code that passes `$event.data` or `$result.value` to commands
such as `OPEN URL`, `Substring` or `LOG EVENT` re-exposes it; documentation
MUST warn against parameter logging while subscribed or while handling
sensitive results.

`SEC-006` A host contract test MUST enable debug log level 7, run a finite
sensitive command and a realtime subscription with a canary token and canary
payload, and assert neither canary, nor its first 12 characters, appears in
the debug log. This mirrors the dashboard token test.

### 12.4 Network

`SEC-007` TLS verification is always on. No option disables it. Redirect
allowlist per section 9.1. Token endpoints are fixed strings in code,
section 10. Proxy use is explicit opt-in per context.

### 12.5 Data handling

`SEC-008` The component stores nothing at rest except what upstream stores in
the profile folder and what the host explicitly writes through `outputFile`.
Materialized trees and tokens are memory-only and die with the agent.
Documentation MUST state that the profile folder may contain upstream login
state and must be protected like a credential.

## 13. Go agent implementation requirements

`GO-001` Standard library only. `go.mod` MUST have no dependencies. CGO
disabled. `go vet` and `go test -race ./...` MUST pass in CI.

`GO-002` Package layout is the file list in section 2.3, all in `package
main` unless a file exceeds roughly 800 lines, in which case internal
packages under `cli/internal/` are permitted without changing behaviour.

`GO-003` Concurrency ownership:

- One goroutine reads stdin frames and dispatches. It never blocks on network
  or on a subscription queue; dispatch is by channel send with the bounds of
  section 8.6.
- One goroutine per upstream SSE connection owns its tree, token state and
  reconnect loop.
- One writer goroutine owns stdout. All frames go through its channel.
  Frame writes are serialized; partial frame interleaving is a defect.
- Context cancellation propagates from `stop`, unsubscribe and process exit
  to every connection and HTTP request.
- Shared registries are guarded by a mutex or owned by a single goroutine.
  The race detector is the arbiter.

`GO-004` JSON handling uses `json.Decoder` with `UseNumber` and
`DisallowUnknownFields` for frames, and `json.RawMessage` for payload
pass-through. Duplicate key detection uses a token-stream pre-pass for
request and subscribe frames.

`GO-005` The agent MUST NOT write anything to stdout except protocol frames
and finite results. Logging goes to stderr, one JSON object per line,
redacted, with fields `ts`, `level`, `msg` and allowlisted context. Default
level is `error`; `debug : True` raises it to `debug`. Log lines MUST NOT
contain full URLs with query strings, paths supplied by the host beyond the
database path, or payload data.

`GO-006` The agent MUST handle SIGTERM and SIGINT by graceful shutdown as if
`stop` was received. On Windows, stdin EOF is the primary shutdown signal.

`GO-007` Test hooks: an upstream path override environment variable is
honoured only in builds with the `testhooks` build tag. Release builds MUST
ignore it, and a CI test MUST assert that a release binary ignores it.

## 14. 4D implementation requirements

### 14.1 Classes

| Class | Responsibility |
| --- | --- |
| `_CLI` | Resolve agent and upstream paths from component Resources for the target, verify existence, run agent `--version` probe, cache verification per target. No PATH fallback, no chmod, no download |
| `_Process` | Finite execution: build request frame, launch agent `exec`, postMessage, closeInput, wait with backstop timeout, parse result, map exit codes |
| `_Agent` | Long-lived `serve` process: frame accumulation, sequence validation, callback dispatch queue, stop and terminate |
| `_Context` | Validated shared options, conversion of File and Folder options to platform paths, result construction helpers |
| `_Validate` | Section 11 rules in 4D, driven by shared vectors |
| `Tools` and group classes | Public finite API, section 5.3 |
| `RealtimeClient`, `Subscription` | Public realtime API, section 5.5 |

`4D-001` Virtual Resources paths MUST be expanded with actual 4D File and
Folder APIs to platform paths before quoting. The component MUST work when
installed through Dependency Manager, copied into `Components/`, and loaded
as a compiled `.4dbase` with source stripped.

`4D-002` Error capture uses the `_CaptureError` method pattern from the
template around SystemWorker creation and file operations. The component
MUST NOT install or replace a global `ON ERR CALL` handler in the host.

### 14.2 Verification caching

`4D-003` First finite or realtime use per target runs `_CLI` verification:
both executables exist, agent `--version` returns protocol 1 and the expected
component version, upstream hash verification is delegated to the agent on
each finite call and once at `serve` start. Verification failure is cached
for the instance and returned consistently, not retried per call.

### 14.3 Registry and callback worker

`4D-004` The agent SystemWorker is registered in the `workers` support
component under `FirebaseTools.agent.<epoch>` so a fresh facade can find and
stop it. Callbacks are dispatched through the cooperative worker
`FirebaseTools.callbacks.<epoch>`. On terminal state both registrations are
removed and the callback worker is pruned. The shared `workers` support
process itself MUST NOT be killed.

`4D-005` Frame accumulation, sequence checking and queue bounds are
implemented in `_Agent`, not delegated to host code. Oversized or malformed
frames fail the client explicitly with a terminal status to every
subscription.

## 15. Build, packaging and release

### 15.1 Template initialization

Initialize from the template with the resolved identity, then apply the
external-asset adaptation and the 21 LTS adjustments of D4:

```
python3 scripts/initialize.py --repository firebase-tools \
  --namespace FirebaseTools --cli firebase-agent --language go \
  --feature "Class-based wrapper for a closed catalog of firebase-tools commands, plus a Realtime Database subscription client"
```

`BUILD-001` Initialization output MUST be reviewed as a diff. The Greeting
example, its class docs, host fixtures and contract vectors are replaced by
this specification's API, not left alongside it.

### 15.2 Asset lock

`cli/asset-lock.json`, schema in `contracts/asset-lock.schema.json`:

```json
{
  "upstream": "firebase/firebase-tools",
  "version": "v15.22.1",
  "commit": "<full upstream commit sha for the tag>",
  "assets": {
    "macos": {
      "name": "firebase-tools-macos",
      "url": "https://github.com/firebase/firebase-tools/releases/download/v15.22.1/firebase-tools-macos",
      "sha256": "<64 lowercase hex>",
      "bytes": 0,
      "architectures": ["x86_64", "arm64"],
      "signature": "<recorded verification result>"
    },
    "windows": {
      "name": "firebase-tools-win.exe",
      "url": "https://github.com/firebase/firebase-tools/releases/download/v15.22.1/firebase-tools-win.exe",
      "sha256": "<64 lowercase hex>",
      "bytes": 0,
      "architectures": ["x64"],
      "signature": "<recorded verification result>"
    }
  },
  "licenses": ["Resources/licenses/firebase-tools/macos/LICENSE", "..."]
}
```

The version shown is illustrative. `BUILD-002` The pinned version MUST be the
latest stable upstream release at implementation start, recorded with its
commit, and changed only by a dedicated update commit that re-runs gates G1
to G8 and refreshes `contracts/upstream-help/`.

`BUILD-003` `scripts/import_upstream.py` downloads only the two URLs in the
lock, over HTTPS, verifies byte size and SHA256 before writing anything,
places assets into the build tree, and never executes them. A `--record`
mode for first pinning requires explicit maintainer review of the recorded
hashes against the upstream release page. CI MUST NOT use `--record`.

### 15.3 Workflows

`BUILD-004` Exactly two release entry points, **Build** and **CI**, in
`build.yml` and `ci.yml`, per the template workflow contract. No GitHub environments.
**Build** is manual dispatch on `main` only. It reads the root plist, bumps and
synchronizes version surfaces, commits the prepared source, and builds and preflights
that prepared commit. **CI** is non-publishing.

`BUILD-005` CI MUST run: Go tests with race detector and vet, Python unit
tests, catalog drift check, validation vectors in Go, workflow contract
validation offline, and, when the hosted 4D opt-in variable is enabled,
compiled component build and unpacked ZIP host contract test.

`BUILD-006` Build MUST: build the agent for macos-arm64, macos-x64 and
windows-x64 in native jobs, combine macOS slices with `lipo`, import and
verify upstream assets, assemble Resources, compile the component with the
pinned tool4d, package deterministically, load the unpacked compiled package
in a real 4D host, run host contract tests, and only then create the
prefix-free tag and GitHub release with asset exactly `firebase-tools.zip`
plus the adjacent acceptance JSON.

`BUILD-007` Signing follows `release-policy.json`. The agent and compiler
generated libraries are signed and, on macOS, notarized when policy enables
it. The upstream executables are never re-signed. An unsigned local build is
valid for acceptance and MUST be reported as not release ready. The six
repository Actions secret names required by the template workflow contract
MUST exist even when current policy is unsigned, and agents MUST NOT read or
upload credential values.

### 15.4 Package layout

```
firebase-tools.zip
  firebase-tools.4dbase/
    Contents/
      Info.plist
      firebase-tools.4DZ
      Libraries/                      compiler generated, outside .4DZ
      Resources/bin/macOS/firebase-agent    universal, executable ZIP mode
      Resources/bin/macOS/firebase          upstream, executable ZIP mode
      Resources/bin/Windows/firebase-agent.exe
      Resources/bin/Windows/firebase.exe
      Resources/licenses/firebase-tools/...
      Resources/logo.png, logo.svg
      Documentation/Classes/...
```

`BUILD-008` Packed `.4DZ` excludes `.4dm` source. ZIP order, timestamps and
modes are deterministic. Explicit nested directory records are required.
Executable bits on both macOS binaries MUST be set in ZIP mode and verified
after unpack in acceptance.

### 15.5 Installation documentation

README MUST show both paths: Dependency Manager GitHub dependency
`miyako/firebase-tools` with a prefix-free tag, declaring the `workers`
dependency resolution, and manual installation copying both
`firebase-tools.4dbase` and the pinned `workers` package into `Components/`.
It MUST state the ZIP size, the 21 LTS floor, and that Windows ARM64 is
unsupported.

## 16. Testing and acceptance

### 16.1 Test layers

| Layer | Contents | Runs |
| --- | --- | --- |
| Go unit | Validation vectors, redaction patterns, SSE parser, tree put and patch, backoff, JWT construction with a test key, envelope normalization, catalog argv builders | CI, every change |
| Go contract | Finite vectors from `tests/cli-contract.json` against the fake upstream stub; realtime sessions against a fake SSE server replaying `tests/sse-fixtures/` | CI |
| Python | Workflow contract, asset lock schema, catalog drift, packaging determinism | CI |
| 4D host source | Public API against fake upstream and fake SSE server through the real agent, validation vectors in 4D, debug-log canary test, callback exception containment, stop from inside callback | Local acceptance, hosted CI when enabled |
| 4D host compiled | Same assertions against the unpacked compiled `.4dbase` from the final ZIP | Acceptance, Build |
| Live opt-in | Disposable Firebase project and database, both auth models, gate G6 and G8 re-run | Manual, never CI, never with production data |

### 16.2 Fake upstream stub

`TEST-001` `tests/fakefirebase` is a Go program built only for tests. It
records argv, environment keys and stdin to a file named by an environment
variable, and emits scripted stdout, stderr, exit code and delay from a JSON
scenario file. Required scenarios: success envelope, error envelope,
non-envelope stdout, prompt text, hang beyond timeout, stdout above cap,
stderr containing a canary token, exit 0 with garbage, exit 1 with garbage,
slow drip output. The agent under test reaches it only through the
`testhooks` build tag path override.

### 16.3 Fake SSE server

`TEST-002` An in-process Go HTTP test server for agent tests and a standalone
fixture server for 4D host tests. It MUST support: initial put, delta put,
patch, keep-alive cadence, cancel, auth_revoked then success after refresh,
307 redirect to allowlisted and to rejected hosts, 401 then success, 403,
5xx then success, connection drop mid-event, oversized event, malformed
JSON event, unknown event name, comment lines and CRLF line endings.

### 16.4 Acceptance evidence

`TEST-003` Acceptance reports use strict `passed`, `failed`, `not_run`
statuses per check, separate native execution from Rosetta execution, and
separate CLI evidence from compiled host evidence. A successful local run
still reports `result : "partial"` and `release_ready : false` until native
Intel macOS, native Windows, IDE loading, Server loading, remote client
behaviour and Dependency Manager installation have each been observed.
Cross-built artifacts are not native execution evidence.

`TEST-004` The final ZIP and its acceptance JSON, containing ZIP SHA256,
size, source revision, asset lock hashes, tool versions and host evidence,
are preserved outside disposable worktrees.

### 16.5 Performance bounds

- Finite overhead: agent startup plus hash verification of a roughly 250 MB
  upstream binary MUST be measured and recorded in acceptance. If median
  overhead exceeds 2 seconds on the acceptance machine, the maintainer MUST
  explicitly accept it in the gate file or amend FIN-006. Silent acceptance
  is not permitted.
- Realtime: 64 subscriptions across 8 connections, 100 events per second
  aggregate, callback dispatch latency and queue behaviour recorded.
- Materialization: a 1 MiB tree with 1000 patch events applied without
  quadratic blowup, covered by a Go benchmark.

## 17. Documentation deliverables

`DOC-001` One Markdown file per public class in
`Documentation/Classes/`: `Tools.md`, `Projects.md`, `Apps.md`,
`Database.md`, `Firestore.md`, `Functions.md`, `Auth.md`,
`RemoteConfig.md`, `Extensions.md`, `RealtimeClient.md`, `Subscription.md`.
Each documents constructor, every method with parameters, options, result
value shape, error codes specific to the method, and at least one working
example. Syntax metadata is generated by the real compiler into
`Resources/en.lproj/syntaxEN.json`; stale hand-written completion metadata is
prohibited.

`DOC-002` README covers: what the component is and is not, installation
both ways, finite quick start, realtime quick start with `CALL WORKER`,
auth models with the service account warning, destructive confirmation,
debug log warning, profile folder warning, platform limits, ZIP size,
upstream version and how it is pinned, and the excluded command list with
reasons.

`DOC-003` Every example in documentation MUST be executed by a host contract
test or marked as illustrative pseudocode. Examples that cannot run are
defects.

## 18. Definition of done

### 18.1 Release 0.1.0

- [ ] Gates G1 to G8 passed with evidence in `contracts/adoption-gates.md`
- [ ] Contracts in `contracts/` complete and schema-validated in CI
- [ ] Agent implements `exec`, `serve`, `--version`, `inspect` per sections
      7, 8, 9, 10, 13, standard library only, race-clean
- [ ] Catalog rows for 0.1.0 implemented, argv verified against
      `contracts/upstream-help/`
- [ ] 4D classes per section 14, public API per section 5
- [ ] Validation vectors pass in Go and in 4D
- [ ] Fake upstream and fake SSE suites pass, including canary redaction and
      debug-log tests
- [ ] Compiled component from the final ZIP passes host contract tests
      unpacked, source stripped
- [ ] Class documentation and README per section 17, examples executed
- [ ] Acceptance evidence recorded with honest `not_run` entries
- [ ] Icon: square, soft cream background, no text, one clear idea,
      generated and checked by the template icon script

### 18.2 Release 0.2.0 and 0.3.0

- [ ] New catalog rows verified against refreshed upstream help captures
- [ ] `auth.export` sensitive handling and `functions.log` text output
      covered by stub scenarios and live opt-in checks
- [ ] No previously excluded command added without specification amendment

### 18.3 Release readiness

A release is ready only when Build publishes from an immutable main SHA,
the published ZIP hash matches acceptance evidence, Dependency Manager
installation from the published tag has been observed in a clean host, and
every `not_run` item is either resolved or explicitly accepted by the
maintainer in the release notes. Partial local validation is not release
ready and MUST be labelled as such wherever reported.

## 19. Risks and open questions

| Risk | Mitigation in this specification | Residual |
| --- | --- | --- |
| Upstream macOS asset is single-architecture | Gate G1, amendment path | Component may become Apple Silicon native plus Rosetta, or stop |
| Upstream binary unsigned or unnotarized | Gate G2 | Bundling stops; re-scope required |
| ZIP size near 500 MB | Gate G3 explicit acceptance, README states size | Dependency Manager practicality is a maintainer call |
| Upstream envelope or flag changes between versions | Pin, help capture, G6 and G7 on every update | Update commits are deliberate work |
| Hash verification cost per finite call | Measured bound in section 16.5 | May force a FIN-006 amendment |
| Profile isolation incomplete on Windows | Gate G5 both platforms | Environment mapping may need upstream-specific additions |
| Rules or IAM misconfiguration by host | Distinct `permission_denied`, documentation | Component cannot fix host policy |
| Service account key shipped in client app | Documentation warning, ID token alternative | Cannot be detected by the component |
| 4D Real precision on large integers | Documented, `outputFile` exact path | Host code must opt in |
| Callback worker semantics differ on Server | Acceptance matrix includes Server and remote client as separate observations | Until observed, reported `not_run` |

Open questions that do not block 0.1.0: multi-path update keys, query
parameters on subscriptions, Firestore realtime, deploy and emulator job
API. Each requires its own specification amendment.

## Appendix A. Contracts directory

`contracts/README.md` explains that these files are normative, versioned with
the component, and checked in CI. Minimum contents:

- `finite-request.schema.json`: JSON Schema for section 7.2, including
  per-command `args` subschemas generated from the catalog.
- `finite-result.schema.json`: JSON Schema for section 5.1.
- `agent-frames.schema.json`: one subschema per frame kind in sections 8.2
  and 8.3.
- `host-events.schema.json`: event and status objects of section 5.6.
- `command-catalog.json`: machine-readable section 6. Each row: `id`,
  `method`, `upstream` argv template tokens, `phase`, `timeoutMs`,
  `class`, `outputKind`, `sensitive`, `destructive`, `projectScoped`,
  `stdin` (`none`, `json`, `jsonObject`), `promptMarkers`,
  `errorSignatures`.
- `error-codes.json`: section 7.7 as data, with retry guidance.
- `asset-lock.schema.json`: schema for section 15.2.
- `upstream-help/`: captured help text, one file per command, with a header
  recording upstream version, capture date and platform.
- `adoption-gates.md`: gate evidence, section 3.

Example catalog row:

```json
{
  "id": "database.set",
  "method": "Database.set",
  "upstream": ["database:set", "{path}", "--confirm"],
  "optionalFlags": [
    { "option": "instance", "flag": "--instance", "arity": 1 },
    { "option": "disableTriggers", "flag": "--disable-triggers", "arity": 0 }
  ],
  "phase": "0.1.0",
  "timeoutMs": 60000,
  "class": "destructive-write",
  "outputKind": "json",
  "sensitive": true,
  "destructive": true,
  "projectScoped": true,
  "stdin": "json",
  "promptMarkers": [],
  "errorSignatures": []
}
```

## Appendix B. Complete host example

```4d
// Method: Start_firebase_subscription
// Run with CALL WORKER. See API-020.

var $target : Text
$target:="macOS-universal"
If (Is Windows)
	$target:="Windows-x64"
End if

var $client : cs.FirebaseTools.RealtimeClient
$client:=cs.FirebaseTools.RealtimeClient.new($target; {\
	profile: Folder(fk user preferences folder).folder("firebase-tools")})

var $handlers : Object
$handlers:=New object(\
	"onEvent"; Formula(On_firebase_event($1; $2)); \
	"onStatus"; Formula(On_firebase_status($1; $2)))

var $sub : cs.FirebaseTools.Subscription
$sub:=$client.subscribe({\
	id: "rooms"; \
	databaseURL: "https://my-project-default-rtdb.firebaseio.com"; \
	path: "/rooms/42"; \
	auth: {kind: "serviceAccount"; \
		credentials: File(Folder(fk database folder).path+"service-account.json")}; \
	materialize: True}; $handlers)
```

```4d
// Method: On_firebase_event
#DECLARE($event : Object; $sub : cs.FirebaseTools.Subscription)

// Runs on FirebaseTools.callbacks.<epoch>. Return promptly.
// $event.data is last property. Do not pass it to logging commands
// while parameter debug logging is enabled.

Case of
	: ($event.resync)
		// Replace local cache with $event.value
	: ($event.event="put")
		// Replace subtree at $event.path with $event.data
	: ($event.event="patch")
		// Merge keys of $event.data at $event.path, Null deletes
End case
```

```4d
// Method: On_firebase_status
#DECLARE($status : Object; $sub : cs.FirebaseTools.Subscription)

Case of
	: ($status.state="running")
		// First resync event follows immediately
	: ($status.state="reconnecting")
		// $status.attempt, $status.nextAttemptAt, $status.error
	: ($status.state="failed")
		// Terminal. $status.error.code decides host action
	: ($status.state="stopped")
		// Terminal, host initiated or agent exited
End case
```

Finite example with destructive confirmation:

```4d
var $result : Object
$result:=$fb.database.set("/rooms/42/status"; "open"; {\
	force: True; confirmProject: "my-project"})

If (Not($result.ok))
	// $result.error.code, $result.error.message
	// For timeout on a write, $result.error.details.commitState="unknown"
End if
```

## Appendix C. Realtime session transcript

Frames shown without padding for readability. In production `padding` is the
first property where section 8 requires it.

```
4D -> agent  {"protocol":1,"seq":1,"kind":"hello","profile":"/path","maxFrameBytes":4194304,"debug":false}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":1,"kind":"ready","version":"0.1.0","upstreamVersion":"v15.22.1"}
4D -> agent  {"protocol":1,"seq":2,"kind":"subscribe","subscription":"rooms","databaseURL":"https://my-project-default-rtdb.firebaseio.com","path":"/rooms/42","auth":{"kind":"serviceAccount","credentialsFile":"/path/key.json"},"materialize":true}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":2,"kind":"status","subscription":"rooms","state":"starting"}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":3,"kind":"status","subscription":"rooms","state":"running"}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":4,"kind":"event","subscription":"rooms","event":"put","path":"/","resync":true,"receivedAt":"2026-12-30T03:00:00.000Z","data":{"status":"open"},"value":{"status":"open"}}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":5,"kind":"event","subscription":"rooms","event":"patch","path":"/","resync":false,"receivedAt":"2026-12-30T03:00:05.000Z","data":{"status":"closed"},"value":{"status":"closed"}}
4D -> agent  {"protocol":1,"seq":3,"kind":"unsubscribe","subscription":"rooms"}
agent -> 4D  {"protocol":1,"epoch":"9f2c","seq":6,"kind":"status","subscription":"rooms","state":"stopped"}
4D -> agent  {"protocol":1,"seq":4,"kind":"stop"}
agent exits 0
```

## Appendix D. Upstream help capture procedure

Run on a clean machine or CI job, never through the component:

```
firebase --version
firebase --help
firebase projects:list --help
firebase apps:list --help
firebase apps:sdkconfig --help
firebase database:get --help
firebase database:set --help
firebase database:push --help
firebase database:update --help
firebase database:remove --help
firebase database:instances:list --help
firebase database:settings:get --help
firebase database:settings:set --help
```

Repeat for every catalog row of the release being built. Save raw output,
prepend the header described in Appendix A, and commit. Then reconcile
section 6 flag by flag. Any flag that does not exist, has different arity,
or is marked deprecated in the capture blocks that catalog row until this
specification is amended.


---

# Appendix E. Proposal reconciliation and implementation notes

This appendix records how the additional proposal material is applied. It is
normative where it clarifies implementation but does not override the numbered
requirements above.

## E.1 Patterns retained

- **From the component-template proposal:** component rather than plug-in;
  canonical repository scaffold; source project compiled and stripped;
  deterministic build/release workflow; version and package identity checks;
  separate `_CLI` and `_Process` abstractions; external binary provenance and
  runtime integrity checks.
- **From the dashboard proposal:** long-running agent lifecycle; `CALL WORKER`
  startup requirement; worker callback isolation; epoch/generation ownership;
  readiness signaling; explicit stop versus terminate semantics; callback
  exception containment; bounded event queues; no callback delivery directly
  from the `SystemWorker` callback.
- **From the quickdraw proposal:** keep the external executable boundary narrow;
  pass structured data over stdin rather than interpolating user data into
  command lines; pin release assets; record hashes and provenance; no PATH
  discovery or runtime download; report native versus translated execution.
- **From the CLI-wrapper proposals:** a high-level facade with resource-specific
  groups; common result envelope; consistent timeout and error behavior;
  command-specific argument validation; examples for CRUD and subscription
  callbacks; clear separation between administrative CLI operations and the
  realtime transport.

## E.2 Deliberately rejected alternatives

| Alternative in proposal drafts | Decision | Reason |
| --- | --- | --- |
| Node `.mjs` SSE bridge | Rejected | Adds a second runtime and process boundary; Go agent already owns protocol, auth, SSE and lifecycle |
| Rust bridge | Rejected | Multiple language proposals conflict; Go is selected for one shipped implementation |
| Direct 4D HTTPRequest for all RTDB subscriptions | Rejected | Indefinite streaming and reconnect lifecycle require a dedicated owner |
| Direct launch of `firebase` from 4D | Rejected | Exposes command-line quoting and credential risks; agent is the single supervisor |
| Arbitrary `CLI.run(argv)` | Rejected | Breaks closed-catalog validation and expands the attack surface |
| Full firebase-tools compatibility | Rejected | Scope is a defined, testable command inventory, not a reimplementation |
| Deploy/emulator commands in v1 | Rejected | Long-running jobs, child process trees, ports and runtime dependencies need a separate job API |
| Automatic write retries | Rejected | A timed-out write may already have committed; replay can duplicate or overwrite data |

## E.3 Required implementation discipline

1. Treat the schemas and machine-readable contracts in `contracts/` as part of
   the product, not optional documentation.
2. Generate or validate the command catalog against `cli/catalog.go`; CI must
   fail on drift.
3. Keep host-side validation and agent-side validation aligned using shared
   contract vectors. Agent validation is mandatory even when 4D validates.
4. Keep all secrets out of argv, stdout, stderr, result objects, status objects,
   debug logs, crash reports and acceptance fixtures. Redaction tests must use
   unique canary values and assert that no canary survives.
5. Preserve upstream binary bytes exactly. Store source URL, release tag,
   platform, architecture, byte size, SHA256, signature evidence and license
   notices in the asset lock and acceptance report.
6. Use a disposable Firebase project for live tests. CI must use fake upstream
   and fake SSE fixtures and must never depend on production credentials.
7. Mark evidence `passed`, `failed`, or `not_run`. Cross-compilation is not
   native execution evidence. A locally passing build is not a release-ready
   claim while required host/platform evidence remains `not_run`.
8. Public methods return the specified result object. They must not display
   dialogs, install global error handlers, or throw routine operational errors.
9. The component must not create, mutate or delete files in the host project
   working directory unless the caller explicitly requested a file output.
10. Every public method and every documented example must have a corresponding
    contract test or be clearly labeled illustrative pseudocode.

## E.4 Developer deliverables checklist

- [ ] Repository scaffold and component identity match section 2.3 / section 4.
- [ ] Adoption gates G1–G8 have reproducible evidence.
- [ ] `contracts/` schemas, catalog, error codes, fixtures and help captures exist.
- [ ] Go agent finite protocol, process supervision, environment isolation,
      redaction and hash verification are implemented.
- [ ] Go agent RTDB SSE parser, authentication, reconnect, materialization,
      backpressure and shutdown are implemented.
- [ ] 4D public classes and internal worker/process classes match section 5
      and section 14.
- [ ] Both host-side and agent-side validation tests pass.
- [ ] Fake CLI and fake SSE integration tests pass on CI.
- [ ] Compiled component ZIP is tested from a clean installation.
- [ ] Documentation exists for every public class and all examples are executed.
- [ ] Acceptance report distinguishes native platform evidence from
      cross-compiled or translated evidence.
- [ ] Release ZIP, SHA256, source revision, asset-lock data and acceptance
      report are retained as release artifacts.

