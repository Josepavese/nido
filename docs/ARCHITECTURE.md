# Runtime boundaries and audit

Nido supports Linux, macOS and Windows. The CLI, TUI and MCP express VM intent
through `provider.VMProvider`. They do not retain a concrete QEMU provider,
construct native processes, or discover host PCI devices themselves.

## Current contracts

- `internal/hardware.Host` owns virtualization capabilities, PCI inventory,
  per-VM exclusive leases, device preparation and restoration. Native backends
  are selected at build time. Missing support is an explicit error; an empty
  accelerator capability means software emulation, never hardware acceleration.
- `internal/pkg/sysutil` is the PAL for native commands, process cancellation,
  stream consumers, privileged writes, executable discovery and atomic
  publication without replacement. Its native backends contain platform APIs.
  `HostIO` and `HTTPClient` can be substituted without native device access.
- `internal/provider` implements the VM contract using the injected HAL.
  QEMU launch, PID identity and control-channel adapters are build-specific.
  CLI/MCP/TUI receive structured SSH argv; shell text is rendered separately.
  Stop means confirmed process termination, not an unimplemented guest ACPI
  promise. The ignored historical boolean is removed from the current contract.
- `image.Transfer` owns transfer, resume validation and decompression. Its
  concrete implementation is private; the factory accepts network/context and
  progress dependencies. Archives never extract arbitrary members into the
  existing image directory. Multipart assembly retires each consumed chunk.
  Download reservations exclude concurrent writers to the same partial file;
  catalog checksums are verified before publication of the final artifact.
- `lifecycle.Updater` owns verified release installation and bundled registry
  synchronization. A single metadata response selects the release identity and
  assets. Its scratch stays on the installation filesystem and is removed when
  the operation returns, including errors. Existing rollback binaries are not
  overwritten: mapped executables may still serve live sessions.

Data-storage adapters (`config`, `image`, `lifecycle`) own portable filesystem
persistence; native device paths and native process APIs stay below the above
boundaries. The CLI bootstrap composes native implementations. Validators are
qualification harnesses, not application consumers or alternative runtime owners.

`internal/architecture` checks the device owner, concrete-adapter leaks, native
process imports in consumers, runtime OS selection and direct console I/O in
core packages. These checks are part of `go test ./...` on all supported hosts.

## Confirmed audit findings and changes

| Finding | Consequence before correction | Current behavior |
| --- | --- | --- |
| Missing IOMMU group counted as isolated; boot display allowed by headless heuristic | Unsafe device could be selected automatically | Missing or unreadable isolation/display identity fails closed; primary display remains attached |
| PCI inventory and binding had different owners; unsupported stubs succeeded | False physical capability and untestable host coupling | One injected HAL; explicit unsupported errors and private filesystem fixtures |
| Driver record errors, restore failures and remove/rescan recovery were ignored | Lost recovery information or unintended physical device removal | Save before unbind; confirm driver changes; retain failed leases; report errors |
| PCI restoration record had no VM owner or exclusive reservation | A second VM could interfere with another VM's binding | One versioned, exclusive per-device lease, with VM ownership checked before restoration |
| Installer and VM startup independently guessed acceleration from OS/device existence | Permission failures and false HVF/WHPX claims | Both consume the same effective capability; Linux queries the accessible KVM API and native backends query support |
| Concrete QEMU/downloader types and native process APIs leaked into consumers | Backend replacement required consumer changes; SSH string splitting lost arguments | VM/transfer/updater contracts, PAL process API and structured SSH argv |
| Stop accepted an ignored graceful flag and help claimed ACPI delivery | Contract and backend behavior disagreed | Remove the unused internal flag; describe actual process termination without changing existing stop behavior |
| Metadata updates truncated the authoritative file before a successful write | Storage exhaustion could corrupt VM/config state | Same-filesystem staging and atomic replacement preserve previous bytes and permissions on error |
| Reused seed paths were deleted and temporary output was predictable | Concurrent builds or pre-existing work could be destroyed | Unique owned workspace and staging; no-replace publication; child reaped before cleanup |
| Partial files could alias existing disks; HTTP 416 recursed; resume ranges were not verified; multipart staging doubled the full artifact | Unbounded retry, corrupt resume or unnecessary SSD peak | Refuse symlink/hardlink aliases; bounded rejection preserving partial data; validate ranges; append and retire chunks sequentially |
| Tar extraction wrote into the image directory | Unrelated archive members could replace cached images | Extract only the requested image to stdout, stage privately and publish without replacement |
| CLI update exited through deferred cleanup, skipped absent checksums and staged on another filesystem | Residues, unverified installation or failed cutover | Updater returns errors, requires integrity metadata and stages beside the actual executable |
| ISO conversion ran on every build; theme/message compatibility exports remained | Permanent historical path and a cache request that missed the application router | Current cache naming only, obsolete exports removed, one application cache message |

Multiple current backends are intentional: built-in/system ISO writers, current
terminal palettes and explicit software emulation are not historical schemas.
Useful caches, VM disks, backups and pending recovery records are data, not legacy
code to delete by filename or age.

## Qualification and cutover limits

Run `go test ./...` and `go vet ./...`, then the mandatory cross-platform CI.
`tests/catalog_surfaces.py` verifies CLI, MCP tools and resources against the same
catalog and a private read-only sysfs fixture. `tests/cli_mcp_safety.py` exercises
private VM fixtures with the real user home hidden. Put build/test caches and
`NIDO_TEST_STORAGE` on the designated scratch filesystem.

PCI fixtures prove the ownership, rollback and error contracts. They do not
qualify physical GPU detachment or restoration. A dedicated device qualification
is required before distributing that backend change.

The current PCI lease schema is a JSON record with `version`, `owner` and `driver`.
Old plain-driver records are preserved and explicitly rejected, never silently
converted by normal runtime operations. Before installing this change into an
existing host, reconcile its driver records and VM ownership in a single offline
conversion with old writers drained. Preserve the original record and verify the
current owner before cutover. The conversion is a maintenance operation, never an automatic startup path.

### Opt-in native PCI qualification

`internal/hardware/pci_physical_linux_test.go` provides the physical backend
qualification. Its default CI result is an explicit skip, not hardware proof.
It accepts only an explicitly selected, isolated USB controller with no attached
peripherals and the expected native `xhci_hcd` binding. It uses the public VM
provider with a private 1 MiB disk, a paused QEMU instance and 128 MiB of RAM.
The fixture checks real VFIO attachment, the PCI identity exposed through QMP,
refusal of a foreign lease owner, and restoration of the original host driver.
It does not detach a primary display or qualify GPU-specific guest functions.

Build the test binary with scratch/cache paths on the designated filesystem,
then authenticate locally to execute it:

```sh
go test -c -o "$scratch/pci-qualification.test" ./internal/hardware
sudo env NIDO_PCI_TEST_DEVICE="$dedicated_controller" \
  NIDO_PCI_TEST_STORAGE="$scratch" TMPDIR="$scratch" \
  "$scratch/pci-qualification.test" \
  -test.run '^TestPhysicalPCIRoundTrip$' -test.count=1 -test.v
```

The fixture deletes only its own VM and workspace after confirming restoration.
If restoration fails, it keeps the recovery lease and reports its path. Do not
remove that workspace or treat a failed/skipped test as qualification.

An old journal whose original driver is already restored and which has no VM
owner is not converted into an invented active lease. During an offline cutover,
verify the current binding and empty override, drain old writers, preserve the
original record and its metadata outside the runtime, verify the copy and retire
the stale runtime record. The resulting current state has no active lease.
Unknown ownership, an active binding or changed input requires reconciliation;
normal startup must not infer an owner or replay this conversion.

The 2026-10-21 native qualification passed on an isolated Intel `8086:9a13`
USB controller, including real QEMU/VFIO attachment, guest PCI identity and host
`xhci_hcd` restoration. An initial fixture acceleration conflict also exercised
real preparation rollback successfully; the corrected fixture uses the HAL's
effective accelerator. The historical `i915` record was verified as already
restored and unclaimed, preserved outside the runtime, and retired with old
writers drained. Existing VM metadata remained unchanged. This proves the
shared PCI lifecycle on that device, not GPU-specific guest functionality.

## Shared event boundary

`internal/events` owns the event vocabulary, resource scopes and bounded local
broker/client protocol. `sysutil` owns private socket paths, OS-released election
locks, filesystem notifications and native process-exit waits. The composition
root injects a publisher into domain owners and an event source into TUI/MCP.
The elected session alone owns independent read-only provider/QMP observers;
UI configuration snapshots are never shared mutable state with those workers.

TUI batches invalidations and preserves background refresh while modals/routes
are active. MCP serializes responses and opt-in resource notifications on stdout,
with session-local subscriptions and mute/filter state. Slow consumers reconnect
through a resync barrier; VM state files remain authoritative. No permanent
service, per-consumer fleet polling or durable event log is installed. See
[events](events.md) for the catalog, safety semantics and qualification scope.

## Guest readiness ownership

`provider.VMProvider.WaitReady` owns the staged readiness observation: process
liveness, then SSH authentication through the provider-owned SSH arguments, then
cloud-init when the image provides it. The latest observation is persisted in the
existing VM metadata, with a process identity so a stale observation from a
previous boot is hidden. CLI `nido wait`, MCP `nido_vm action=wait`, `info`,
`ls --json` and the TUI compose that contract; they do not implement their own
retry loops. Readiness is advisory observed state, not a runtime event family,
and its diagnostics are bounded without raw guest console output.

## Guest shutdown, disk snapshot and reclaim ownership

`provider.VMProvider.Shutdown` owns the guest-requested poweroff path: it builds
the provider-owned SSH arguments, requests a guest OS shutdown, waits for the
owned process to exit, and returns a classified `guest` or `already_stopped`
outcome. When SSH cannot deliver the request, Unix backends may send an ACPI
`system_powerdown` command over the provider-owned QMP control socket; the result
records `method=ssh|acpi`. Windows backends do not expose a controllable QMP
endpoint, so guest shutdown there remains SSH-only; this is a documented
qualification limit, not a hidden force path. It has no implicit force fallback;
`Stop` remains the explicit host-process termination contract. Shutdown reuses
the existing
`vm.stop` operation event because it produces the same state transition.

The forced-stop contract stays deliberately narrower: `Stop` terminates only the
verified owned process and reconciles PID/readiness/state. It provides no guest
filesystem flush barrier and no confirmed-guest-shutdown result, including when
the CLI is interrupted by SIGINT mid-operation. Documentation and validator
assertions therefore distinguish `stop` from `shutdown`; an uncertain stop is
reconciled by inspecting `info` before retrying, never by claiming durability.
The real `shutdown-timeout` validator scenario proves the timeout branch: an
x86 guest with ACPI disabled and SSH stopped returns `ERR_SHUTDOWN_FAILED`, stays
running, and only the explicit forced `stop` terminates it.

`provider.VMProvider.SnapshotCreate`, `SnapshotList`, `SnapshotRestore` and
`SnapshotDelete` own the offline QCOW2 disk-snapshot contract. They require a
stopped VM, invoke `qemu-img snapshot`, parse its bounded output, and never
modify a running image. Snapshot tags are scoped to one VM disk; snapshot state
lives in the disk image, not in VM metadata, so no second state model or schema
migration is introduced. Tags may contain spaces (including tags created by an
external `qemu-img`), while leading/trailing whitespace, path separators,
control characters and tags over 128 bytes are rejected. Per-VM provider leases
and the underlying QEMU image lock make concurrent Nido snapshot commands fail
busy instead of racing the image. Guest RAM, runtime state and templates remain
outside this contract.

`provider.VMProvider.Reclaim` owns the offline per-VM space-reclaim contract. It
requires a stopped VM, validates the QCOW2 layout before mutating (refusing
non-QCOW2, encrypted, internal snapshot or bitmap, external data-file, symbolic
link and broken or unknown backing layouts), probes `qemu-img info` and `map`
plus the host allocation to report an eligible bound and the required scratch,
and rewrites only through `qemu-img convert`. The original image is replaced
only after the candidate passes `qemu-img check` and `qemu-img compare` and is
fsynced; with scratch on another filesystem the image is staged and re-verified
on the VM volume before the single atomic rename. The shared per-VM image lease
and the QEMU image lock make reclaim race-free with snapshot commands. PAL
`sysutil.AvailableBytes` and `AllocatedBytes` own platform space observations;
the provider never infers allocated space from file size. Data that is still
allocated and non-zero is outside the offline contract: guest discard or
`fstrim` must make deleted blocks read back as zeros first.

## Guest architecture ownership

`internal/machine` owns the supported ISA vocabulary and QEMU board/CPU/console
profiles. PAL `sysutil` discovers host ISA, state root, emulator and firmware;
HAL evaluates acceleration for the requested guest. The provider persists VM
identity and rejects architecture changes. Catalog entries, artifacts and build
recipes declare ISA; all three user surfaces consume those contracts. See the
[guest architecture guide](architectures.md) for behavior and upgrade procedure.
