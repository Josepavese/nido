# Everyday workflows

[Documentation](README.md) · [MCP](mcp.md) · [Images](images.md)

Use a distinct VM name for each disposable task. Commands here target that named
VM; run cleanup only after saving the outputs you need.

AMD64 and ARM64 host/guest selection, requirements and data-preserving upgrades:
[Architecture guide](architectures.md). Omitted architecture selects native; use `--arch`
on CLI, `arch` on MCP, or the TUI **Arch** selector for an explicit guest ISA.

## Provision and connect

```bash
nido images update
nido images info ubuntu:lts
nido spawn test-lab --image ubuntu:lts --memory 2048 --cpus 2
nido info test-lab --json
nido wait test-lab
nido ssh test-lab
```

Spawn starts QEMU; SSH becomes available after guest boot and cloud-init.
`nido wait` observes that readiness instead of relying on a fixed sleep.
Nido injects its SSH key into supported cloud images. The login user comes from
image metadata or configuration, and is shown by `nido info`. Do not assume
`root`. Supported Linux cloud-init guests receive administrator access through
sudo (or doas where applicable).

For extra provisioning, save this as `provision.yaml`:

```yaml
#cloud-config
package_update: true
packages:
  - git
  - make
```

```bash
nido spawn build-lab --image ubuntu:lts --user-data provision.yaml
nido wait build-lab
```

CLI `--user-data` takes a **file path**; MCP `user_data` takes the **file content**.
Cloud-config YAML and shell-script support depend on the guest. CirrOS accepts
shell user-data, not the full cloud-config feature set.

## Wait for the guest

`nido wait <name>` observes the guest through the same SSH channel used by
`nido ssh`: first the process, then SSH authentication, then cloud-init when the
image provides it. `--timeout` bounds the wait (default 180 seconds) and
`--json` returns the shared readiness object. Failures are classified
(`vm_not_running`, `process_exited`, `ssh_auth_failed`, `provisioning_error`,
`timeout`, ...) and the command exits non-zero. While the VM process is alive,
`nido info`, `nido ls --json` and the TUI show the last observation; a stale
observation from a previous process is hidden.

Readiness is an observation, not a guarantee: a later guest failure can still
occur. Use it to avoid retry loops and fixed sleeps, then handle SSH errors on
the actual guest operation. MCP exposes the same contract as
`nido_vm action=wait`; see [MCP](mcp.md).

## Forward a service port

```bash
nido spawn web-lab --image ubuntu:lts --port app:8080/tcp
nido info web-lab --json
```

CLI `config --port` replaces the saved service-forwarding list; include every
rule you still need. MCP also exposes individual `port_forward`, `port_unforward`
and `port_list` actions.

Automatic host ports are selected from the configured port range. Read back the
assigned endpoint instead of assuming a number. For a fixed mapping:

```bash
nido config web-lab --port app:8080:33000/tcp --json
nido info web-lab --json
```

QEMU user-mode forwarding binds to host loopback. Inside a guest, `127.0.0.1`
means that guest, not the host or another VM. Port changes are persistent
configuration; restart a running VM to apply them. Use a host-side broker when
coordinating multiple guests across platforms.

## Reuse a prepared environment

After provisioning a disposable source VM, shut down the guest cleanly before
saving its disk as a template:

```bash
nido shutdown build-lab --timeout 60
nido info build-lab
# After shutdown confirms the process has exited:
nido template create build-lab build-base
nido spawn test-next build-base
```

A template captures a disk environment, not live RAM or a running process.
Copied credentials, downloaded dependencies and project files remain in it;
prepare the guest accordingly before reuse. Linked clones reuse a base disk,
while every VM keeps its own writable changes.

## Change persistent VM settings

```bash
nido config test-lab --memory 4096 --cpus 4 --json
nido info test-lab --json
```

Changes take effect on the next start; they do not hot-plug resources.
Raw QEMU arguments are an ordered array:

```bash
nido config test-lab --qemu-arg=-fw_cfg --qemu-arg='name=opt/example,string=hello world' --json
nido config test-lab --cpus 2 --json       # preserve the saved raw argument list
nido config test-lab --clear-qemu-args --json
```

Providing arguments replaces the whole list. Omitting them preserves it.
`--clear-qemu-args` removes the list and cannot be combined with `--qemu-arg`.
`--qemu-arg=` is a literal empty argument, not a clear request. The MCP equivalent
is `nido_vm` / `config_update`: omit `raw_qemu_args` to preserve it, send `[]` to
clear it. `null` is rejected. See [MCP](mcp.md).

## Share files with a Linux guest using 9p

Prefer SSH transfer for simple uploads. For a deliberately shared host directory,
QEMU 9p can be supplied through raw arguments when your QEMU build and Linux guest
support it. Create a dedicated host directory, not a mount of your whole home:

```bash
mkdir -p /path/to/task-share
nido config test-lab \
  --qemu-arg=-virtfs \
  --qemu-arg='local,path=/path/to/task-share,mount_tag=taskshare,security_model=mapped-xattr,id=taskshare' \
  --json
```

Start the stopped VM, then mount inside the guest:

```bash
nido start test-lab
nido ssh test-lab sudo mkdir -p /mnt/taskshare
nido ssh test-lab sudo mount -t 9p -o trans=virtio,version=9p2000.L taskshare /mnt/taskshare
```

This replaces any existing raw arguments, so include arguments you still need.
The share exposes host files to guest writes; `readonly=on` on the QEMU share
option is available for a read-only export. To remove it, unmount in the guest,
shut down the guest, clear the saved arguments, and start again. This is a QEMU
Linux-guest workflow, not a portable Nido shared-folder API or a Windows share.

## Recover a VM paused by a disk I/O error

On Linux and macOS, `nido info` and `nido ls` report `io-error` when QEMU
has suspended execution after a disk error. The VM still owns its process,
memory and disk. A host volume that ran out of space must have capacity restored
before you resume. Check the host storage that holds the affected disk and fix
any other I/O problem before attempting recovery.

```bash
nido info test-lab --json
nido resume test-lab --json
nido wait test-lab
```

Fleet shows the same state. Select the VM and press `r` to resume. Resume
confirms that QEMU reports runnable vCPUs. Use `wait` to check guest readiness
and verify the interrupted operation from inside the guest. If the state
returns to `io-error`, check host storage again. `unknown` means QEMU did not
confirm execution, for example when its control socket was busy.

On Windows hosts, inspect `vm.io_error` in the event stream. Managed resume
requires the control socket available on Linux and macOS.

## Stop and clean up

Prefer guest shutdown for filesystem consistency:

```bash
nido shutdown test-lab
nido info test-lab
```

`nido shutdown` requests guest OS poweroff before the managed process exits. It
normally uses SSH and the Nido-managed guest user's passwordless sudo, as in
Nido-created cloud guests. On Unix hosts, when the SSH request cannot be
delivered (for example the guest has no reachable SSH service), Nido asks the
provider-owned QEMU control socket for an ACPI powerdown instead; Windows hosts
have no controllable QMP endpoint and keep the SSH path. This is a documented
limitation: on Windows a guest with no reachable SSH service cannot be stopped by
`nido shutdown`; use the explicit forced `nido stop` only when its weaker
durability contract is acceptable. The result records the channel as `method=ssh`
or `method=acpi` when the VM was stopped.

It never falls back to a forced process kill: if the guest cannot complete its
shutdown before `--timeout` (default 60 seconds, maximum 300), the command exits
non-zero and leaves the VM running so data is not silently discarded. A request
that was already delivered but timed out is not retried over ACPI.

If you need to terminate the managed VM process, `nido stop test-lab` verifies its
identity and waits for exit. It is a forced host-process stop and does not claim
a clean guest shutdown. Guest metadata that was not persisted before the stop is not covered by a
durability guarantee:
the guest may replay or lose recently acknowledged but unsynced writes after the
next boot. The stop JSON deliberately has no `shutdown` object; only
`nido shutdown` reports a confirmed guest mode. If the CLI is interrupted while
`stop` is running, inspect `nido info` before retrying; do not interpret a
partially cleaned run directory as a clean guest shutdown. After preserving
useful data, delete only the VM you own:

```bash
nido delete test-lab
```

`nido prune` deletes **all stopped VMs**. It is not a task-scoped cleanup command.
`nido uninstall` removes installation data and is not an upgrade procedure.
Use `nido cache ls` and dependency-aware cache removal to manage downloaded images.
Do not manually delete backing files used by VM disks or templates.

## Snapshot a stopped VM

Snapshots are disk-only internal QCOW2 snapshots. They are useful before an
upgrade or a risky test when you want a rollback point, and they deliberately do
not capture guest RAM or a live process:

```bash
nido shutdown test-lab
nido snapshot create test-lab before-upgrade
nido snapshot list test-lab
# mutate the stopped or restarted disk...
nido shutdown test-lab
nido snapshot restore test-lab before-upgrade
nido snapshot delete test-lab before-upgrade
```

Create, list, restore and delete require a stopped VM; attempting them while the
VM is running returns `ERR_SNAPSHOT_FAILED` rather than modifying an open image.
Snapshot tags may contain spaces, including tags created by an external
`qemu-img snapshot`; Nido lists and can restore/delete those tags. Leading or
trailing whitespace, path separators, control characters and tags longer than
128 bytes are rejected because they are ambiguous or unsafe to round-trip. Quote
tags containing spaces in the shell.

Nido serializes its own snapshot commands per VM with a provider-owned lease and
`qemu-img` also takes its own image lock. A concurrent operation is reported as
busy, not queued; wait and retry. There is no speculative free-space threshold:
`qemu-img` remains authoritative, and an out-of-space failure is reported as
such rather than pretending the snapshot exists. Restoring reverts the disk to
the snapshot contents, clears the previous readiness observation, and leaves the
VM stopped. Snapshot deletion frees the snapshot metadata logically, but the
QCOW2 file itself may not shrink until the disk is rewritten or converted.
Snapshots are local to one VM's overlay disk and do not replace templates or a
full backup.

## Reclaim host blocks from a stopped VM

Deleting files inside a guest does not always return their host blocks. Nido
attaches virtio disks without guest discard, so a deleted file can stay
allocated in the VM overlay until the disk is rewritten. `nido reclaim` rewrites
one stopped VM's QCOW2 disk with `qemu-img convert`, dropping unallocated and
zero clusters, and reports the host allocation that was actually released:

```bash
nido shutdown test-lab
nido reclaim test-lab --json
nido reclaim test-lab --scratch /mnt/fast-ssd
```

The command is offline and per-VM: it requires a stopped VM, never stops or
starts one, and does not delete the VM, its metadata or its backing chain.
Before rewriting it prints the plan: `allocated_bytes` (host blocks in use),
`payload_bytes` (data clusters the top image holds), `eligible_bytes` (estimated
release), `estimated_after_bytes` (worst case without zero detection),
`scratch_required_bytes`, plus free space on the scratch directory and the VM
volume. The measured `reclaimed_bytes` in the result is authoritative: data
clusters that already read as zeros are also dropped, so the real release can
differ from the estimate. `--scratch` places the intermediate image
on another volume; it must have room for the estimated rewrite. The original
disk stays in place until the candidate passes `qemu-img check`, matches the
original content with `qemu-img compare`, and is flushed; replacement is one
atomic rename, so an interruption leaves the original bootable. When the
rewrite would not release at least 1 MiB, the original is kept and the JSON
result is `unchanged`.

Unsupported layouts are refused before any mutation: non-QCOW2 disks, encrypted
images, internal snapshots or bitmaps (which `qemu-img convert` cannot
preserve), external data files, symbolic links, missing backing files and
unknown backing formats. A running VM, or a concurrent Nido disk operation on
the same VM, is also refused. Failures use `ERR_RECLAIM_UNSUPPORTED`,
`ERR_RECLAIM_NO_SPACE`, `ERR_RECLAIM_BUSY` or `ERR_RECLAIM_FAILED`.

Reclaim reads the disk offline: data that is still allocated and non-zero
cannot be distinguished from live guest data, so non-zero deleted data is not
reclaimed. Zero-filled data written by the guest is reclaimed. Nido's virtio
disks do not advertise discard, so a guest `fstrim` does not by itself release
host blocks; overwrite deleted data with zeros inside the guest before stopping
it, or keep the documented limitation. Snapshot deletion has the same rewrite
limitation documented above.

## Isolation and storage

The default state root is `~/.nido` (Windows: `%USERPROFILE%\.nido`). Inspect
`nido config --json` before changing paths. `BACKUP_DIR` stores compressed disk
templates; active VM disks remain under `~/.nido/vms`. Its name does not imply
a second recovery copy of every VM.
`IMAGE_DIR` owns the downloaded image cache. Changing a path does not migrate
existing files. See [configuration](../config/README.md).

VM disks persist until explicitly deleted. With linked clones, plan capacity
for the shared bases **plus** all guest writes, templates, download staging and
logs. Downloaded images, VM disks and templates are different resources.

Each VM has a separate guest kernel. Forwarded services, host directories and
PCI passthrough intentionally connect guest and host resources. Treat those
connections as explicit grants. PCI support varies by host and device; primary
display protection and IOMMU checks do not qualify every GPU or peripheral.
See [hardware contracts and qualification limits](ARCHITECTURE.md#qualification-and-cutover-limits).

## Follow core changes

```bash
nido events
nido events --json
```

Each JSON line is a normal CLI response envelope with one event in `data`.
Ctrl+C closes the stream. Multiple TUI sessions refresh from the same broker,
including changes made by CLI, MCP or external metadata publication. Runtime
QMP detail is advisory; process termination and guest readiness are separate
observations. See [events](events.md) and [MCP subscriptions](mcp.md).
