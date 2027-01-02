# 4d-firebase-client — FirebaseTools for 4D

A CLI-backed 4D component exposing a closed catalog of official Firebase CLI
commands plus a Realtime Database subscription client. The bundled executable
is `firebase-agent`, written in **Go** with the standard library only. The host
namespace is `FirebaseTools` and the repository/package identity is
`4d-firebase-client`.

Version `0.1.0` is prefix-free SemVer. Do not confuse component release tags
with host-aligned Follow 4D tags such as `20.2.3` or R-release tags such as
`20R3.2`; see the [Follow 4D reference](https://blog.4d.com/follow-4d-version-a-smarter-way-to-manage-your-dependencies/).
The manifest records `"tag": "0.1.0"` and this component is not published by
the normal build. The legacy prefixed tag `v0.1.0` is rejected; a build of that
release must use the prefix-free tag `0.1.0`.

| Probe | Output |
| --- | --- |
| `firebase-agent --version` | `{"protocol":1,"version":"21.0.2"}` |

## Architecture

* 4D classes validate host input and launch `firebase-agent` with
  `4D.SystemWorker`; no shell, Node.js or 4D plug-in is involved.
* `firebase-agent exec` handles one finite request from stdin and emits one JSON
  result. `firebase-agent serve` uses NDJSON frames and an internal SSE client
  for realtime work.
* The pinned upstream is firebase/firebase-tools **v16.0.1**, commit
  `357e22ea48ad321014bb86bc19b835c6e549ca36`, stored in `cli/asset-lock.json`.
  Production invocation first verifies the embedded upstream SHA256 and never
  falls back to a system installation.
* Supported hosts are macOS universal and Windows x64. Windows ARM64 is not
  supported. Target 4D 21 LTS or newer.

Feature classes: `Tools`, `Projects`, `Apps`, `Database`, `Firestore`,
`Functions`, `Auth`, `RemoteConfig`, `Extensions`, `RealtimeClient`,
`Subscription`. Internal classes: `_CLI`, `_Process`, `_Agent`, `_Context`,
`_Validate`, `_RealtimeHost`. Host examples use
`cs.FirebaseTools.Tools`; internal code uses `cs.Tools`.

## Quick start

```4d
var $tool : cs.FirebaseTools.Tools
var $result : Object
$tool:=cs.FirebaseTools.Tools.new("macOS-universal"; New object( \
  "project"; "demo-project"; \
  "cwd"; Folder("/path/to/host").platformPath; \
  "profile"; Folder("/path/to/profile").platformPath))
$result:=$tool.projects.list(New object)
```

Class documentation is under
[Documentation/Classes](component/4d-firebase-client/Documentation/Classes/Tools.md).
The machine-readable contract is in [contracts](contracts/README.md).

## Commands and errors

`contracts/command-catalog.json` is the closed catalog checked against
`cli/catalog.go` by `python3 scripts/generate_feature_contracts.py --check`.
`contracts/error-codes.json` defines stable error codes. The 4D API returns
`ok : Boolean`; failures carry `error.code`, `error.message`, and the streams
and exit status when an upstream process actually ran. Writes translate the
host confirmation options into the verified upstream `--force` flag and are
never retried after an ambiguous timeout.

## Building and checking

```sh
python3 -m unittest discover -s tests -v
python3 scripts/generate_icons.py --check
python3 scripts/build_cli.py --root . --target macos-arm64
python3 scripts/import_upstream.py --root .
python3 scripts/generate_feature_contracts.py --check
python3 scripts/test_4d.py --root . --tool4d /path/to/tool4d
```

`import_upstream.py` verifies both pinned assets before copying them into
`component/4d-firebase-client/Resources/bin/{macOS,Windows}` and preserves the
upstream license under `Resources/licenses/firebase-tools/LICENSE`.
Host tests use the same revision, source and compiled package checks described
in `AGENTS.md`; local Apple Silicon success is partial acceptance and never
`release_ready`.

## Realtime

`RealtimeClient` starts one `serve` process per client and shares it across
subscriptions. The agent opens an SSE connection to the database with the
selected host auth, materializes initial values, reconnects with bounded
backoff, requests a fresh token when the host supports it, and reports final
statuses. See [the realtime specification](docs/features/realtime.md) and
[RealtimeClient](component/4d-firebase-client/Documentation/Classes/RealtimeClient.md).


## Release validation and credential setup

The release profile is described by [workflow-contract.json](workflow-contract.json)
and checked locally with `python3 scripts/workflow_contract.py --root .`. Install
the pinned validator requirements with
`python3 -m pip install -r tooling/requirements-workflow.txt` before running the
workflow contract checks. These checks validate configuration and workflow
wiring; they do not build, sign or publish.

For the user-owned signing setup, follow the
[user-owned-credential-setup-and-reuse](AGENTS.md#user-owned-credential-setup-and-reuse)
handoff and use [scripts/set-release-secrets.sh](scripts/set-release-secrets.sh)
to register the six required repository secret names. Local unsigned acceptance
otherwise needs no signing credentials.


## Component package layout and releases

The authoritative component version is stored in the root `Info.plist` and is
synchronized with `package.json`, `template.json`, CLI metadata, documentation
and host contracts. Release archives contain `<repository>.4dbase/Contents/`
with `Contents/Info.plist` and the component resources under `Contents/`.

For tool4d 20.8 host acceptance only, `scripts/test_4d.py` stages a temporary
exact-byte runtime view with the archived `.4DZ`, `Resources`, and `Libraries`
adjacent to one another. This view is test-only and is never substituted for the
strict `Contents/`-based release ZIP.

Run **Build** on `main` with the optional semantic `mode` input (patch is the
default). One dispatch bumps and synchronizes the plist and other version
surfaces, commits the prepared source, validates that exact commit, and uses
the bumped version as the prefix-free tag. The former standalone version-bump
workflow is no longer used. Existing tags, releases and signing policy entries
are not rewritten.
