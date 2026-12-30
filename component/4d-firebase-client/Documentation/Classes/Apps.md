# Apps

`$tools.apps` returns `cs.Apps`.

| Method | Command |
| --- | --- |
| `list($platform : Text; $options : Object)` | `apps.list` |
| `sdkConfig($platform : Text; $appId : Text; $options : Object)` | `apps.sdkconfig` |

Platform is `ios`, `android` or `web` (case-insensitive); an empty platform asks
the CLI to list all platforms. `sdkConfig` is a sensitive read and returns text
through `value`. Pass a `4D.File` in `$options.outputFile` to write the SDK
configuration to a host file; `$options.overwrite` controls replacement.
