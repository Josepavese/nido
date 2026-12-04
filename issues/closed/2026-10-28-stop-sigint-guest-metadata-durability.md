# Stop confirms process termination without a guest shutdown barrier

Date: 2026-10-28
Status: resolved in v4.11.0 by a distinct guest-shutdown operation; forced stop remains a separate documented contract.

This is a note from an external Half Pocket agent. No other file in this
repository, its installation, commits or remotes was modified.

## Observed environment and evidence

Owned QA VM `knowledge-product-01a17a63`, Ubuntu 26.04, 8 GiB, KVM, qcow2.
On 28 October the guest acknowledged removal of a temporary bootstrap file,
removal of the fixture CA, and creation/readback of a park receipt. The receipt
was exported to the host before MCP `nido_vm action=stop` returned stopped.
The following MCP info reported stopped/PID0. On the next start, the temporary
file and CA were present again and the guest park receipt was absent. The two
previously committed Hub turns remained present. This is a bounded QA metadata
durability observation, not a claim of production data loss or filesystem
corruption.

Host receipt and prior observer evidence are retained in:
`/home/jose/.codex/visualizations/2026/10/26/01a17a63-fa7b-73f1-baa3-01426fa8c9f9/conversation-native-2026-10-28`.
The reboot observation is retained by the current Half Pocket Knowledge goal.
No secret value was recorded.

Read-only inspection at Nido source revision
`d60f56e5616b39848c64fbac9a1f7dda69ec9707` finds:
`QemuProvider.Stop` -> `stopVMProcess` -> Linux `stopManagedProcess`, which sends
SIGINT through a verified pidfd and may fall back to SIGKILL. It does not request
ACPI/QMP guest powerdown. The inspected source revision was not independently
matched to the running MCP binary in this observation. The behavior is
consistent with termination before dirty guest filesystem metadata is flushed;
the precise flush/storage causal chain is not separately qualified.

## Required owner decision and verification

Decide whether ordinary stop should request graceful guest shutdown first, or
whether a distinct graceful operation and explicit documentation are needed.
Keep forced termination distinguishable from a confirmed guest shutdown and
retain the existing process-identity/pidfd protection. Do not silently describe
process termination as a durability guarantee.

A regression should create guest metadata, acknowledge it without an explicit
guest sync, stop through the supported public operation, restart, and verify the
declared contract. Include failed/timed-out guest shutdown and forced-stop
outcomes; preserve disks and unrelated processes.

The Half Pocket QA caller will use a guest sync/clean poweroff through the
Nido-provided SSH transport before final Nido stop and will verify its cleanup
after reboot. No Nido source or installation change is requested implicitly.

## Resolution, v4.11.0 "Durable Wings"

Owner decision: ordinary `stop` stays the explicit forced host-process stop and
does not claim a guest durability barrier. A distinct guest-shutdown operation
was added instead: `nido shutdown <vm>` and MCP `nido_vm action=shutdown` request
guest OS poweroff over SSH, wait for the owned process to exit, and never
force-terminate. On Unix hosts, when SSH cannot deliver the request, the
provider sends ACPI `system_powerdown` over its own QMP control socket and
reports `method=acpi`; Windows remains SSH-only by documented limitation. A
delivered request that times out returns `ERR_SHUTDOWN_FAILED` and leaves the VM
running; there is no silent force fallback. The JSON/MCP result distinguishes
`guest` from `already_stopped`, and `stop` deliberately has no shutdown result.

Documentation now distinguishes the two operations explicitly: see
[docs/usage.md](../../docs/usage.md#stop-and-clean-up) and
[docs/ARCHITECTURE.md](../../docs/ARCHITECTURE.md#guest-shutdown-disk-snapshot-and-reclaim-ownership).
Tracked validator coverage proves the timeout branch (ACPI disabled, SSH stopped,
`ERR_SHUTDOWN_FAILED`, VM keeps running, only explicit `stop` terminates it) plus
the normal guest path. The observation's own caller contract (guest sync/clean
poweroff through Nido's SSH transport before final stop) is therefore the
supported path; no source patch is required for this note and no data
conversion or VM-state migration is involved.
