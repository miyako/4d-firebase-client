# Auth

`$tools.auth` returns `cs.Auth`.

| Method | Command |
| --- | --- |
| `export($outputFile : 4D.File; $options)` | `auth.export` |

`export` always targets a host `4D.File` and accepts `format` (`json` or `csv`),
`overwrite`, `force` and `confirmProject`. The project confirmation is required
before the destructive export can touch the output file.
