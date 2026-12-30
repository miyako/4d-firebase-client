# Upstream help verification

Captured from firebase-tools v16.0.1 (`firebase-tools-macos`,
SHA256 `f17fa897383f5cb351eb5e8821f4815a2816a20d73b74a7c1ff1e5228ebc5522`).

Two flags in the consolidated specification differ from the shipped v16.0.1 CLI:

* destructive database commands use `--force` (the CLI has no `--confirm` flag);
* `remoteconfig:rollback` uses `--version-number`.

The implementation follows the verified upstream help. Host-side confirmation
(`force`, `confirmProject`, `confirmRoot`) remains enforced before any write.
