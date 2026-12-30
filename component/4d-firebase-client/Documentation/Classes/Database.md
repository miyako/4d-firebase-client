# Database

`$tools.database` returns `cs.Database` and implements the complete Realtime
Database command group. Paths are absolute database paths beginning with `/`.

| Method | Command | Confirmation |
| --- | --- | --- |
| `get($path; $options)` | `database.get` | — |
| `set($path; $value; $options)` | `database.set` | `force`, `confirmProject`, `confirmRoot` |
| `push($path; $value; $options)` | `database.push` | — |
| `update($path; $object; $options)` | `database.update` | `force`, `confirmProject`, `confirmRoot` |
| `remove($path; $options)` | `database.remove` | `force`, `confirmProject`, `confirmRoot` |
| `instancesList($options)` | `database.instances.list` | — |
| `settingsGet($path; $options)` | `database.settings.get` | — |
| `settingsSet($path; $value; $options)` | `database.settings.set` | `force`, `confirmProject` |

`get` options: `instance`, `shallow`, `orderBy`, `orderByKey`, `orderByValue`,
`limitToFirst`, `limitToLast`, `startAt`, `endAt`, `equalTo`, `outputFile`
(`4D.File`) and `overwrite`. Writes accept `instance`, `disableTriggers`, and for
the three destructive methods the confirmation options above. `$value` can be
any JSON-compatible 4D value, or pass `inputFile : 4D.File` instead. Root writes
require `confirmRoot : True`; project-scoped writes require `confirmProject`.

The agent translates confirmation into the verified upstream `--force` flag and
never retries a write after a timeout or network failure.
