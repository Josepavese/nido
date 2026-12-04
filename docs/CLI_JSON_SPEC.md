# Nido CLI JSON Output Specification

## Purpose

This document defines the **stable JSON output** format for Nido CLI commands used by automation and agent clients.
Human output remains unchanged unless `--json` is passed.

## Activation

Add the `--json` flag to supported commands:

```bash
nido ls --json
nido info my-vm --json
```

## Envelope

All JSON responses share a single envelope:

```json
{
  "schema_version": "1.0",
  "command": "ls",
  "status": "ok",
  "timestamp": "2026-01-08T12:00:00Z",
  "data": {}
}
```

Fields:

- `schema_version`: Contract version (SemVer).
- `command`: The CLI command or subcommand.
- `status`: `ok` or `error`.
- `timestamp`: RFC 3339 timestamp (UTC).
- `data`: Result payload for success.
- `error`: Error object for failures.

## Error Object (RFC 7807‑inspired)

When `status=error`, the response includes an error object:

```json
{
  "type": "about:blank",
  "title": "VM not found",
  "detail": "No VM named 'ghost-vm' exists.",
  "code": "ERR_NOT_FOUND",
  "hint": "Check the VM name and try again."
}
```

Fields:

- `type`: Problem type URI (default `about:blank`).
- `title`: Short, human‑readable summary.
- `detail`: Human‑readable explanation.
- `instance`: Optional identifier for this occurrence.
- `code`: Stable error code.
- `hint`: Optional actionable suggestion.
- `details`: Optional debug payload.

### Error Codes (Initial Set)

- `ERR_INVALID_ARGS`
- `ERR_INVALID_ARGUMENT`
- `ERR_NOT_FOUND`
- `ERR_NOT_READY`
- `ERR_WAIT_FAILED`
- `ERR_RESUME_FAILED`
- `ERR_SHUTDOWN_FAILED`
- `ERR_SNAPSHOT_FAILED`
- `ERR_IO`
- `ERR_DEPENDENCY`
- `ERR_PERMISSION`
- `ERR_INTERNAL`
- `ERR_NOT_IMPLEMENTED`

## Supported Commands

The following commands support `--json`:

- `ls`
- `info`
- `spawn`
- `start`
- `stop`
- `shutdown`
- `delete`
- `prune`
- `snapshot create|list|restore|delete`
- `reclaim <name>`
- `template list|create|delete`
- `image list|pull|info|remove|update`
- `blueprint list|info|build`
- `cache ls|info|rm|prune`
- `version`
- `doctor`
- `accel list`
- `config`
- `register`

## Payload Shapes (Summary)

### `ls`

`data.vms[]`: name, state, pid, ssh_port, vnc_port, ssh_user, readiness (optional observed guest state)

### `info`

`data.vm`: name, state, ip, ssh_user, ssh_port, vnc_port, raw_qemu_args, readiness (optional observed guest state)

On Linux and macOS, `state` in `ls` and `info` is `running`, `stopped`,
`paused`, `io-error`, or `unknown`. `io-error` is a QEMU disk I/O pause with
a live process. `unknown` means execution could not be confirmed. Windows
keeps reporting process liveness through these reads.

### `resume`

`data.action` contains `name` and `result="running"`. The result confirms
QEMU vCPU execution on the existing process. The action also succeeds for a
guest already running. Errors use `ERR_RESUME_FAILED` and a non-zero exit
status. Inspect `info` before retrying an interrupted or failed request.

### `wait`

`data.action`: name and result (`ready`).
`data.readiness`: `ready` (boolean), `state`, `phase`, `pid`, `attempts`,
`provisioning` (`absent`, `running`, `done`, `degraded` or `error`), optional
`failure`, optional bounded `detail`, `checked_at` (RFC 3339 UTC) and
`duration_ms`.

A guest that is not ready before the timeout is reported as `status: error` with
code `ERR_NOT_READY`; the readiness observation is in `error.details` and the
command exits non-zero. An invalid timeout uses `ERR_INVALID_ARGUMENT`; an
infrastructure failure uses `ERR_WAIT_FAILED`.

### `spawn|start|stop|delete|prune`

`data.action` or `data.removed_count`. A `stop` action reports only
`name`/`result=stopped`; it never includes the `shutdown` object used by a
confirmed guest poweroff, because forced process termination provides no guest
durability guarantee.

### `shutdown`

`data.action`: name and result (`stopped`).
`data.shutdown`: `name`, `mode` (`guest` or `already_stopped`), optional
`method` (`ssh` or `acpi`), optional `pid`, and `duration_ms`.

`mode=guest` means the guest completed a requested poweroff and the owned QEMU
process exited. `method` identifies the request channel; `acpi` is used only
when SSH could not deliver the request and a provider-owned QMP control socket
is available. Windows hosts do not expose that controllable endpoint, so
`shutdown` is SSH-only there; a guest without reachable SSH cannot use this
contract. `already_stopped` means there was no running guest to ask and has no
`method`.
Timeout or guest failure is `status: error` with code `ERR_SHUTDOWN_FAILED`; the
VM is not force-terminated. An invalid timeout uses `ERR_INVALID_ARGUMENT`.

```bash
nido shutdown agent-01 --timeout 120 --json
```

### `snapshot create|list|restore|delete`

All snapshot operations require a stopped VM and return code
`ERR_SNAPSHOT_FAILED` otherwise. Tags may contain spaces (quote them in the
shell), but leading/trailing whitespace, path separators, control characters and
tags longer than 128 bytes are rejected with `ERR_SNAPSHOT_FAILED`. Concurrent
Nido snapshot commands for the same VM return a busy error instead of queuing.

- `snapshot create`: `data.action` with `name`, `snapshot` and `result`
  (`created`); `data.snapshot` is the created `{id,name,vm_size,created_at}`.
- `snapshot list`: `data.action` and `data.snapshots[]`; each entry has `id`,
  `name`, optional `vm_size` and `created_at`. Empty lists are encoded as `[]`.
- `snapshot restore`: `data.action` with `result=restored`.
- `snapshot delete`: `data.action` with `result=deleted`.

`created_at` is `qemu-img`'s local date/time string. Snapshot IDs and dates are
informational; use the snapshot `name` for restore and delete. Snapshots are
disk-only and do not include guest memory or runtime metadata.

### `reclaim <name>`

`reclaim` rewrites one stopped VM's QCOW2 disk to release host blocks that do
not hold live data. It requires a stopped VM and returns
`ERR_RECLAIM_UNSUPPORTED` for layouts it cannot preserve (non-QCOW2, encrypted,
internal snapshots or bitmaps, external data file, missing backing file,
symbolic link), `ERR_RECLAIM_NO_SPACE` when measured free space is below the
estimate, `ERR_RECLAIM_BUSY` when another Nido disk operation holds the VM, and
`ERR_RECLAIM_FAILED` otherwise. `--scratch DIR` places the intermediate image
on another volume.

- `data.action`: `name` and `result` (`reclaimed` or `unchanged`).
- `data.reclaim`: the plan and outcome: `vm`, `disk_path`, `format`, optional
  `backing_path`, `virtual_size_bytes`, `allocated_bytes`, `payload_bytes`,
  `eligible_bytes`, `estimated_after_bytes`, `scratch_dir`,
  `scratch_required_bytes`, `scratch_free_bytes`, `disk_free_bytes`,
  `after_bytes`, `reclaimed_bytes`, `rewritten`, `verified`, `scratch_used`.

`allocated_bytes`, `payload_bytes`, `eligible_bytes` and
`estimated_after_bytes` are preflight estimates; `reclaimed_bytes` is the host
allocation released, measured after verification. Data clusters that already
read as zeros are dropped by the rewrite, so the measured release can be
larger than the estimate. The original disk is replaced only after `qemu-img check`
and `qemu-img compare` succeed, then atomically renamed, so an interruption
leaves the original bootable. Data the guest deleted without TRIM is reclaimed
only when it reads back as zeros.

### `template list`

`data.templates[]`: template names as strings. Empty lists are encoded as `[]`, not `null`.

### `image list`

`data.images[]`: name, display_name, version, registry, kind (`image` or `blueprint`), size_bytes, aliases, downloaded, output_tag

### `image pull|update`

`data.action`: name, version, result

### `blueprint list`

`data.blueprints[]`: name, display_name, description, version, source, output_image, output_tag, output_path, built

### `blueprint info`

`data.blueprint`: name, display_name, description, version, source, path, output_image, output_tag, output_path, built, cpu, memory, timeout

### `blueprint build`

`data`: result (`built` or `ready`), blueprint, output_image, output_tag, output_path

### `cache ls`

`data.cache[]`: name, version, size

### `cache info`

`data.stats`: total_images, total_size, oldest, newest

### `doctor`

`data.reports[]`: raw diagnostic lines  
`data.summary`: total, passed, failed

### `config`

`data.config_path`: configuration file path.
`data.config`: `backup_dir`, `ssh_user`, `image_dir`, `linked_clones`, `theme`,
`port_range_start`, `port_range_end`, and the `tui` layout object.

### `register`

`data.mcpServers`: MCP configuration block

## Compatibility Rules

- **Non‑JSON output is unchanged** unless `--json` is passed.
- Additive fields are allowed in minor schema versions.
- Breaking changes require a major schema version bump.

## References

- CLI Guidelines: <https://clig.dev/>
- RFC 7807 (Problem Details): <https://www.rfc-editor.org/rfc/rfc7807>
- RFC 3339 (Timestamps): <https://www.rfc-editor.org/rfc/rfc3339>
- JSON Schema: <https://json-schema.org/>

## Event stream

`nido events --json` is a streaming command. It writes NDJSON: each line is a
complete standard response envelope with `command: "events"` and one event in
`data`. Read line by line rather than parsing stdout as one JSON document.
`data` carries version, epoch, sequence, timestamp, source, kind, optional
operation identity/action, VM, resource URIs and a snapshot marker. A resync
barrier requires resource refresh; snapshots use its sequence watermark.
The stream ends on Ctrl+C. See [event semantics](events.md).

VM list/detail and catalog entries include `arch` (`amd64` or `arm64`). VM detail
includes `virtualization_capability` with the HAL accelerator and CPU model;
this is capability information, not a runtime QMP observation. Native image
resolution accepts omitted/`auto` architecture; explicit variants never silently
fall back to another ISA. Automatic state preparation is silent on success and
preserves the normal JSON/MCP protocol. `migrate --json` remains an explicit
adoption/recovery operation and reports the number of records it converts.
