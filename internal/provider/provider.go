package provider

import (
	"context"
	"fmt"
	"github.com/Josepavese/nido/v4/internal/events"
	"strconv"
	"strings"
	"time"

	"github.com/Josepavese/nido/v4/internal/config"
	"github.com/Josepavese/nido/v4/internal/hardware"
)

// ParseInt is a helper to parse integers from strings, trimming whitespace.
func ParseInt(val string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(val))
}

func validatePort(port int, allowZero bool, label string) error {
	if allowZero && port == 0 {
		return nil
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("%s must be between 1 and 65535", label)
	}
	return nil
}

func ValidatePortForward(pf PortForward) error {
	if err := validatePort(pf.GuestPort, false, "guest port"); err != nil {
		return err
	}
	if err := validatePort(pf.HostPort, true, "host port"); err != nil {
		return err
	}
	proto := strings.ToLower(strings.TrimSpace(pf.Protocol))
	if proto == "" {
		return nil
	}
	if proto != "tcp" && proto != "udp" {
		return fmt.Errorf("protocol must be tcp or udp")
	}
	return nil
}

// VMStatus represents basic information about a VM.
type VMStatus struct {
	Arch       string `json:"arch"`
	Name       string
	State      string
	PID        int
	SSHPort    int
	VNCPort    int
	SSHUser    string
	Cmdline    string
	Forwarding []PortForward
	// Readiness is the last observed guest readiness, or nil when unknown or stale.
	Readiness *GuestReadiness `json:"readiness,omitempty"`
}

// PortForward represents a specific Guest to Host port mapping.
// Implements Section 5.4.A of advanced-port-forwarding.md.
type PortForward struct {
	Label     string `json:"label"`
	GuestPort int    `json:"guest_port"`
	HostPort  int    `json:"host_port"` // 0 = Auto-assign
	Protocol  string `json:"protocol"`  // "tcp" or "udp"
}

// NetworkConfig aggregates all networking internal to the VM's neural links.
type NetworkConfig struct {
	SSHPort    int           `json:"ssh_port"`
	VNCPort    int           `json:"vnc_port"`
	Forwarding []PortForward `json:"forwarding"`
}

// VMOptions defines parameters for creating/starting a VM.
type VMOptions struct {
	Arch         string
	MemoryMB     int
	VCPUs        int
	DiskPath     string
	UserDataPath string
	Gui          bool
	SSHUser      string
	SSHPassword  string
	// SeedFiles are additional files to place at the root of the generated seed ISO.
	SeedFiles map[string]string
	// Forwarding requested by the user during spawn/start
	Forwarding []PortForward
	Cmdline    string
	// RawQemuArgs allows passing arbitrary arguments to the QEMU process.
	// This is an advanced feature for hardware passthrough and tuning.
	RawQemuArgs []string
	// Accelerators defines the PCI devices (e.g., "0000:01:00.0") to auto-bind and pass through.
	Accelerators []string
}

// VMDetail contains comprehensive data about a VM.
type VMDetail struct {
	Arch                     string                  `json:"arch"`
	VirtualizationCapability hardware.Virtualization `json:"virtualization_capability"`
	Name                     string
	State                    string
	PID                      int
	IP                       string
	SSHUser                  string
	SSHPort                  int
	VNCPort                  int
	MemoryMB                 int    `json:"memory_mb,omitempty"`
	VCPUs                    int    `json:"vcpus,omitempty"`
	Gui                      bool   `json:"gui,omitempty"`
	Cmdline                  string `json:"cmdline,omitempty"`
	// Active port forwardings
	Forwarding []PortForward
	// Saved raw arguments, used on the next start (not necessarily active yet).
	RawQemuArgs []string `json:"raw_qemu_args,omitempty"`
	// Accelerators active
	Accelerators []string `json:"accelerators,omitempty"`
	// Readiness is the last observed guest readiness, or nil when unknown or stale.
	Readiness *GuestReadiness `json:"readiness,omitempty"`
	// StateMissing reports an existing disk without persistent runtime state.
	StateMissing bool `json:"state_missing,omitempty"`
	// DiskPath is the absolute path to the VM disk image.
	DiskPath string
	// DiskMissing indicates the disk file is missing on disk.
	DiskMissing bool
	// BackingPath is the backing file path if the disk uses one.
	BackingPath string
	// BackingMissing indicates the backing file is missing on disk.
	BackingMissing bool
}

// CachedImage represents a cached cloud image.
type CachedImage struct {
	Arch     string
	FileName string
	Name     string
	Version  string
	Size     string
}

// CacheInfoResult contains cache statistics.
type CacheInfoResult struct {
	Count     int
	TotalSize string
}

// VMProvider defines the contract for OS-specific hypervisor management.
// Implementations handle VM lifecycle, storage, and connectivity operations.
type VMProvider interface {
	PrepareState(context.Context) error
	MigrateArchitecture() (int, error)
	EventPublisher() events.Publisher
	Virtualization(guest string) hardware.Virtualization

	// Lifecycle operations

	// Spawn creates a new VM from a template and starts it.
	// If opts.DiskPath is empty, uses the default template from config.
	Spawn(name string, opts VMOptions) error

	// Start boots up a stopped VM. Returns nil if already running.
	// If gui is true, enables the graphical interface.
	Start(name string, opts VMOptions) error

	// Stop terminates the owned VM process and waits for exit before cleanup.
	// It does not claim guest ACPI shutdown; an already stopped VM is a no-op.
	Stop(name string) error

	// Resume resumes paused vCPUs on the owned QEMU process.
	Resume(ctx context.Context, name string) error

	// Shutdown asks the running guest OS to power off, waits for the owned
	// process to exit, and never force-terminates it. Use Stop for forced
	// termination or when the guest cannot complete a shutdown.
	Shutdown(ctx context.Context, name string, timeout time.Duration) (ShutdownResult, error)

	// Snapshot operations manage disk-only internal qcow2 snapshots. They
	// require a stopped VM and never capture guest memory.
	SnapshotCreate(ctx context.Context, name, snapshot string) (DiskSnapshot, error)
	SnapshotList(ctx context.Context, name string) ([]DiskSnapshot, error)
	SnapshotRestore(ctx context.Context, name, snapshot string) error
	SnapshotDelete(ctx context.Context, name, snapshot string) error

	// Reclaim rewrites one stopped VM's qcow2 disk to release host blocks that
	// do not hold live data. It reports eligible space and required scratch
	// before rewriting, refuses unsupported backing or snapshot layouts, and
	// replaces the image atomically only after verifying identical content.
	Reclaim(ctx context.Context, name string, opts ReclaimOptions) (ReclaimResult, error)

	// Delete permanently removes a VM and its disk image.
	Delete(name string) error

	// Information queries

	// List returns status of all VMs, including paused guests with a live process.
	List() ([]VMStatus, error)

	// Info retrieves detailed information about a specific VM.
	Info(name string) (VMDetail, error)

	// GetConfig returns the current provider configuration.
	GetConfig() config.Config

	// ReloadConfig refreshes the provider from the canonical config file. Calls are owner-thread confined.
	ReloadConfig(path string) error

	// Storage operations

	// CreateDisk creates a new qcow2 disk image, optionally from a template.
	CreateDisk(name string, size string, templatePath string) error

	// CreateTemplate archives a VM into a compressed template for reuse.
	// Returns the path to the created template file.
	CreateTemplate(vmName string, templateName string) (string, error)

	// ListTemplates returns names of all available templates in cold storage.
	ListTemplates() ([]string, error)

	// ListImages returns names/tags of all available cloud images in cache.
	ListImages() ([]string, error)

	// ListAccelerators scans the host PCI bus for potential accelerators.
	ListAccelerators() ([]hardware.Accelerator, error)

	// GetUsedBackingFiles identifies all backing files currently in use by VMs.
	GetUsedBackingFiles() ([]string, error)

	// DeleteTemplate removes a template from cold storage.
	// If force is false, it should check if the template is in use.
	DeleteTemplate(name string, force bool) error

	// Prune removes all stopped VMs from the system.
	// Returns the count of VMs deleted.
	Prune() (int, error)

	// Cache operations

	// ListCachedImages returns all cached cloud images.
	ListCachedImages() ([]CachedImage, error)

	// CacheInfo returns statistics about the image cache.
	CacheInfo() (CacheInfoResult, error)

	// CachePrune removes cached images. If unusedOnly is true, only removes
	// images not used by any VM. Returns count of removed files and total bytes reclaimed.
	CachePrune(unusedOnly bool) (int, int64, error)

	// CacheRemove removes a specific cached image by name and version.
	CacheRemove(name, version, arch string) error

	// Connectivity

	// SSHArgs returns a complete argv, preserving argument boundaries.
	SSHArgs(name string) ([]string, error)

	// WaitReady observes guest readiness until ready, timeout, or context
	// cancellation. A terminal observation that is not ready is returned in
	// GuestReadiness, while invalid input or unreadable state is an error.
	WaitReady(ctx context.Context, name string, timeout time.Duration) (GuestReadiness, error)

	// Health checks

	// Doctor runs system diagnostics and returns a report of checks performed.
	// Each string in the result contains a check name, status, and details.
	// Port management

	// PortForward adds a new port mapping to the VM.
	// If hostPort is 0, one is automatically assigned.
	PortForward(name string, pf PortForward) (PortForward, error)

	// PortUnforward removes an existing port mapping.
	PortUnforward(name string, guestPort int, protocol string) error

	// PortList returns all active port mappings for the VM.
	PortList(name string) ([]PortForward, error)

	// Config operations

	// UpdateConfig modifies the persistent configuration of a VM.
	// Updates are applied to the SSOT (VMState JSON) and take effect on next boot.
	UpdateConfig(name string, updates VMConfigUpdates) error

	Doctor() []string
}

// VMConfigUpdates holds pointer fields for partial updates to VM configuration.
// A nil pointer means "do not update".
// RawQemuArgs replaces the saved list; a pointer to an empty list clears it.
type VMConfigUpdates struct {
	MemoryMB     *int
	VCPUs        *int
	Gui          *bool
	Cmdline      *string
	SSHPort      *int
	VNCPort      *int
	SSHUser      *string
	Forwarding   *[]PortForward
	RawQemuArgs  *[]string
	Accelerators *[]string
}

// ParsePortForward parses strings like "web:80:32080/tcp" or "80".
// Implements Section 5.1 of advanced-port-forwarding.md.
func ParsePortForward(val string) (PortForward, error) {
	pf := PortForward{Protocol: "tcp"}

	// Split label if present
	if strings.Contains(val, ":") {
		parts := strings.SplitN(val, ":", 2)
		// Check if first part is a number (GuestPort) or a Label
		if _, err := ParseInt(parts[0]); err != nil {
			pf.Label = parts[0]
			val = parts[1]
		}
	}

	// Handle protocol
	if strings.Contains(val, "/") {
		parts := strings.SplitN(val, "/", 2)
		pf.Protocol = strings.ToLower(parts[1])
		val = parts[0]
	}

	// Handle Guest:Host
	if strings.Contains(val, ":") {
		parts := strings.SplitN(val, ":", 2)
		gp, err := ParseInt(parts[0])
		if err != nil {
			return pf, fmt.Errorf("invalid guest port: %v", err)
		}
		hp, err := ParseInt(parts[1])
		if err != nil {
			return pf, fmt.Errorf("invalid host port: %v", err)
		}
		pf.GuestPort = gp
		pf.HostPort = hp
	} else {
		gp, err := ParseInt(val)
		if err != nil {
			return pf, fmt.Errorf("invalid port: %v", err)
		}
		pf.GuestPort = gp
	}

	if err := ValidatePortForward(pf); err != nil {
		return pf, err
	}
	return pf, nil
}
