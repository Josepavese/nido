package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Josepavese/nido/v4/internal/pkg/sysutil"
)

func reclaimTestProvider(t *testing.T) (*QemuProvider, string, string) {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"run", "vms"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	name := "reclaim-fixture"
	state := `{"arch":"amd64","name":"reclaim-fixture","pid":0,"ssh_port":50022}`
	if err := os.WriteFile(filepath.Join(root, "run", name+".json"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	return NewQemuProvider(root, nil, nil), root, name
}

func reclaimTestQemuImg(t *testing.T) string {
	t.Helper()
	qemuImg, err := sysutil.QemuImgBinary()
	if err != nil {
		t.Skip("qemu-img unavailable")
	}
	return qemuImg
}

func reclaimTestQemuIo(t *testing.T) string {
	t.Helper()
	qemuIo, err := sysutil.FindExecutable("qemu-io")
	if err != nil {
		t.Skip("qemu-io unavailable")
	}
	return qemuIo
}

func reclaimTestRun(t *testing.T, binary string, args ...string) string {
	t.Helper()
	output, err := sysutil.NewCommand(binary, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v (%s)", binary, args, err, output)
	}
	return string(output)
}

// reclaimTestOverlay writes an overlay with retained non-zero data and a zero
// allocation that a rewrite can release, mirroring deleted zero-filled files.
func reclaimTestOverlay(t *testing.T, root, name string) string {
	t.Helper()
	qemuImg := reclaimTestQemuImg(t)
	qemuIo := reclaimTestQemuIo(t)
	base := filepath.Join(root, "vms", "base-image.qcow2")
	reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", base, "64M")
	reclaimTestRun(t, qemuIo, "-f", "qcow2", "-c", "write -P 0x11 0 4M", base)

	disk := filepath.Join(root, "vms", name+".qcow2")
	reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", "-b", base, "-F", "qcow2", disk, "64M")
	reclaimTestRun(t, qemuIo, "-f", "qcow2", "-c", "write -P 0x00 16M 8M", disk)
	reclaimTestRun(t, qemuIo, "-f", "qcow2", "-c", "write -P 0x5a 1M 1M", disk)
	if err := os.WriteFile(disk+".nido.json", []byte(`{"schema":1,"arch":"amd64"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return disk
}

func TestReclaimOverlayReleasesZeroBlocks(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	disk := reclaimTestOverlay(t, root, name)
	qemuImg := reclaimTestQemuImg(t)
	before, err := sysutil.AllocatedBytes(disk)
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "original.qcow2")
	if err := sysutil.CopyFile(disk, backup); err != nil {
		t.Fatal(err)
	}
	originalInfo := reclaimTestInfo(t, qemuImg, disk)

	var observed ReclaimPlan
	result, err := provider.Reclaim(context.Background(), name, ReclaimOptions{
		OnPlan: func(plan ReclaimPlan) {
			observed = plan
			if _, statErr := os.Stat(disk); statErr != nil {
				t.Errorf("plan observed after the disk disappeared: %v", statErr)
			}
		},
	})
	if err != nil {
		t.Fatalf("Reclaim: %v", err)
	}
	if observed.VM != name || observed.EligibleBytes <= 0 {
		t.Fatalf("plan = %#v", observed)
	}
	if !result.Rewritten || !result.Verified {
		t.Fatalf("result = %#v", result)
	}
	if result.ReclaimedBytes < 4<<20 {
		t.Fatalf("reclaimed = %d, want at least the 8 MiB zero region (minus 1 MiB minimum gain)", result.ReclaimedBytes)
	}
	after, err := sysutil.AllocatedBytes(disk)
	if err != nil {
		t.Fatal(err)
	}
	if after >= before {
		t.Fatalf("host allocation did not shrink: before=%d after=%d", before, after)
	}
	if result.AfterBytes != after || result.ReclaimedBytes != before-after {
		t.Fatalf("accounting mismatch: %#v before=%d after=%d", result, before, after)
	}
	if output, err := sysutil.NewCommand(qemuImg, "compare", "-U", backup, disk).CombinedOutput(); err != nil {
		t.Fatalf("rewritten guest content changed: %v (%s)", err, output)
	}
	afterInfo := reclaimTestInfo(t, qemuImg, disk)
	if afterInfo.VirtualSize != originalInfo.VirtualSize {
		t.Fatalf("virtual size changed: %d -> %d", originalInfo.VirtualSize, afterInfo.VirtualSize)
	}
	if afterInfo.BackingFilename != originalInfo.BackingFilename {
		t.Fatalf("backing changed: %q -> %q", originalInfo.BackingFilename, afterInfo.BackingFilename)
	}
	metadata, err := os.ReadFile(disk + ".nido.json")
	if err != nil || !bytes.Contains(metadata, []byte(`"arch":"amd64"`)) {
		t.Fatalf("architecture metadata not preserved: %s (%v)", metadata, err)
	}
	if _, err := os.Stat(filepath.Join(root, "run", name+".image.lock")); !os.IsNotExist(err) {
		t.Fatalf("image lease was not retired: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "vms", name+".reclaim.qcow2")); !os.IsNotExist(err) {
		t.Fatalf("temporary rewrite was not retired: %v", err)
	}
}

func TestReclaimSecondRunKeepsOriginal(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	disk := reclaimTestOverlay(t, root, name)
	if _, err := provider.Reclaim(context.Background(), name, ReclaimOptions{}); err != nil {
		t.Fatalf("first Reclaim: %v", err)
	}
	first, err := sysutil.AllocatedBytes(disk)
	if err != nil {
		t.Fatal(err)
	}
	result, err := provider.Reclaim(context.Background(), name, ReclaimOptions{})
	if err != nil {
		t.Fatalf("second Reclaim: %v", err)
	}
	if result.Rewritten || result.ReclaimedBytes != 0 {
		t.Fatalf("second run result = %#v", result)
	}
	if result.AfterBytes != first {
		t.Fatalf("second run changed accounting: %#v first=%d", result, first)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "vms")); err == nil {
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".reclaim") {
				t.Fatalf("discarded candidate left behind: %s", entry.Name())
			}
		}
	}
}

func TestReclaimUsesScratchDirectory(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	reclaimTestOverlay(t, root, name)
	scratch := t.TempDir()
	result, err := provider.Reclaim(context.Background(), name, ReclaimOptions{ScratchDir: scratch})
	if err != nil {
		t.Fatalf("Reclaim with scratch: %v", err)
	}
	if !result.ScratchUsed || !result.Rewritten || result.ReclaimedBytes < 4<<20 {
		t.Fatalf("result = %#v", result)
	}
	if result.ScratchDir != scratch {
		t.Fatalf("scratch dir = %q, want %q", result.ScratchDir, scratch)
	}
	entries, err := os.ReadDir(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("scratch directory retained files: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(root, "vms", name+".reclaim-incoming.qcow2")); !os.IsNotExist(err) {
		t.Fatalf("staged rewrite was not retired: %v", err)
	}
}

func TestReclaimNoopWithoutEligibleBlocks(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	qemuImg := reclaimTestQemuImg(t)
	disk := filepath.Join(root, "vms", name+".qcow2")
	reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", disk, "16M")
	result, err := provider.Reclaim(context.Background(), name, ReclaimOptions{})
	if err != nil {
		t.Fatalf("Reclaim: %v", err)
	}
	if result.Rewritten || result.ReclaimedBytes != 0 {
		t.Fatalf("empty disk result = %#v", result)
	}
	if result.AfterBytes != result.AllocatedBytes {
		t.Fatalf("no-op changed accounting: %#v", result)
	}
}

func TestReclaimRefusesUnsupportedLayouts(t *testing.T) {
	qemuImg := reclaimTestQemuImg(t)
	t.Run("internal snapshot", func(t *testing.T) {
		provider, root, name := reclaimTestProvider(t)
		disk := filepath.Join(root, "vms", name+".qcow2")
		reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", disk, "16M")
		reclaimTestRun(t, qemuImg, "snapshot", "-c", "before", disk)
		before, _ := sysutil.AllocatedBytes(disk)
		_, err := provider.Reclaim(context.Background(), name, ReclaimOptions{})
		if !errors.Is(err, ErrReclaimUnsupported) {
			t.Fatalf("snapshot error = %v", err)
		}
		after, _ := sysutil.AllocatedBytes(disk)
		if before != after {
			t.Fatalf("refused reclaim mutated the disk: %d -> %d", before, after)
		}
	})
	t.Run("raw format", func(t *testing.T) {
		provider, root, name := reclaimTestProvider(t)
		disk := filepath.Join(root, "vms", name+".qcow2")
		reclaimTestRun(t, qemuImg, "create", "-q", "-f", "raw", disk, "16M")
		_, err := provider.Reclaim(context.Background(), name, ReclaimOptions{})
		if !errors.Is(err, ErrReclaimUnsupported) {
			t.Fatalf("raw error = %v", err)
		}
	})
	t.Run("missing backing file", func(t *testing.T) {
		provider, root, name := reclaimTestProvider(t)
		base := filepath.Join(root, "vms", "missing-base.qcow2")
		disk := filepath.Join(root, "vms", name+".qcow2")
		reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", base, "16M")
		reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", "-b", base, "-F", "qcow2", disk, "16M")
		if err := os.Remove(base); err != nil {
			t.Fatal(err)
		}
		_, err := provider.Reclaim(context.Background(), name, ReclaimOptions{})
		if err == nil || !errors.Is(err, ErrReclaimUnsupported) {
			t.Fatalf("missing backing error = %v", err)
		}
	})
	t.Run("running VM", func(t *testing.T) {
		provider, root, name := reclaimTestProvider(t)
		disk := filepath.Join(root, "vms", name+".qcow2")
		reclaimTestRun(t, qemuImg, "create", "-q", "-f", "qcow2", disk, "16M")
		state := `{"arch":"amd64","name":"reclaim-fixture","pid":` + strconv.Itoa(os.Getpid()) + `,"ssh_port":50022}`
		if err := os.WriteFile(filepath.Join(root, "run", name+".json"), []byte(state), 0o600); err != nil {
			t.Fatal(err)
		}
		// A live PID that is not the recorded VM process is refused too: Nido
		// never rewrites a disk while any recorded owner is alive.
		if _, err := provider.Reclaim(context.Background(), name, ReclaimOptions{}); err == nil ||
			(!strings.Contains(err.Error(), "running") && !strings.Contains(err.Error(), "no longer belongs")) {
			t.Fatalf("running error = %v", err)
		}
	})
}

func TestReclaimRejectsConcurrentDiskOperation(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	reclaimTestOverlay(t, root, name)
	lease, err := sysutil.AcquireResource(filepath.Join(root, "run", name+".image.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	_, err = provider.Reclaim(context.Background(), name, ReclaimOptions{})
	if !errors.Is(err, ErrReclaimBusy) {
		t.Fatalf("concurrent error = %v", err)
	}
}

func TestReclaimRejectsMissingScratchDirectory(t *testing.T) {
	provider, root, name := reclaimTestProvider(t)
	reclaimTestOverlay(t, root, name)
	_, err := provider.Reclaim(context.Background(), name, ReclaimOptions{ScratchDir: filepath.Join(root, "absent")})
	if err == nil || !strings.Contains(err.Error(), "scratch directory") {
		t.Fatalf("missing scratch error = %v", err)
	}
}

func TestCheckReclaimSpace(t *testing.T) {
	plan := ReclaimPlan{ScratchRequiredBytes: 100, ScratchFreeBytes: 100, rewriteUpperBytes: 50, DiskFreeBytes: 50}
	if err := checkReclaimSpace(plan); err != nil {
		t.Fatalf("exact space refused: %v", err)
	}
	plan.ScratchFreeBytes = 99
	if err := checkReclaimSpace(plan); !errors.Is(err, ErrReclaimNoSpace) {
		t.Fatalf("scratch shortage error = %v", err)
	}
	plan.ScratchFreeBytes = 100
	plan.DiskFreeBytes = 49
	if err := checkReclaimSpace(plan); !errors.Is(err, ErrReclaimNoSpace) {
		t.Fatalf("disk shortage error = %v", err)
	}
}

func TestParseQemuImgMapPayload(t *testing.T) {
	raw := []byte(`[
		{"start":0,"length":1048576,"depth":1,"present":true,"zero":false,"data":true,"compressed":false},
		{"start":1048576,"length":8388608,"depth":0,"present":true,"zero":false,"data":true,"compressed":false},
		{"start":9437184,"length":8388608,"depth":0,"present":true,"zero":true,"data":false},
		{"start":17825792,"length":4194304,"depth":1,"present":true,"zero":false,"data":true,"compressed":false}
	]`)
	entries, err := parseQemuImgMap(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := reclaimPayloadBytes(entries); got != 8388608 {
		t.Fatalf("payload = %d", got)
	}
	if _, err := parseQemuImgMap([]byte(`[{"start":-1,"length":0}]`)); err == nil {
		t.Fatal("negative offset must fail")
	}
}

func TestValidateReclaimImageRefusals(t *testing.T) {
	layout := reclaimLayout{plan: ReclaimPlan{DiskPath: filepath.Join(t.TempDir(), "vm.qcow2")}}
	encrypted := true
	cases := []struct {
		name  string
		image qemuImgInfo
		want  string
	}{
		{"raw", qemuImgInfo{Format: "raw"}, "only qcow2"},
		{"encrypted", qemuImgInfo{Format: "qcow2", Encrypted: &encrypted}, "encrypted"},
		{"snapshots", qemuImgInfo{Format: "qcow2", Snapshots: []json.RawMessage{json.RawMessage(`{"name":"s"}`)}}, "snapshot"},
		{"bitmaps", qemuImgInfo{Format: "qcow2", Bitmaps: []json.RawMessage{json.RawMessage(`{"name":"b"}`)}}, "bitmap"},
		{"datafile", mustReclaimInfo(t, `{"format":"qcow2","format-specific":{"type":"qcow2","data":{"data-file":"payload.qcow2"}}}`), "external data file"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := validateReclaimImage("vm", test.image, &layout)
			if err == nil || !errors.Is(err, ErrReclaimUnsupported) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func reclaimTestInfo(t *testing.T, qemuImg, disk string) qemuImgInfo {
	t.Helper()
	output, err := sysutil.NewCommand(qemuImg, "info", "-U", "--output=json", disk).Output()
	if err != nil {
		t.Fatal(err)
	}
	var info qemuImgInfo
	if err := json.Unmarshal(output, &info); err != nil {
		t.Fatal(err)
	}
	return info
}

func mustReclaimInfo(t *testing.T, raw string) qemuImgInfo {
	t.Helper()
	var info qemuImgInfo
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		t.Fatal(err)
	}
	return info
}
