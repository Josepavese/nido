# Nido privacy policy

**Effective date:** 2026-12-13

This policy applies to the Nido command-line tool, terminal dashboard and MCP
server, including builds installed from GitHub releases, npm, WinGet, Homebrew,
Scoop, AUR or the APT/DNF repositories.

Nido is a local VM manager. It does not create accounts, does not contain
telemetry or analytics, and does not send usage data, guest data or
configuration to the project or to third parties. All state stays on the
machine where you run Nido.

## Data stored on your machine

Nido keeps its state in the state root: `~/.nido` (`%USERPROFILE%\.nido` on
Windows), overridable with `NIDO_HOME`. `IMAGE_DIR`, `BACKUP_DIR` and the
configuration file can move parts of it. The state root can contain:

- configuration (`config.env`), themes and CLI preferences;
- the image catalog cache and downloaded OS images (`images/`);
- VM disks, linked-clone bases, templates and disk snapshots (`vms/` and the
  configured backup directory), plus their QCOW2 metadata;
- VM runtime metadata: name, process ID, SSH and VNC ports, SSH user, guest
  readiness and port-forwarding rules (`run/`);
- serial console logs (`run/*.serial.log`);
- cloud-init seed data you configure (SSH public key, user, optional password,
  files) that is written into the guest;
- a locally generated SSH key pair (`~/.nido/nido_ed25519`) when no existing
  `~/.ssh` public key is available.

Guest operating systems and the data inside VM disks are created and owned by
you. Nido never uploads VM disks, templates, snapshots, guest files or
configuration.

## Network requests

Nido contacts the network only for catalog, image, blueprint, update and
installation needs:

- **Image catalog:** `raw.githubusercontent.com` fetches the registry catalog
  JSON maintained in the Nido repository.
- **Image downloads:** the upstream URLs listed in the catalog — Canonical
  Ubuntu cloud images, Debian cloud images, Alpine, Kali, openSUSE and CirrOS
  indexes — together with their checksums and sizes.
- **Releases and updates:** `api.github.com` and `github.com` serve release
  metadata, update binaries, flavour assets and blueprint artifacts (for
  example Win32-OpenSSH for Windows guests).
- **Package managers:** the npm launcher downloads the matching GitHub release
  binary; APT/DNF, WinGet, Homebrew, Scoop and AUR clients talk to their own
  package indexes.

These HTTPS requests expose standard request metadata such as your IP address
and user agent to the corresponding provider; their own privacy policies apply.
Nido does not attach VM contents, guest data, configuration, identifiers or
usage statistics, and the project operates no servers that receive your data
beyond its GitHub-hosted endpoints.

Local-only connections: MCP uses stdio, the event stream and TUI use a local
IPC endpoint, and SSH/port forwarding connect to your own guests. Port
forwarding binds to loopback by default.

## Credentials and keys

- Nido reuses your existing `~/.ssh/id_ed25519.pub` or `~/.ssh/id_rsa.pub` when
  present; otherwise it generates `~/.nido/nido_ed25519` with `ssh-keygen`.
  The private key stays on your machine and is only used for local SSH access
  to your guests; only the public key is injected into guests.
- SSH users and any guest passwords you configure are stored in local VM or
  configuration state and are not transmitted to the project.
- Error reports, logs and console output are shared only if you copy them.
  Remove hostnames, paths, keys, passwords and guest data before posting them
  publicly.

## Retention and deletion

Local state persists until you delete it. `nido delete` removes a VM's disk and
runtime state, image removal/pruning deletes cached images, and removing the
state root deletes all Nido-managed state (reused `~/.ssh` keys are your own and
are left untouched). Nido makes no cloud backup and keeps no remote copy of
your VMs or configuration. Templates and blueprints you create are files you
own and delete yourself.

## Telemetry and diagnostics

Nido has no telemetry, analytics, crash reporting or remote diagnostics. `nido
doctor`, `nido version`, `nido events` and log files operate locally. Version
checks triggered by status views or the update operation contact the GitHub
release metadata endpoint described above.

## Third parties

Depending on how you install and use Nido, these providers may be contacted:

- GitHub (catalog, release metadata, update and blueprint assets);
- the OS image providers listed in the catalog;
- your package manager's index and mirror.

They receive only the requests described in this policy and apply their own
terms and privacy policies. Nido does not share data between them.

## Changes and contact

This policy is versioned with the Nido repository. Material changes update this
file and the effective date. Questions or reports about this policy can be
opened at <https://github.com/Josepavese/nido/issues>.
