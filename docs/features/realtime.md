# Realtime Database subscriptions

`RealtimeClient` starts `firebase-agent serve` once. Each `subscribe` call sends
a padded NDJSON `subscribe` frame with a subscription ID, a validated HTTPS
`databaseURL` (or loopback HTTP only when `allowEmulator` is true), an absolute
`path`, and an auth object. The agent owns a small SSE client and validates
every response line and frame bound internally; Node.js, WebSocket and polling
are not used.

The agent shares connection/auth work among subscriptions where possible. It
materializes the initial tree, emits a `resync` event, then emits path-scoped
`put`/`patch` events. Reconnects use bounded backoff and an epoch; a sequence
gap or malformed frame fails the client rather than reordering data. Token
acquisition supports `none`, `idToken`, and service-account credentials read
from an absolute file path. Service-account private keys stay in the agent and
are never returned or logged. Fixed Google token endpoints are used; a
`FIREBASE_TOKEN` is ignored.

Statuses are `starting`, `running`, `reconnecting`, `failed` and `stopped`.
Exactly one terminal status is delivered per subscription. `running` follows
token acquisition and the first event; that event carries `resync : True`.
Events and statuses are fresh immutable snapshots. Callback exceptions are
contained and reported via `callbackError`; overflow is explicit
`queue_overflow` and events are never coalesced or reordered. Stop closes the
worker and terminates a fresh call through `RealtimeClient.terminate()`.

The authoritative frame shapes, limits, sharing rules and security constraints
are in `DESIGN.md` sections 7–9 and 14. Upstream version and asset hashes are in
`cli/asset-lock.json`.
