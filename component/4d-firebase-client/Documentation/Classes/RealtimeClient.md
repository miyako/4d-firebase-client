# RealtimeClient

`cs.RealtimeClient.new($target : Text; $options : Object)` starts one supervised
`firebase-agent serve` process and opens an SSE subscription for each
`subscribe` call. It does not use a WebSocket, polling or Node.js.

| Member | Purpose |
| --- | --- |
| `subscribe($options) : Subscription` | Adds a subscription and returns immediately |
| `unsubscribe($id : Text)` | Stops one subscription |
| `stop()` | Requests graceful shutdown of the agent |
| `terminate()` | Forces the SystemWorker to stop; usable from a fresh instance |
| `subscriptionIDs() : Collection` | Current subscription identifiers |
| `ready`, `failed` | Agent lifecycle flags |

Subscription options: `id` (default UUID), `databaseURL` (HTTPS database URL,
or loopback HTTP only when `allowEmulator` is true), `path`, `auth`, `delegate`
and `allowEmulator`. The agent materializes the tree and delivers events with
`event`, `path`, `data`, `basePath`, `epoch`, `seq`, and `resync` where
applicable.

Auth is either `{"kind":"none"}`, `{"kind":"idToken","idToken":"…","expiresAt":"…"}`
or `{"kind":"serviceAccount","credentialsFile":"/absolute/path.json"}`. The
agent refreshes tokens as needed; a delegate may implement `onAuthRefresh` and
return a new `idToken`/`expiresAt`.

Callbacks run in the host process through the SystemWorker callback context in
this release. A callback must return promptly; events are bounded and an
overflow produces an explicit `queue_overflow` status. Host code that needs
results in another process must marshal them itself. Copy listener objects per
subscription and do not rely on shared mutable state.

```4d
var $listener : Object
var $client : cs.FirebaseTools.RealtimeClient
// $listener is a host class instance implementing onStatus/onEvent/onError.
$client:=cs.FirebaseTools.RealtimeClient.new($target; New object("cwd"; $cwd; \
  "profile"; $profile))
$subscription:=$client.subscribe(New object("id"; "rooms"; "databaseURL"; \
  "https://demo-default-rtdb.firebaseio.com/"; "path"; "/rooms"; \
  "auth"; New object("kind"; "none"); "delegate"; $listener))
```

`docs/features/realtime.md` contains the wire protocol and failure semantics.
