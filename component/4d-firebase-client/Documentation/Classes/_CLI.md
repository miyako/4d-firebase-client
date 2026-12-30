# _CLI (internal)

Resolves `firebase-agent` only from the component's `/RESOURCES/bin` target
directory, never from PATH, the host application file or a runtime download.
It executes finite requests, parses the framed result, and exposes
`Tools.version` verification. See [Tools](Tools.md) for the host API.
