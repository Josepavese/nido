package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Josepavese/nido/v4/internal/events"
	"github.com/Josepavese/nido/v4/internal/pkg/sysutil"
)

// Reclaim rewrites one stopped QCOW2 guest disk so host blocks that do not
// hold live data are released. It is an offline operation: it never stops,
// starts or otherwise touches a running VM. The original image stays in place
// until the rewritten candidate has been checked, compared byte-for-byte with
// the original content and fsynced; replacement is a single atomic rename.
//
// The rewrite is a plain qemu-img convert, so it drops unallocated clusters
// and zero clusters (including guest data written as zeros). Data that is still
// allocated and non-zero is retained: reclaiming files the guest deleted
// without issuing TRIM requires guest-side discard or fstrim, which this offline
// operation cannot perform.
const (
	reclaimCommandTimeout = 30 * time.Minute
	reclaimSafetyMargin   = int64(64 << 20)
	reclaimMinimumGain    = int64(1 << 20)
	reclaimBandOverhead   = int64(128 << 10)
)

var (
	// ErrReclaimUnsupported reports a disk layout that cannot be rewritten
	// without losing metadata that Nido does not manage.
	ErrReclaimUnsupported = errors.New("virtual disk layout cannot be reclaimed offline")
	// ErrReclaimNoSpace reports an insufficient preflight space estimate. The
	// original disk is untouched and the error carries the measured values.
	ErrReclaimNoSpace = errors.New("not enough host space to rewrite the virtual disk")
	// ErrReclaimBusy reports a concurrent Nido disk operation on the same VM.
	ErrReclaimBusy = errors.New("another disk operation is using this VM")
)

// ReclaimOptions controls one offline rewrite. ScratchDir places the
// intermediate image; empty uses the VM disk directory. OnPlan, when set, is
// invoked once with the validated plan before any rewrite starts, so a caller
// can report eligible space and required scratch before mutation.
type ReclaimOptions struct {
	ScratchDir string
	OnPlan     func(ReclaimPlan)
}

// ReclaimPlan is the preflight observation for one stopped VM disk. Byte
// values are host filesystem allocation, not guest logical usage. These are
// estimates measured before the rewrite: EligibleBytes is what the rewrite is
// expected to release, while ReclaimResult.ReclaimedBytes is authoritative.
type ReclaimPlan struct {
	VM                   string `json:"vm"`
	DiskPath             string `json:"disk_path"`
	Format               string `json:"format"`
	BackingPath          string `json:"backing_path,omitempty"`
	VirtualSizeBytes     int64  `json:"virtual_size_bytes"`
	AllocatedBytes       int64  `json:"allocated_bytes"`
	PayloadBytes         int64  `json:"payload_bytes"`
	EstimatedAfterBytes  int64  `json:"estimated_after_bytes"`
	EligibleBytes        int64  `json:"eligible_bytes"`
	ScratchDir           string `json:"scratch_dir"`
	ScratchRequiredBytes int64  `json:"scratch_required_bytes"`
	ScratchFreeBytes     int64  `json:"scratch_free_bytes"`
	DiskFreeBytes        int64  `json:"disk_free_bytes"`

	// rewriteUpperBytes bounds the rewritten image's host allocation and is
	// used for space checks. It is not serialized because it is an internal
	// worst case, not a user-facing estimate.
	rewriteUpperBytes int64
}

// ReclaimResult is the plan plus the measured outcome. ReclaimedBytes is the
// host allocation actually released, measured after verification.
type ReclaimResult struct {
	ReclaimPlan
	AfterBytes     int64 `json:"after_bytes"`
	ReclaimedBytes int64 `json:"reclaimed_bytes"`
	Rewritten      bool  `json:"rewritten"`
	Verified       bool  `json:"verified"`
	ScratchUsed    bool  `json:"scratch_used"`
}

// reclaimLayout carries the provider-owned facts needed to rewrite one disk.
type reclaimLayout struct {
	plan          ReclaimPlan
	backingArg    string
	backingFormat string
	backingStored string
}

type qemuImgInfo struct {
	Format              string            `json:"format"`
	VirtualSize         int64             `json:"virtual-size"`
	BackingFilename     string            `json:"backing-filename"`
	FullBackingFilename string            `json:"full-backing-filename"`
	BackingFilenameFmt  string            `json:"backing-filename-format"`
	Encrypted           *bool             `json:"encrypted"`
	Snapshots           []json.RawMessage `json:"snapshots"`
	Bitmaps             []json.RawMessage `json:"bitmaps"`
	FormatSpecific      qemuImgSpecific   `json:"format-specific"`
}

type qemuImgSpecific struct {
	Type string `json:"type"`
	Data struct {
		DataFile    string `json:"data-file"`
		DataFileRaw bool   `json:"data-file-raw"`
	} `json:"data"`
}

type qemuImgMapEntry struct {
	Start      int64 `json:"start"`
	Length     int64 `json:"length"`
	Depth      int   `json:"depth"`
	Present    bool  `json:"present"`
	Zero       bool  `json:"zero"`
	Data       bool  `json:"data"`
	Compressed bool  `json:"compressed"`
}

// Reclaim implements the offline space-reclaim contract for one stopped VM.
func (p *QemuProvider) Reclaim(ctx context.Context, name string, opts ReclaimOptions) (result ReclaimResult, resultErr error) {
	finish := p.operation(events.VMReclaim, name)
	defer func() { finish(resultErr) }()
	if ctx == nil {
		ctx = context.Background()
	}

	layout, err := p.reclaimPlan(ctx, name, opts)
	result.ReclaimPlan = layout.plan
	if err != nil {
		return result, err
	}
	plan := layout.plan
	if opts.OnPlan != nil {
		opts.OnPlan(plan)
	}
	if plan.EligibleBytes < reclaimMinimumGain {
		result.AfterBytes = plan.AllocatedBytes
		return result, nil
	}
	if err := checkReclaimSpace(plan); err != nil {
		return result, err
	}

	unlock, err := p.lockImageOperation(name)
	if err != nil {
		return result, err
	}
	defer unlock()

	diskDir := filepath.Dir(plan.DiskPath)
	tempPath := filepath.Join(plan.ScratchDir, name+".reclaim.qcow2")
	incomingPath := filepath.Join(diskDir, name+".reclaim-incoming.qcow2")
	_ = safeRemove(tempPath)
	_ = safeRemove(incomingPath)
	defer func() {
		_ = safeRemove(tempPath)
		_ = safeRemove(incomingPath)
	}()

	original, err := os.Stat(plan.DiskPath)
	if err != nil {
		return result, fmt.Errorf("VM %q disk: %w", name, err)
	}
	mode := original.Mode().Perm()

	backingArg := layout.backingArg
	if plan.ScratchDir == diskDir {
		backingArg = layout.backingStored
	}
	convertPrefix := reclaimConvertArgs(backingArg, layout.backingFormat)
	if _, err := p.runReclaimQemuImg(ctx, append(convertPrefix, plan.DiskPath, tempPath)...); err != nil {
		return result, err
	}
	// Measure before verifying: a candidate that is not meaningfully smaller is
	// discarded here, so a no-op reclaim pays for the convert scan but not for
	// check/compare over the whole virtual disk.
	tempBytes, err := sysutil.AllocatedBytes(tempPath)
	if err != nil {
		return result, err
	}
	if tempBytes+reclaimMinimumGain > plan.AllocatedBytes {
		result.ScratchUsed = plan.ScratchDir != diskDir
		result.AfterBytes = plan.AllocatedBytes
		return result, nil
	}
	if err := finalizeReclaimFile(tempPath, mode); err != nil {
		return result, err
	}
	if _, err := p.runReclaimQemuImg(ctx, "check", "-U", tempPath); err != nil {
		return result, fmt.Errorf("rewritten disk failed qemu-img check; original kept: %w", err)
	}
	if _, err := p.runReclaimQemuImg(ctx, "compare", "-U", plan.DiskPath, tempPath); err != nil {
		return result, fmt.Errorf("rewritten disk does not match the original content; original kept: %w", err)
	}

	candidate := tempPath
	scratchUsed := plan.ScratchDir != diskDir
	if scratchUsed {
		if err := os.Rename(tempPath, incomingPath); err != nil {
			// Different filesystem: stage the verified image once on the VM
			// volume, then verify the staged bytes again before replacement.
			if _, convErr := p.runReclaimQemuImg(ctx, append(convertPrefix, tempPath, incomingPath)...); convErr != nil {
				return result, convErr
			}
			if err := finalizeReclaimFile(incomingPath, mode); err != nil {
				return result, err
			}
			if _, err := p.runReclaimQemuImg(ctx, "check", "-U", incomingPath); err != nil {
				return result, fmt.Errorf("staged disk failed qemu-img check; original kept: %w", err)
			}
			if _, err := p.runReclaimQemuImg(ctx, "compare", "-U", plan.DiskPath, incomingPath); err != nil {
				return result, fmt.Errorf("staged disk does not match the original content; original kept: %w", err)
			}
			_ = os.Remove(tempPath)
		}
		candidate = incomingPath
	}

	afterBytes, err := sysutil.AllocatedBytes(candidate)
	if err != nil {
		return result, err
	}
	if afterBytes+reclaimMinimumGain > plan.AllocatedBytes {
		result.ScratchUsed = plan.ScratchDir != diskDir
		result.AfterBytes = plan.AllocatedBytes
		return result, nil
	}
	result.ScratchUsed = scratchUsed
	if err := os.Rename(candidate, plan.DiskPath); err != nil {
		return result, fmt.Errorf("replace VM %q disk: %w", name, err)
	}
	result.Rewritten = true
	result.Verified = true
	result.AfterBytes = afterBytes
	result.ReclaimedBytes = plan.AllocatedBytes - afterBytes
	return result, nil
}

// reclaimPlan validates one stopped VM disk and estimates the rewrite cost.
// Every refusal happens here, before the caller is allowed to mutate anything.
func (p *QemuProvider) reclaimPlan(ctx context.Context, name string, opts ReclaimOptions) (reclaimLayout, error) {
	var layout reclaimLayout
	disk, err := p.stoppedVMDisk(name, "reclaim")
	if err != nil {
		return layout, err
	}
	layout.plan.VM = name
	layout.plan.DiskPath = disk

	info, err := os.Lstat(disk)
	if err != nil {
		return layout, fmt.Errorf("VM %q disk: %w", name, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return layout, fmt.Errorf("%w: VM %q disk is a symbolic link", ErrReclaimUnsupported, name)
	}
	if !info.Mode().IsRegular() {
		return layout, fmt.Errorf("%w: VM %q disk is not a regular file", ErrReclaimUnsupported, name)
	}

	raw, err := p.runReclaimQemuImg(ctx, "info", "-U", "--output=json", disk)
	if err != nil {
		return layout, reclaimInfoError(name, err)
	}
	var image qemuImgInfo
	if err := json.Unmarshal(raw, &image); err != nil {
		return layout, fmt.Errorf("parse qemu-img info for VM %q: %w", name, err)
	}
	layout.plan.Format = image.Format
	layout.plan.VirtualSizeBytes = image.VirtualSize
	if err := validateReclaimImage(name, image, &layout); err != nil {
		return layout, err
	}

	rawMap, err := p.runReclaimQemuImg(ctx, "map", "-U", "--output=json", disk)
	if err != nil {
		return layout, err
	}
	entries, err := parseQemuImgMap(rawMap)
	if err != nil {
		return layout, fmt.Errorf("parse qemu-img map for VM %q: %w", name, err)
	}
	allocated, err := sysutil.AllocatedBytes(disk)
	if err != nil {
		return layout, err
	}
	payload := reclaimPayloadBytes(entries)
	overhead := reclaimOverhead(payload)
	layout.plan.AllocatedBytes = allocated
	layout.plan.PayloadBytes = payload
	layout.plan.rewriteUpperBytes = payload + overhead
	// The estimate ignores zero detection: clusters that already read as zeros
	// are dropped by the rewrite, so the measured release can be larger.
	layout.plan.EstimatedAfterBytes = minReclaimBytes(allocated, payload+overhead)
	layout.plan.EligibleBytes = clampReclaimBytes(allocated - overhead)
	layout.plan.ScratchRequiredBytes = payload + overhead + reclaimSafetyMargin

	scratchDir := opts.ScratchDir
	if scratchDir == "" {
		scratchDir = filepath.Dir(disk)
	}
	scratchDir, err = filepath.Abs(scratchDir)
	if err != nil {
		return layout, fmt.Errorf("resolve scratch directory: %w", err)
	}
	st, err := os.Stat(scratchDir)
	if err != nil {
		return layout, fmt.Errorf("scratch directory %s: %w", scratchDir, err)
	}
	if !st.IsDir() {
		return layout, fmt.Errorf("scratch path %s is not a directory", scratchDir)
	}
	layout.plan.ScratchDir = scratchDir
	layout.plan.ScratchFreeBytes, err = sysutil.AvailableBytes(scratchDir)
	if err != nil {
		return layout, err
	}
	layout.plan.DiskFreeBytes, err = sysutil.AvailableBytes(filepath.Dir(disk))
	if err != nil {
		return layout, err
	}
	return layout, nil
}

func validateReclaimImage(name string, image qemuImgInfo, layout *reclaimLayout) error {
	if image.Format != "qcow2" {
		return fmt.Errorf("%w: VM %q disk format is %q; only qcow2 disks can be reclaimed",
			ErrReclaimUnsupported, name, image.Format)
	}
	if image.Encrypted != nil && *image.Encrypted {
		return fmt.Errorf("%w: VM %q disk is encrypted", ErrReclaimUnsupported, name)
	}
	if len(image.Snapshots) > 0 {
		return fmt.Errorf("%w: VM %q has %d internal snapshot(s); qemu-img convert cannot preserve them",
			ErrReclaimUnsupported, name, len(image.Snapshots))
	}
	if len(image.Bitmaps) > 0 {
		return fmt.Errorf("%w: VM %q has %d internal bitmap(s); rewrite would drop them",
			ErrReclaimUnsupported, name, len(image.Bitmaps))
	}
	if image.FormatSpecific.Data.DataFile != "" {
		return fmt.Errorf("%w: VM %q uses an external data file", ErrReclaimUnsupported, name)
	}
	if image.BackingFilename == "" {
		return nil
	}
	backing := image.FullBackingFilename
	if backing == "" {
		backing = image.BackingFilename
	}
	if !filepath.IsAbs(backing) {
		backing = filepath.Join(filepath.Dir(layout.plan.DiskPath), backing)
	}
	backing, err := filepath.Abs(backing)
	if err != nil {
		return fmt.Errorf("resolve backing file for VM %q: %w", name, err)
	}
	if _, err := os.Stat(backing); err != nil {
		return fmt.Errorf("%w: VM %q backing file %s is not reachable: %v",
			ErrReclaimUnsupported, name, backing, err)
	}
	if image.BackingFilenameFmt == "" {
		return fmt.Errorf("%w: VM %q backing format is unknown; rewrite cannot preserve the chain",
			ErrReclaimUnsupported, name)
	}
	layout.backingArg = backing
	layout.backingStored = image.BackingFilename
	layout.backingFormat = image.BackingFilenameFmt
	layout.plan.BackingPath = backing
	return nil
}

// checkReclaimSpace compares the estimates with the filesystems that will hold
// the intermediate and final images. It refuses before any rewrite.
func checkReclaimSpace(plan ReclaimPlan) error {
	if plan.ScratchFreeBytes < plan.ScratchRequiredBytes {
		return fmt.Errorf("%w: %s has %s free but %s is required for the intermediate image",
			ErrReclaimNoSpace, plan.ScratchDir, formatBytes(plan.ScratchFreeBytes), formatBytes(plan.ScratchRequiredBytes))
	}
	if plan.DiskFreeBytes < plan.rewriteUpperBytes {
		return fmt.Errorf("%w: the VM volume has %s free but %s is required for the replacement image",
			ErrReclaimNoSpace, formatBytes(plan.DiskFreeBytes), formatBytes(plan.rewriteUpperBytes))
	}
	return nil
}

func reclaimInfoError(name string, err error) error {
	detail := strings.ToLower(err.Error())
	if strings.Contains(detail, "could not open backing file") || strings.Contains(detail, "backing file") || strings.Contains(detail, "encrypted") {
		return fmt.Errorf("%w: VM %q disk cannot be read as a complete chain: %v", ErrReclaimUnsupported, name, err)
	}
	return err
}

func reclaimConvertArgs(backingArg, backingFormat string) []string {
	args := []string{"convert", "-U", "-O", "qcow2"}
	if backingArg != "" {
		args = append(args, "-B", backingArg, "-F", backingFormat)
	}
	return args
}

func (p *QemuProvider) runReclaimQemuImg(ctx context.Context, args ...string) ([]byte, error) {
	qemuImg, err := sysutil.QemuImgBinary()
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, reclaimCommandTimeout)
	defer cancel()
	output, err := sysutil.NewCommandContext(runCtx, qemuImg, args...).CombinedOutput()
	if err != nil {
		detail := boundedCommandDetail(string(output))
		if detail == "" {
			detail = err.Error()
		}
		lower := strings.ToLower(detail)
		switch {
		case errors.Is(runCtx.Err(), context.DeadlineExceeded):
			return output, fmt.Errorf("qemu-img %s timed out", reclaimCommandName(args))
		case strings.Contains(lower, "no space left on device"):
			return output, fmt.Errorf("%w: %s", ErrReclaimNoSpace, detail)
		case strings.Contains(lower, "failed to get") && strings.Contains(lower, "lock"),
			strings.Contains(lower, "is another process using the image"):
			return output, fmt.Errorf("%w: %s", ErrReclaimBusy, detail)
		default:
			return output, fmt.Errorf("qemu-img %s: %s", reclaimCommandName(args), detail)
		}
	}
	return output, nil
}

func reclaimCommandName(args []string) string {
	if len(args) == 0 {
		return "operation"
	}
	return args[0]
}

func finalizeReclaimFile(path string, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open rewritten disk: %w", err)
	}
	syncErr := file.Sync()
	closeErr := file.Close()
	if syncErr != nil {
		return fmt.Errorf("flush rewritten disk: %w", syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close rewritten disk: %w", closeErr)
	}
	if err := os.Chmod(path, mode); err != nil {
		return fmt.Errorf("restore rewritten disk permissions: %w", err)
	}
	return sysutil.FixPermissions(path)
}

func parseQemuImgMap(raw []byte) ([]qemuImgMapEntry, error) {
	var entries []qemuImgMapEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Start < 0 || entry.Length < 0 {
			return nil, fmt.Errorf("negative image map range")
		}
	}
	return entries, nil
}

// reclaimPayloadBytes is the logical size of clusters the image itself holds
// (depth 0), ignoring content inherited from a backing file.
func reclaimPayloadBytes(entries []qemuImgMapEntry) int64 {
	var payload int64
	for _, entry := range entries {
		if entry.Depth != 0 || !entry.Data {
			continue
		}
		if entry.Length > math.MaxInt64-payload {
			return math.MaxInt64
		}
		payload += entry.Length
	}
	return payload
}

// reclaimOverhead bounds the QCOW2 metadata a rewrite adds to the payload:
// one L2 table plus one refcount block per 2 GiB of data, plus headers.
func reclaimOverhead(payload int64) int64 {
	const band = int64(2 << 30)
	overhead := int64(1 << 20)
	if payload <= 0 {
		return overhead
	}
	bands := (payload + band - 1) / band
	return overhead + bands*reclaimBandOverhead
}

func clampReclaimBytes(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func minReclaimBytes(left, right int64) int64 {
	if left < right {
		return left
	}
	return right
}
