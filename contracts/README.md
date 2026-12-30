# Contracts

`command-catalog.json`, `release-catalog.json`, and `error-codes.json` are the
single source of truth shared by the Go agent and the 4D classes.
`request.schema.json`, `result.schema.json`, and `frame.schema.json` document the
wire shapes. `scripts/generate_feature_contracts.py --check` regenerates and
validates the catalog against the Go implementation and fails on drift.
