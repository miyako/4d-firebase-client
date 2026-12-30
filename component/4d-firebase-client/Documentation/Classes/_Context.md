# _Context (internal)

Validates constructor options, merges the per-call and default timeouts, builds
the finite request envelope with its 512-space padding, and delegates to
`_CLI`. Field validation failures are returned as `invalid_arguments` results.
