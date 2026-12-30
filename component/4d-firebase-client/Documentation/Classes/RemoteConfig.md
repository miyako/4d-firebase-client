# RemoteConfig

`$tools.remoteConfig` returns `cs.RemoteConfig`.

| Method | Command |
| --- | --- |
| `get($options)` | `remoteconfig.get` |
| `versionsList($options)` | `remoteconfig.versions.list` |
| `rollback($version : Integer; $options)` | `remoteconfig.rollback` |

`get` accepts `version` and `outputFile` (`4D.File`). `rollback` accepts
`force` and `confirmProject`; the agent uses the verified upstream
`--version-number` spelling.
