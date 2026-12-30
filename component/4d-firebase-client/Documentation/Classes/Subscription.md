# Subscription

A `Subscription` is returned by `RealtimeClient.subscribe` and is not
constructed directly by host code.

| Member | Purpose |
| --- | --- |
| `id`, `status` | Identifier and latest immutable status text |
| `close()` | Sends `unsubscribe` and marks the local subscription stopped |

The subscription forwards `onStatus`, `onEvent`, `onError` and `onAuthRefresh`
to the delegate passed in the subscription options. Every delivered object is a
fresh snapshot.
