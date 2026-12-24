# Changelog

All notable changes to Nido will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Publish the product [privacy policy](docs/PRIVACY.md): what Nido stores
  locally, which network requests it makes and to whom, how SSH keys and guest
  credentials are handled, retention/deletion, the absence of telemetry, and
  third-party providers. Linked from the README and documentation index.

### Changed

- Document `Josepavese.Nido` as live on WinGet with install and upgrade
  commands (initial 4.9.0 manifest accepted on 2026-12-14), the declared
  `SoftwareFreedomConservancy.QEMU` dependency, and automated release updates.

### Fixed

- Run the required macOS CI check on `macos-15-intel` instead of the
  capacity-constrained `macos-latest` arm64 pool, and retry hosted jobs that
  GitHub cancels before assigning a runner instead of leaving required checks,
  PRs and registry auto-merge blocked. Real failures, timeouts, superseded
  commits and manual cancellations are never retried.

## [4.12.0] - 2026-12-08 "Spacious Nest"

### Added

- Add per-VM offline disk reclaim: `nido reclaim <name>` and MCP
  `nido_vm action=reclaim` rewrite one stopped QCOW2 guest disk to release host
  blocks that do not hold live data. The provider reports eligible space and
  required scratch before rewriting (optional `--scratch DIR` on another
  volume), refuses running VMs and unsupported backing or snapshot layouts,
  keeps the original image until `qemu-img check` and `qemu-img compare`
  verify the candidate, then replaces it with one atomic rename and reports the
  host bytes actually released. The `vm.reclaim` operation action reuses the
  existing Fleet/named-VM invalidation; no new event kind or schema is added.
  Data deleted by a guest is reclaimed only when it reads back as zeros; Nido's
  virtio disks do not advertise discard, so non-zero deleted data remains
  allocated and the limitation is documented.

### Changed

- Keep the downloadable image catalog to current release lines through the
  `max_versions` policy in `registry/sources.yaml`: the newest three Ubuntu
  releases (26.10, 26.04 LTS, 24.04 LTS), Debian stable and oldstable (13, 12)
  and the newest two Alpine branches (3.25, 3.24). Older entries (Ubuntu 22.04,
  Alpine 3.23/3.22) are retired from discovery. Cached images, VM disks and
  guest data are untouched.

### Fixed

- Track Alpine's limine-built cloud-init image naming
  (`alpine-3.25.0-x86_64-cloudinit-r0.qcow2`) together with the legacy
  `nocloud_`/`generic_` BIOS names, so the scheduled registry update can
  publish Alpine 3.25 instead of failing every daily run.

## [4.11.2] - 2026-11-27

### Fixed

- Report a guest paused after a disk I/O error as `io-error` in CLI, MCP and
  Fleet on Linux and macOS. Late event subscribers can identify the I/O pause.
- Resume the same QEMU process after fixing host storage with `nido resume`,
  MCP `action=resume` or the Fleet resume shortcut.

## [4.11.1] - 2026-11-23

### Fixed

- Remove the VM disk's architecture metadata when deleting a VM. Backing images
  and their metadata are preserved.

## [4.11.0] - 2026-11-13 "Durable Wings"

### Added

- Add an authoritative guest-readiness handshake: the provider exposes a staged
  SSH/cloud-init observation, `nido wait` reports it in text or JSON, the MCP
  `nido_vm` tool gains `action=wait`, and `info`, `ls --json` and the TUI expose
  the last observation. The state is written to existing VM metadata, so
  existing resource invalidation and MCP subscriptions stay authoritative; no
  new event kind, service or schema migration is introduced.
- Add validator coverage for a ready guest and for a stopped-VM wait failure.
- Add explicit guest shutdown: `nido shutdown` and MCP `nido_vm action=shutdown`
  request guest OS poweroff over SSH, wait for the owned process to exit, and
  never force-terminate. The operation exposes `guest` versus `already_stopped`
  outcomes, leaves the VM running on timeout, and keeps forced `stop` distinct.
- Add an ACPI/QMP fallback to guest shutdown on Unix hosts: when SSH cannot
  deliver the request, the provider sends `system_powerdown` over its QEMU
  control socket and reports `method=acpi`; a delivered request that times out
  is never retried. Windows remains SSH-only by documented limitation. POSIX
  guests without a `shutdown` utility use their `poweroff` command instead, so
  minimal images remain usable.
- Add disk-only snapshots for stopped VMs: `nido snapshot create|list|restore|delete`
  and matching `nido_vm` MCP actions. Snapshot operations reject running VMs,
  restore clears stale readiness, and the MCP/CLI JSON contracts include
  `ERR_SNAPSHOT_FAILED`. No new event kind, daemon, schema version or migration
  is introduced; shutdown reuses the existing `vm.stop` operation event.
- Accept space-containing snapshot tags, including external `qemu-img` tags,
  while rejecting path-like, control-character and oversized names. Serialize
  Nido snapshot commands per VM and map image-lock/space failures to clear
  errors.
- Add shutdown and snapshot parity to the TUI Fleet: `h` requests guest shutdown
  and `n` opens a stopped-VM snapshot manager with create, restore and delete.
- Add validator coverage for guest shutdown, ACPI fallback, snapshot lifecycle,
  space-containing tags, running-VM snapshot rejection and stopped-VM boundary
  behavior. Add a real `shutdown-timeout` scenario (ACPI disabled, SSH stopped)
  that proves timeout returns `ERR_SHUTDOWN_FAILED`, leaves the VM running and
  never force-terminates, plus an MCP durable-session scenario that exercises
  create, wait, snapshot, restore, restart and delete over real stdio.

## [4.10.5] - 2026-10-28 "Steady Flock"

### Fixed

- Keep Hatchery navigation on the highlighted source during background refreshes.
  Restore selection by stable identity in the shared TUI kit, including Fleet,
  Registry, System and refreshed list dialogs.
- Reject obsolete and foreign-list selection notifications before they can
  restore old details or switch System pages backwards.
- Publish accelerator list results back to the UI loop and keep late Fleet
  responses from retargeting a newer dialog request.

## [4.10.4] - 2026-10-27 "Steady Perch"

### Fixed

- Keep the Registry selection on the highlighted image during background
  catalog/cache refreshes, including distinct architecture and provider variants.
- Snapshot sidebar selection notifications in the shared TUI kit and keep late
  notifications from restoring older Registry details during rapid navigation.

## [4.10.3] - 2026-10-26 "Seamless Wings"

### Fixed

- Prepare existing state automatically before self-update or binary installer
  replacement. Older updaters and package managers finalize the same one-time
  conversion at the first invocation of the new binary, without `nido migrate`.
- Serialize concurrent first starts, preserve original metadata and recover
  interrupted conversions before publishing the current schema marker. Refuse
  unknown schemas and active legacy VMs without replacing the installed binary
  in the new updater. Disk payloads, paths and backing chains are preserved.

- Preserve AMD64 RPM packages alongside ARM64 when retaining repository
  versions. Repair the signed 4.10.2 package repository without changing
  released executable assets.

## [4.10.2] - 2026-10-25 "Steady Wings"

### Fixed

- Let self-update stream release archives for up to 15 minutes instead of
  aborting healthy downloads after 30 seconds. Keep metadata and response
  headers bounded, honor cancellation and resume prematurely disconnected
  bodies up to three attempts through the shared transfer adapter.
- Preserve the installed executable and VM data on failed, cancelled or corrupt
  downloads; verify archive size and SHA256 before atomic replacement.

## [4.10.1] - 2026-10-25 "Private Wings"

### Fixed

- Give ARM UEFI variable copies owner-write permission even when firmware or
  template seeds are read-only. Preserve shared seeds and existing private
  variable contents, and repair private copies made by 4.10.0 on restart.

## [4.10.0] - 2026-10-25 "Native Wings"

### Added

- Support native AMD64/ARM64 guest selection and explicit CLI, MCP and TUI
  architecture choices, ISA-qualified cloud-image caches and portable QEMU
  profiles with per-VM ARM UEFI state. Ubuntu and Debian offer both ISAs.
- Build Windows ARM64 release archives and multi-platform Linux container
  images; choose native installers and report architecture-specific dependencies.
- Add an explicit, resumable `nido migrate` conversion for the previous AMD64-only
  state. Original metadata, disks and backing paths are preserved. Run migration
  before reopening existing VM inventories with the new binary.


## [4.9.0] - 2026-10-25 "Room to Roost"

### Added

- Make the reusable TUI kit adapt from wide dashboards to compact lists and
  dialogs, with a resting view below the usable terminal size and draft recovery
  when the terminal grows again.
- Add shared empty states, content-sized dialog frames, numeric pagination,
  overlay shortcuts and consistent focus handling across all TUI screens.
- Publish signed APT and DNF repositories for amd64 and arm64 from the same
  GitHub release binaries; retain Homebrew, Scoop, npm, MCP Registry and GHCR.
- Add a source-based Nix flake with QEMU on PATH and CI qualification tied to
  the canonical changelog version.

### Fixed

- Keep dialog confirmation and cancellation reachable at 40x10, including
  template names, port forwarding, theme selection and system forms.
- Preserve text editing, mouse targets, selected images and modal identity
  across resize and background updates; prevent hidden controls from acting.
- Roll back theme previews on cancel, keep Unicode titles within card bounds,
  and skip informational sections during keyboard navigation.
- Honor Ctrl+C and Ctrl+Q immediately after Escape, and remove duplicate or
  blocked route shortcuts from modal footers.
- Preserve terminal background colors in visual exports; qualify shared kit
  states at four sizes and exercise the actual binary through a native PTY.

### Changed

- Keep Glama as a directory for local MCP setup, with hosted auto-release off.
  Withdrawal of the previously hosted Glama version remains an external task.
- Add real terminal captures to the README and share their canonical assets
  with the wiki. No CLI/MCP contract or VM data migration is required.

## [4.8.7] - 2026-10-24 "Live Nest"

### Added

- Add a shared local core event stream with portable broker election, native
  filesystem/process observers, isolated QMP monitoring and `nido events`.
- Keep multiple TUI sessions synchronized, including hidden pages and modals.
- Add opt-in MCP resource subscriptions and session filters/mute controls;
  coalesce URI-only notifications and expose bounded event health/history.
- Preserve the prior catalog on explicit refresh failure and publish correlated
  core operation outcomes without arguments, logs or credentials.

## [4.8.6] - 2026-10-24 "Shared Nest"

### Fixed

- `nido spawn` no longer deletes an existing cached image (or a user-provided disk path) when linked clones are disabled: only an image downloaded for that same spawn is removed as temporary cache, so VMs that reference a cached image as their backing file keep working.

## [4.8.5] - 2026-10-24 "Clear Signal"

### Fixed

- Keep the MCP Registry description within its 100-character limit. Validate source metadata before release builds and the generated manifest before upload, so rejected metadata cannot reach publication.

## [4.8.4] - 2026-10-24 "Field Guide"

### Changed

- Refresh the README, documentation, wiki navigation and visual identity with the current CLI/MCP behavior, a new cover and workflow infographic, and smaller image assets.
- Rewrite the npm package description and README around MCP setup, first-use downloads, host requirements and current operational guides.
- Align GitHub About, search topics, MCP Registry and distribution descriptions around Nido as a local VM manager for AI agents.
- Retire superseded marketing images, orphan screenshots and duplicate operational documentation. Preserve installer and registry icon paths.

## [4.8.3] - 2026-10-24 "Nest Repair"

### Fixed

- The npm package declares `mcpName: io.github.Josepavese/nido`: the MCP Registry requires it before it will register a server whose `server.json` advertises an npm package. v4.8.2 could not be registered because npm versions are immutable.
- MCP Registry publication waits (bounded, 15 minutes) for the npm version to appear before registering it, because npm now processes new releases asynchronously with publish-time scanning; the publish call also retries a few times. This removes the "version was not found (status: 404)" race seen on v4.8.2.

## [4.8.2] - 2026-10-24 "Wide Nest"

### Added

- npm distribution channel: `nido-mcp` is live on npm and publishes automatically from the release workflow through OIDC trusted publishing, with no stored token.
- MCP Registry metadata now advertises the npm package next to the MCPB bundle, with title, website, repository, icon and an MCP-native VM manager description.
- Repository, Homebrew, Scoop and WinGet metadata now describe Nido as an MCP-native VM manager for AI agents.

### Fixed

- Ubuntu Cloud Images discovery falls back to the release codename directory when the numeric directory is denied, so the scheduled registry refresh succeeds again for `26.10` instead of failing the whole catalog update.
- MCP Registry publication now runs after the npm publish job: the registry validates that the advertised npm version exists, so releases no longer fail while the version is still in flight. When npm publishing is disabled, the manifest is published without the npm package entry.

## [4.8.1] - 2026-10-23 "Steady Nest"

### Fixed

- Report the version embedded by the Go toolchain when built with `go install github.com/Josepavese/nido/v4/cmd/nido@vX.Y.Z`, instead of a stale compile-time constant; release builds still stamp the tag with `-ldflags`.
- Move the scheduled-automation verification out of the release job and make it non-blocking, so a transient upstream image-catalog failure cannot skip the distribution channels at release time.

## [4.8.0] - 2026-10-23 "Wider Nest"

### Added

- Publish every release to external channels from the release workflow: npm (`nido-mcp` launcher with trusted publishing), WinGet, Scoop bucket, AUR (`nido-bin`) and Smithery, each gated on its repository secret and skipped when unconfigured.
- Ship the `nido-mcp` npm launcher: zero-dependency Node wrapper that downloads the matching release asset, verifies it against `SHA256SUMS` and executes it (works with `--ignore-scripts` and pnpm build policies).
- Add distribution templates (`distribution/`) for the Homebrew tap, Scoop bucket, AUR PKGBUILD and WinGet manifests, plus `glama.json`, `.mcp.json` and `docs/DISTRIBUTION.md` with the verified channel matrix and account/secret checklist.
- Add the `Josepavese/homebrew-nido` tap and the `Josepavese/scoop-nido` bucket, both refreshed automatically from GitHub Releases.

### Changed

- Rename the Go module to `github.com/Josepavese/nido/v4` so `go install github.com/Josepavese/nido/v4/cmd/nido@latest` and pkg.go.dev resolve the v4 releases; internal import paths updated.
- Replace the retired Go Report Card badge with pkg.go.dev and MCP Registry badges.

### Upgrade notes

- Go importers of the old module path must switch to `github.com/Josepavese/nido/v4` (the CLI and released binaries are unaffected).
- Release channels that need credentials stay disabled until their repository secret exists; see `docs/DISTRIBUTION.md`.

## [4.7.0] - 2026-10-21 "Owned Feathers"

### Fixed

- Isolate PCI and virtualization capabilities behind an injectable HAL, with exclusive per-VM leases and recoverable driver changes.
- Keep process execution, atomic no-replace publication and SSH argument boundaries behind portable contracts.
- Preserve existing build workspaces, images and partial downloads; bound resume failures and retire multipart scratch incrementally.
- Centralize verified release installation and registry synchronization, with cleanup on errors and staging on the installation filesystem.
- Remove implicit historical ISO cache conversion and obsolete theme/cache-message paths.

### Upgrade notes

- PCI recovery journals now use a versioned, VM-owned lease. Plain-driver journals are rejected by normal runtime operations. Drain old writers and reconcile device ownership before one offline conversion; preserve useful recovery data. A journal for an already restored, unclaimed device is preserved outside the runtime and retired without inventing an active lease.
- The internal VM provider now exposes structured SSH arguments and a single actual stop behavior; consumers use the current HAL/PAL contracts.

### Qualification

- Native Linux qualification used an isolated, empty USB PCI controller: real VFIO attachment through the VM provider, QMP PCI identity, rejection of a foreign owner and confirmed restoration to the original driver. The primary GPU remained attached and existing VM metadata was unchanged. GPU-specific guest functionality is outside this qualification.

## [4.6.0] - 2026-10-19 "Fresh Feathers"

### Added
- Discover supported Ubuntu cloud releases, Debian stable/oldstable, supported Alpine branches, and the latest stable Kali/CirrOS images automatically from upstream metadata.
- Isolated CLI and MCP tool/resource tests verify every catalog version, alias, default and integrity field without network or existing VM access.

### Fixed
- Publish current Ubuntu 26.04 LTS, Debian 13, Alpine 3.22/3.23/3.24 and Kali 2026.2 cloud images.
- Stop catalog publication on required upstream failures or invalid integrity metadata; retain the existing catalog unchanged.
- Derive unique latest/LTS aliases, compare numeric image revisions correctly, and pin Ubuntu/Debian checksums to the immutable image build.
- Revalidate changed image bytes under an existing OS version and keep catalog timestamps stable on a no-op sync.

## [4.5.29] - 2026-10-19 "The Shielded Nest"

### Fixed

- Reject path components in VM, template and image identifiers before filesystem or lifecycle effects.
- Verify VM process identity before reporting running or stopping it. Linux pidfds and Windows process handles prevent PID reuse from redirecting termination; other Unix hosts stop the verified instance through QMP.
- Apply the provider's backing-file protection to both MCP image-removal actions. Inspect full backing chains, including relative paths and template dependencies; refuse cleanup when inspection fails.
- Allocate and persist automatic forwarding ports before restart through the same resolver used by spawn and port updates.
- Report absent VMs and corrupt runtime state as errors. Expose disk/backing health and disk-only recovery status in CLI JSON.
- Reload the active MCP provider configuration after config_set, including subsequent storage operations in the same session.

### Tested

- Go suite, vet, staticcheck and govulncheck; Linux, Windows and macOS build coverage.
- Isolated CLI/MCP regression scenarios using private PID/network namespaces and synthetic state; native QEMU argument and stop checks. The audited v4.5.28 fails the eight original defect scenarios; the repaired binary passes them and preservation/error controls.
- Full local validator: 48 PASS, 0 FAIL, 3 expected SKIP; disposable CirrOS/KVM workflows, empty VM/template inventory after cleanup. Existing VM files remain outside the test namespaces.

## [4.5.28] - 2026-10-19 "The Persistent QEMU Cartridge"

### Fixed

- VM configuration now persists explicitly supplied raw QEMU arguments, preserving order and argument boundaries. Omitting the field retains the saved list; an explicit empty list clears it.
- MCP rejects `raw_qemu_args: null` instead of treating it as a clear request. Configuration remains effective on the next start, including updates made while stopped.

### Added

- `nido config <vm> --clear-qemu-args` explicitly removes saved raw arguments. Mutual exclusion with `--qemu-arg`, help, and completion come from the CLI manifest.

### Tested

- Provider, CLI, and MCP regression tests cover persistence, omission, clearing, invalid requests, and preservation of unrelated state. The tests fail against the original provider behavior.
- Full Go test suite and release lint (vet, staticcheck, govulncheck).
- Full local blackbox validation: 48 PASS, 0 FAIL, 3 expected SKIP; no residual VMs or templates.
- Linux/QEMU/KVM with Ubuntu 24.04.5: a disposable VM on Data verified 9p host/guest file exchange, CLI/MCP updates, omission, explicit clearing, and tag absence after restart. Existing VM disk metadata and state were unchanged.

## [4.5.27] - 2026-07-06 "The Offline Catalog Gate"

### Fixed

- `images pull` and `images info` now resolve local registry fixtures from the app working directory instead of the process working directory.
- The image JSON cleanup test no longer depends on the GitHub-hosted catalog or transient network/cache state.

### Tested

- `go test -v -count=10 ./cmd/nido -run TestImageInfoAndRemoveJSONStayClean`.
- `go test -count=1 ./cmd/nido`.
- `go test -count=1 ./...`.
- Cross-Platform CI PR run `28790984204`.

## [4.5.26] - 2026-06-04 "The Scheduled Gate"

### Fixed

- CI now uses Go `1.26.4`, resolving the `govulncheck` failures caused by standard-library vulnerabilities in Go `1.26.3`.
- Registry update PR checks are no longer blocked by the stale Go toolchain used after `v4.5.25`.

### Changed

- The release workflow now dispatches every scheduled workflow after publication and waits for the workflow result.
- When a scheduled workflow manages a bot PR, the release workflow also waits for that PR's status checks so downstream automation failures are visible during release validation.
- Scheduled workflows are required to expose `workflow_dispatch`, making them manually and release-verifiable.

### Tested

- `GOTOOLCHAIN=go1.26.4 go test ./...`.
- `GOTOOLCHAIN=go1.26.4 make lint`.
- `GOTOOLCHAIN=go1.26.4 make build`.
- `bash -n bin/verify-scheduled-workflows.sh`.

## [4.5.25] - 2026-06-02 "The MCP Parity Release"

### Added

- MCP system coverage now includes version, update checks, update, global config set, accelerator list, MCP registration, shell completion generation, image build aliasing, and guarded uninstall.
- MCP resources now expose system version, accelerator discovery, and MCP registration data for read-only agent inspection.

### Fixed

- MCP VM creation now matches the CLI spawn path for `web`/`ftp` defaults and local images produced by blueprints, including Windows blueprint SSH metadata and seed files.
- Global config key validation is shared between CLI and MCP to avoid drift.

### Tested

- Linux test suite: `go test ./...`.
- Release lint/build checks: `make lint`, `make build`.
- MCP smoke tests against both `./bin/nido mcp` and `/home/jose/.nido/bin/nido mcp` confirmed 11 system actions.
- Local install doctor passed 9/9 checks.

## [4.5.24] - 2026-06-02 "The Self-Syncing Registry"

### Fixed

- `nido update` now syncs bundled registry assets from the release archive into the PAL home, keeping installed blueprints aligned with the updated binary.
- Blueprint commands now auto-sync the bundled registry embedded in the binary before resolving blueprints, repairing PAL homes updated by older updater versions.
- Registry sync creates a backup before overwriting bundled files and skips repeated backups when the installed registry is already current.

### Tested

- Linux test suite: `go test ./...`.
- Release lint/build checks: `make lint`, `make build`.
- Isolated PAL-home smoke confirmed `nido blueprint info windows-11-iot-ltsc-eval --json` repairs stale Windows blueprint assets and `nido build windows-11-iot-ltsc-eval --json` resolves the fixed blueprint.

## [4.5.22] - 2026-05-14 "The Safer Windows Blueprint"

### Fixed

- Windows blueprints now install and enable OpenSSH Server during the elevated `specialize` phase instead of relying on first-login user commands.
- `nido-validator` now uses direct SSH readiness checks, safer Windows subprocess timeout handling, and strict validator-owned resource names before cleanup.
- Validator cleanup and prune no longer target user VMs such as `nido-win-pal` or legacy non-validator names.

### Tested

- Linux test suite: `go test ./...`.
- Validator safety smoke with `nido-win-pal` present confirmed prune is skipped instead of deleting non-validator VMs.

## [4.5.21] - 2026-05-13 "The Windows Blueprint" 🪟🧬

### Added

- Windows image blueprints for Windows 11 Enterprise Evaluation, Windows 11 IoT Enterprise LTSC 2024 Evaluation, and Windows Server 2022 Evaluation (Server Core).
- CLI, TUI, MCP, JSON output, and cache integration for buildable blueprints.
- Built-in Go seed ISO writer, removing the runtime dependency on mkisofs/genisoimage/xorriso for cloud-init and blueprint automation.

### Improved

- Windows host PAL support for QEMU lifecycle management, including detached process launch, stop/delete handling, SSH command mode, and WHPX-to-TCG fallback.
- Windows installer dependency flow: winget registration/install, QEMU install via winget, and optional Windows Hypervisor Platform enablement.
- Registry ordering now shows Nido flavours first, blueprints second, and official cloud images last.

### Tested

- Windows host smoke test on a real Windows VM: installer script parsing, `nido doctor`, catalog/blueprint listing, and basic spawn/SSH/stop/delete lifecycle.
- Linux test suite: `go test ./...`.

## [4.5.2] - 2026-01-20 "The Clean Break" 🧼📺✨

### Fixed 🐛

- **Hatchery TUI**: Resolved focus synchronization issue where list selection didn't update after pulling a new image.
- **Registry & Catalog**: Fixed duplicate image entries caused by dirty local caches; implemented auto-deduplication.
- **Port Allocation**: Fixed collision issue where stopped VMs' reserved ports were ignored during new spawns.
- **Validator**: Corrected `default` workflow to stop assuming a default template exists (bootstraps from base image now).

### Changed 🔧

- **Legacy Cleanup**: Vaporized `TemplateDefault`, `TUI.FooterLink`, and `TUI.TabLabels` from the codebase. `nido spawn` now demands explicit intent (image or template) instead of failing on a phantom default.
- **Error Feedback**: Prominent modals for destructive failures (Template/Image deletion) are now standard.

## [4.5.1] - 2026-01-19 "The Resilient Nest" 🛡️🩹🐣

### 🚀 Improved

- **Interactive Installers**: Fixed a critical bug where interactive prompts (like the KVM permission fix) failed when the installer was piped (e.g., `curl | bash`). Redirection to `/dev/tty` now ensures 100% human-interactive success.
- **Enhanced OOM Diagnostics**: The GUI now detects memory exhaustion errors (`Cannot allocate memory`) and provides a dedicated diagnostic modal (ERR_MEM 🧠) with hardware optimization advice.
- **Vocal KVM Checks**: Both the installer and `nido doctor` are now more verbose and explicit about the mandatory session restart (or `newgrp` usage) required after applying virtualization permissions.

## [4.5.0] - 2026-01-19 "The Nested Nest" 🪆🪺🧪

### 🚀 Improved

- **Nested Virtualization Hardening**: The installers and `nido doctor` now detect "Permission denied" errors on `/dev/kvm`. They proactively offer to add your user to the `kvm` group, resolving the most common blocker for nested VM environments. Zero friction, total power. ⚡🛡️
- **Smarter Diagnostics**: `nido doctor` now checks specifically for read/write access to hypervisor modules, not just their existence.

## [4.4.9] - 2026-01-19 "The Universal Nest" 🐣🌏🔋

### 🚀 Improved

- **Universal Proactive Install**: Windows users now get the same proactive treatment as Linux/Mac. `quick-install.ps1` now detects missing QEMU and offers to install it via `winget`. Onboarding is now truly zero-friction across all dimensions of the multiverse. 🌌

## [4.4.8] - 2026-01-19 "The Proactive Nest" 🐣🔋

### 🚀 Improved

- **Interactive Proactive Install**: The installers (`quick-install.sh` and `install-from-source.sh`) now detect missing QEMU dependencies and offer an "Easy Mode" to automatically install them for you. Onboarding is now zero-friction. ⚡

## [4.4.7] - 2026-01-19 "The Actionable Nest" 🛠️🪺

### 🚀 Improved

- **Robust Quick-Install**: The installer is now architecture-aware, recommending `qemu-system-arm` on ARM64 and automatically including `sudo apt update` to prevent repository sync failures.
- **Actionable Doctor**: `nido doctor` now provides direct, copy-pasteable installation commands when QEMU or KVM are missing.

## [4.4.6] - 2026-01-19 "The Final Descent" 💀🪺

### 🔧 Fixes & Polish

- **Absolute Self-Destruct:** Fixed a critical message-type mismatch where the `tea.Quit` signal was being sent as a function reference instead of a realized message. The TUI now terminates with surgical precision after an uninstallation. 🏁
- **Genome Hardening:** Final cleanup of redundant lifecycle interceptors.

## [4.4.5] - 2026-01-19 "The Stoic Nest" 🏺🪺

### 🔧 Fixes & Polish

- **Glitch-Free Navigation:** Fixed an issue where the "Up to Date" modal would erroneously trigger during automatic background checks when navigating to the Evolution page. Modals now only appear during manual, user-initiated scans. 🖱️🚫
- **Quiet Evolution:** Background version checks are now silent unless an actual ascension is required.

## [4.4.4] - 2026-01-19 "The Responsive Nest" 🕹️🪺

### 🔧 Fixes & Polish

- **Sanitized Self-Destruct:** The GUI now correctly terminates after a `self-destruct` operation. The application successfully shuts down once the uninstallation sequence is complete. 🧹
- **Evolutionary Feedback:** Added explicit feedback when checking for updates. If your Nest is already at the latest evolutionary state, a modal now confirms that no further ascension is required. 🧬
- **Life-Cycle Synchronization:** Improved internal message propagation to ensure and state changes are correctly reflected across the TUI.

## [4.4.3] - 2026-01-19 "The Turbo Nest" 🚀🪺

### ✨ New Toys

- **Ultra-Fast Decompression:** Migrated all Nido flavours to Zstandard (Zstd). Your agents can now hatch faster than ever with superior compression ratios. 📼
- **ComfyUI Flavour:** Added the `ubuntu-24.04-comfyui` flavour to the official registry. A heavy-duty stable diffusion environment, pre-optimized and split for smooth delivery. 🎨
- **Enhanced Viewport:** Expanded the arcade viewport dimensions to **84x26**. More columns for your terminal data, more rows for your agent's logs. 📺

### 🔧 Fixes & Polish

- **Genetic Path Expansion:** Repaired a glitch in the matrix where `${HOME}` in `config.env` wasn't being correctly synthesized. Environment variables are now fully expanded in your configuration paths. 🧬
- **Sanitized Cleanup:** The `uninstall` sequence now surgically removes Nido entries from your shell configuration files ($HOME/.bashrc, $HOME/.zshrc), ensuring a clean exit. 🧹
- **Documentation Sync:** Harmonized the README with the modern installer behavior. No more hunting for the non-existent `~/.nido/env` file. 🕹️

## [4.4.2] - 2026-01-18 "The Bulletproof Nest" 🛡️🪺

### ✨ New Toys

- **Nido Validator:** A new CLI tool `nido-validator` for contributors. It puts the nest through a rigorous bootcamp, verifying CLI commands and MCP protocols. Perfect for ensuring your code doesn't break the matrix. 🏋️‍♂️

### 🔧 Fixes & Polish

- **Evolution Protocol Repaired:** The `update` command now correctly identifies empty releases and reports errors with surgical precision ("Binary not found" vs "exit status 1"). 🏥
- **Pipeline Hardening:** Our release droids now refuse to ship empty crates. The CI workflow explicitly verifies asset existence before publishing. 🤖
- **TUI Synchronization:**
  - **ASCII Validation:** Swapped emojis for rock-solid ASCII `[!]` indicators.
  - **Focus Logic:** `Tab` navigation now dives deep into nested rows (like port forwarding controls).
  - **Layout:** Reverted specific config pages to 50/50 splits for visual harmony.

## [4.4.1] - 2026-01-18 "The Polished Nest" 🧼🪺

### 🎉 Major Features

- **Desktop Integration:** Native launcher icons and shortcuts for Linux (with improved ~/.desktop entries), macOS (App Bundles), and Windows (Start Menu). Use `nido` like a real desktop app! 🖥️
- **Uninstall Protocol:** Added `nido uninstall`. A "nuclear option" that cleanly removes the binary, data directory (~/.nido), shell config lines, and all desktop shortcuts. 🧹
- **New Iconography:** Default icon updated to an 80s-themed pixel art CRT nest. Retains the "nerdy" soul of the project. 🕹️

### 🔧 Improvements

- **TUI Synchronization:** Merged experimental TUI features relative to configuration pages and modal styling.
- **Housekeeping:** Removed legacy debug/repro scripts that cluttered the repo.

## [4.4.0] - 2026-01-16 "The Arcade Nest" 🕹️🐦

### 🎉 Major Features

- **80s Arcade TUI:** The "About" page has been completely reimagined as a retro arcade cabinet. Validated with empirical pixel-perfect rendering. Includes a high-score table ("HALL OF FLOCK") and blinking "INSERT COIN" text. Pure nostalgia. 👾
- **Idempotent Navigation:** Fixed a critical issue where the TUI shell could spawn duplicate navigation tabs ("piolotto spam"). The wiring is now rock-solid.
- **TUI Focus Logic:** Global improvements to focus handling, ensuring `Esc` and `q` behave predictably across all modals and views.

### 🔧 Quality of Life

- **ASCII Art Stability:** The Nido logo in the TUI is now geometrically stabilized (25x4 chars) to prevent visual drift on resize.
- **Sidebar Restoration:** Fixed truncation issues in the sidebar to ensure all VM details are visible.
- **Real-time Input Filtering:** Inputs in the TUI now strictly filter invalid characters (like spaces in VM names) in real-time.

## [4.3.4] - 2026-01-08

### ✨ UI & DX Refinements

- **Fleet Speed Hatch:** Added a prominent blue `[⊕] SPEED HATCH` button at the bottom of the Fleet view. This serves as a quick shortcut to the Hatchery, accessible via keyboard (arrow down from list) or mouse. 🛸
- **TUI Focus Logic:** Improved the Fleet view to manage focus between the VM list and action buttons.

## [4.3.3] - 2026-01-08

## [4.3.2] - 2026-01-08

### 🐛 Bug Fixes

- **README:** Deduplicated "Configuration" headers for improved documentation structure and navigation.

## [4.3.1] - 2026-01-08

### 🐛 Bug Fixes

- **README:** Fixed a markdown formatting error in the Usage section that caused subsequent text to be rendered incorrectly.

## [4.3.0] - 2026-01-08 "The Elegant Nest" 🪺✨

### 🎉 Major Features

- **Killer Feature: Linked Clones:** Refactored image caching into a proper "Linked Clones" system. VMs now use QCOW2 backing files for near-instant spawning and massive space savings. 🧬
- **Smart Cache Protection:** Implemented intelligent protection that prevents base images from being deleted if any VM is currently using them as a backing file. 🛡️
- **Zero-Config Source Cycling:** In the TUI Hatchery, users can now cycle through available image/template sources using **Left/Right arrow keys** when the source field is focused. ⌨️
- **Integrated Help System:** Added `nido help` command for high-level guidance directly in the terminal.
- **Structured JSON Output:** Added `--json` support for automation and GUI integrations on core commands (ls, info, spawn, start, stop, delete, prune, template, images, cache, version). 🪺
- **Full JSON Coverage:** Added JSON output for `doctor`, `config`, and `register`.

### 🎨 TUI & UX Refinements

- **Visual Cues:** Destructive actions (Kill, Delete) in the Fleet View are now styled in aggressive red. 🔴
- **State Management:** Fixed selection persistent and detail pane clearing after VM deletion.
- **Hatchery UI Polish:** Removed confusing placeholders and fixed arrow-key conflicts in the spawn form.

### 🔧 CLI & Maintenance

- **Conflicting Flag Consolidation:** Deprecated `CACHE_IMAGES` in favor of `LINKED_CLONES` (with backward compatibility) to resolve download redundancy.
- **Shell Completion v2:** Suggestions are now fully synchronized with the 4.3.0 feature set, including `help` and `LINKED_CLONES` configuration.
- **Codebase Purification:** Decimated legacy binaries, redundant temporary artifacts, and dead code paths. 🧹
- **Narrative Documentation:** Standardized English code comments with a "Senior Engineer" tone, explaining the *why* behind the magic.
- **Improved UX Guidance:** CLI usage and completion now prominently highlight the `--json` option and supported commands.

### 🐛 Bug Fixes

- **QEMU Write‑Lock Fix:** Stop now waits for the real QEMU daemon PID (from the pidfile), preventing stale disk locks on restart. 🛠️
- **Idempotent Cleanup:** Delete, template delete, and cache remove now handle “already gone” cases gracefully (including JSON mode). 🧹

## [4.1.2] - 2026-01-07 "Genetic Pruning" 🧬✂️

### 🎉 Major Features

- **Extinction Protocol:** Added `nido template delete` and `vm_template_delete`. You can now remove templates from the graveyard. Use responsibly. 🦖

## [4.1.1] - 2026-01-07 "The Self-Ascending Nest" 🕊️✨

### 🎉 Major Features

- **Self-Update Protocol:** Introduced `nido update`. The nest can now scan for newer genetic sequences on GitHub and ascend to the latest evolutionary state automatically. 🤖
- **Automated Version Awareness:** `nido version` now performs a non-blocking check for updates and notifies you if a newer version is available.

### 🔧 CLI & UX Refinements

- **Consistent Aliases:** Fixed `nido images ls` (and `nido cache ls`) to align with top-level command patterns. UX friction reduced. 🛸
- **Dynamic Completions:** The `update` process now synchronizes your shell completion scripts automatically, ensuring new commands are always under your fingertips.
- **Better Guidance:** Updated `printUsage` to reflect the new system operations.

### 🐛 Bug Fixes

- **Doc Link Restoration:** Fixed the broken link to the Tone of Voice guidelines in the README.
- **Compiler Discipline:** Refactored completion logic to resolve undefined symbol errors during build.

## [4.1.0] - 2026-01-07 "The Autonomous Nest" 🪺✨

### 🎉 Major Features

- **Zero-Touch Flavour Discovery:** The `registry-builder` now scans GitHub Releases automatically. No more manual JSON edits when publishing new flavours. 🤖
- **Segmented Integrity:** Full support for multi-part downloads with automated `.sha256` verification. 🧩
- **Release-Driven Synchronization:** GitHub Actions now sync the registry in real-time whenever a new flavour is published or an existing one is updated.

### 🎨 UI & UX

- **Branded Provenance:** Nido Flavours are now grouped and highlighted with a bold `[PRECONFIGURED]` badge. Know exactly what's optimized for your agents.
- **Categorized Registry:** Clear separation in `nido image list` between official upstream proxies and Nido's premium environments.

### 🔧 Bug Fixes & Reliability

- **Hardened CirrOS Support:** Resolved fragile `cloud-init` issues by implementing a smart shell-script fallback for minimal metadata collectors.
- **Per-Image SSH Users:** Support for `ssh_user` overrides in the registry (e.g., `cirros` for CirrOS images).
- **Persistent State Management:** QEMU provider now ensures state directories exist before spawning, preventing silent status failures during first-time setup.
- **Better Diagnostics:** Added serial console logging to captured files for easier boot-time debugging.

## [4.0.1] - 2026-01-06 "The Delivery Drone" 🛸

### 🔧 Maintenance & Reliability

- **Release Integrity Safeguards:**
  - New `bin/verify-release.sh` tool to ensure all binaries and assets are correctly published.
  - Hardened CI/CD workflows to prevent "partial" releases during manual interventions.
- **Fixed Installer Detection:** Resolved an issue where the `quick-install.sh` would occasionally see older versions due to release metadata delays.

### ✨ Maintainer Tools

- **Flavour Sync Tool:** Added `bin/upload-flavours.sh`, a professional, idempotent utility for maintainers to sync local image segments with GitHub Releases. It includes a real-time progress bar to watch those 1GB chunks fly. 🚀

## [4.0.0] - 2026-01-06 "Sentient Nest" 🤖

### 🎉 Major Features

- **AI-Ready Flavours:** Pre-configured VM environments with everything AI agents need
  - `lubuntu-24.04-minimal`: Lightweight desktop environment (1.2GB)
  - `lubuntu-24.04-xfce`: Full development environment with XFCE (1.8GB)
  - Both include: Python 3, Node.js, Git, Docker, development tools
  - Optimized with BleachBit and zero-fill for minimal size
  - Multi-part downloads (1GB chunks) for reliability

- **Cache Management System:** Full transparency and control over downloaded images
  - `nido cache ls` - List all cached images with sizes
  - `nido cache info` - Show cache statistics
  - `nido cache rm <image:version>` - Remove specific images
  - `nido cache prune [--unused]` - Clean up cache
  - New MCP tools: `vm_cache_list`, `vm_cache_info`, `vm_cache_remove`, `vm_cache_prune`

- **MCP Standardization (Breaking Change):** All MCP tools now use `vm_` prefix
  - Ensures consistency and discoverability for AI agents
  - 19 total tools, all properly namespaced
  - See "Breaking Changes" section below for migration guide

### Added

- **Lightweight Installation Options:**
  - `installers/quick-install.sh` - Download pre-compiled binary (~4MB)
  - `installers/quick-install.ps1` - Windows PowerShell installer
  - `installers/build-from-source.sh` - Minimal source download + build
  - One-liner installation: `curl | bash` or `irm | iex`

- **GUI Support (VNC):**
  - `--gui` flag for `spawn` and `start` commands
  - Automatic VNC port allocation and management
  - Display VNC endpoint in `nido info`
  - Full autocomplete support (Bash & Zsh)
  - MCP integration with `gui` parameter

- **Enhanced Autocomplete:**
  - Cache command completion (Bash & Zsh)
  - GUI flag completion
  - Improved subcommand suggestions

- **Developer Tools:**
  - `bin/publish-flavour.sh` - Automated flavour packaging and upload
  - `docs/MAINTAINERS.md` - Comprehensive maintainer guide
  - Multi-part download support in `downloader.go`

### Changed

- **Repository Structure:**
  - Moved installers to dedicated `installers/` directory
  - Renamed `bin/install.sh` to `bin/install-from-source.sh`
  - Organized flavour build scripts in `flavours/` directory

- **Naming Conventions:**
  - Flavours: `{OS}-{VERSION}-{FLAVOUR}` format
  - MCP tools: All prefixed with `vm_`

- **Installation Experience:**
  - Ultra-fast binary-only installation (no Git required)
  - Clear separation between end-user and developer workflows

### Fixed

- VNC test compilation errors in `qemu_test.go`
- Invalid schema validation test in `catalog_test.go`
- Autocomplete edge cases for cache subcommands

### Breaking Changes

> [!WARNING]
> **MCP Tool Renaming**: All MCP tools have been renamed with the `vm_` prefix. AI agents must update their tool calls.

**Migration Guide:**

| Old Name | New Name |
|----------|----------|
| `template_list` | `vm_template_list` |
| `template_create` | `vm_template_create` |
| `doctor` | `vm_doctor` |
| `config_get` | `vm_config_get` |
| `images_list` | `vm_images_list` |
| `images_pull` | `vm_images_pull` |
| `images_update` | `vm_images_update` |

**Why this change?**

- Consistent naming across all 19 MCP tools
- Better discoverability for AI agents
- Clear namespace separation

## [3.2.0] - 2026-01-06

### Added

- **Lightning-Fast Installation:** New `installers/` directory with `quick-install.sh` and `quick-install.ps1` that download only the pre-compiled binary (~4MB) instead of cloning the entire repository
- **Lightweight Source Build:** New `installers/build-from-source.sh` for tinkerers who want bleeding-edge features without cloning the full repository (downloads only essential source files)
- **Organized Structure:** Separated end-user installers (`installers/`) from developer tools (`bin/install-from-source.sh`)
- **GUI Support (VNC):** Added `--gui` flag to `spawn` and `start` commands for graphical desktop environments
- **VNC Port Management:** Automatic VNC port allocation and display in `nido info`
- **Nido Flavours:** Pre-built, optimized VM environments (Lubuntu Minimal, XFCE Development)
- **Multi-part Distribution:** Automatic handling of large image downloads split into 1GB chunks
- **Maintainer Documentation:** New `docs/MAINTAINERS.md` guide for repository management
- **Flavour Publishing Tool:** `bin/publish-flavour.sh` for automated flavour packaging
- **Comprehensive Test Coverage:** Added VNC-specific tests to `qemu_test.go`
- **Shell Autocomplete for GUI:** Added `--gui` flag completion for `spawn` and `start` commands in both Bash and Zsh
- **MCP GUI Support:** Exposed `gui` parameter in `vm_create` and `vm_start` MCP tools for AI agent integration

### Changed

- **Installation Method:** Users can now install with a single command (`curl | bash`) without Git
- **Repository Structure:** Moved flavour build scripts to dedicated `flavours/` directory
- **Naming Convention:** Standardized flavour names to `{OS}-{VERSION}-{FLAVOUR}` format
- **Binary Size:** Optimized to ~4.2MB for ultra-fast downloads

### Fixed

- Test compilation errors in `internal/provider/qemu_test.go` related to VNC port arguments

## [3.1.0] - 2026-01-05

### Added

- **Image Registry:** Built-in catalog of cloud images (Ubuntu, Debian, Alpine)
- `nido image list/pull` commands
- `nido spawn --image <name>` support
- `internal/image` package with downloader and verifier

## [3.0.0] - 2026-01-05

### Added

- Cross-platform QEMU support (Linux KVM, macOS HVF, Windows WHPX)
- MCP server with 12 tools for AI agent integration
- GitHub Actions CI/CD for automated testing
- Beta testing guide for macOS and Windows
- `nido start` command to revive stopped VMs
- `nido prune` command to remove all stopped VMs
- `config_get` MCP tool
- `vm_prune` MCP tool

### Changed

- **Rewrite:** Complete migration from Bash to Go
- Direct QEMU integration (no libvirt dependency)
- Port-based SSH forwarding instead of bridge networking
- Updated README with cross-platform installation instructions

### Removed

- Legacy Bash implementation (lib/*.sh)
- libvirt dependency
- Shell-based MCP server

## [2.0.0] - 2025-01-04

### Added

- Template compression system (.compact.qcow2)
- MCP server (stdio transport)
- Configuration management via config.env
- VM lifecycle commands (spawn, start, stop, delete)

### Changed

- Normalized command names (spawn/create/ls/delete/template)

## [1.0.0] - 2025-01-03

### Added

- Initial release
- Basic VM management with libvirt
- Template system
- SSH integration

---

[4.12.0]: https://github.com/Josepavese/nido/compare/v4.11.2...v4.12.0
[4.11.2]: https://github.com/Josepavese/nido/compare/v4.11.1...v4.11.2
[4.11.1]: https://github.com/Josepavese/nido/compare/v4.11.0...v4.11.1
[4.11.0]: https://github.com/Josepavese/nido/compare/v4.10.5...v4.11.0
[4.3.0]: https://github.com/Josepavese/nido/compare/v4.2.0...v4.3.0
[2.0.0]: https://github.com/Josepavese/nido/compare/v1.0.0...v2.0.0
[1.0.0]: https://github.com/Josepavese/nido/releases/tag/v1.0.0
