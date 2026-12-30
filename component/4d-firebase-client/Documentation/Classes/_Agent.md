# _Agent (internal)

`_Agent` is the internal name for the lifecycle state held by `RealtimeClient`.
It validates `databaseURL`/`path`, owns the single worker, and maps protocol
frames to subscription objects. Host code must use `RealtimeClient`.
