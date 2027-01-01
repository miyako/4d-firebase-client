# Tools

`cs.FirebaseTools.Tools.new($target : Text; $options : Object)` is the entry point.
Inside the component use `cs.Tools`.

Constructor options: `target` (`macOS-universal` or `Windows-x64`), `project`,
`cwd`, `profile`, `credentialsFile`, `account`, `timeoutMs`, `proxy` and `debug`.
The constructor does not launch a process. Every method returns an Object with
`ok : Boolean`; failures carry `error.code` and `error.message`.

| Method | Result |
| --- | --- |
| `projects`, `apps`, `database`, `firestore`, `functions`, `auth`, `remoteConfig`, `extensions` | Group object |
| `version()` | Agent and pinned upstream versions; verifies the upstream executable hash |
| `verify()` | Verifies the pinned CLI and returns its version |
| `capabilities()` | Catalog commands and limits |

```4d
var $options : Object
var $tool : cs.FirebaseTools.Tools
var $result : Object
$options:=New object("target"; "macOS-universal"; "project"; "demo-project"; \
  "cwd"; Folder("/path/to/host").platformPath; "profile"; Folder("/path/to/profile").platformPath)
$tool:=cs.FirebaseTools.Tools.new("macOS-universal"; $options)
$result:=$tool.projects.list(New object)
If ($result.ok)
  // $result.value is the decoded JSON result
End if
```

The CLI protocol probe returns `{"protocol":1,"version":"21.0.1"}`.
