package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Josepavese/nido/v4/internal/events"
	"github.com/Josepavese/nido/v4/internal/hardware"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Josepavese/nido/v4/internal/config"
	"github.com/Josepavese/nido/v4/internal/provider"
)

func TestJSONCommandsProduceSingleJSONAndNoStderr(t *testing.T) {
	app := testAppContext(t)

	cases := [][]string{
		{"ls", "--json"},
		{"info", "vm-a", "--json"},
		{"template", "list", "--json"},
		{"snapshot", "list", "vm-a", "--json"},
		{"snapshot", "create", "vm-a", "before-test", "--json"},
		{"snapshot", "restore", "vm-a", "before-test", "--json"},
		{"snapshot", "delete", "vm-a", "before-test", "--json"},
		{"shutdown", "vm-a", "--json"},
		{"cache", "info", "--json"},
		{"blueprint", "list", "--json"},
		{"doctor", "--json"},
		{"accel", "list", "--json"},
		{"config", "--json"},
		{"version", "--json"},
		{"register", "--json"},
	}

	for _, args := range cases {
		t.Run(args[0], func(t *testing.T) {
			root, err := newRootCommand(app)
			if err != nil {
				t.Fatalf("newRootCommand failed: %v", err)
			}
			stdout, stderr := captureProcessIO(t, func() {
				root.SetArgs(args)
				if err := root.Execute(); err != nil {
					t.Fatalf("Execute(%v) failed: %v", args, err)
				}
			})

			if stderr != "" {
				t.Fatalf("expected empty stderr for %v, got %q", args, stderr)
			}
			if count := bytes.Count([]byte(stdout), []byte("\n")); count != 1 {
				t.Fatalf("expected exactly one JSON line for %v, got %d lines: %q", args, count, stdout)
			}

			var payload map[string]any
			if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
				t.Fatalf("stdout is not valid JSON for %v: %v\n%s", args, err, stdout)
			}
		})
	}
}

func TestHumanOutputUsesUnifiedStyle(t *testing.T) {
	app := testAppContext(t)
	root, err := newRootCommand(app)
	if err != nil {
		t.Fatalf("newRootCommand failed: %v", err)
	}

	stdout, stderr := captureProcessIO(t, func() {
		root.SetArgs([]string{"config"})
		if err := root.Execute(); err != nil {
			t.Fatalf("Execute(config) failed: %v", err)
		}
	})

	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	for _, want := range []string{"NIDO", "Backup Dir", "SSH User", "Image Dir"} {
		if !bytes.Contains([]byte(stdout), []byte(want)) {
			t.Fatalf("expected %q in styled output:\n%s", want, stdout)
		}
	}
}

func TestHumanCommandsExecuteWithUnifiedOutput(t *testing.T) {
	app := testAppContext(t)
	cases := []struct {
		args []string
		want []string
	}{
		{args: []string{"ls"}, want: []string{"NAME", "STATE", "vm-a"}},
		{args: []string{"info", "vm-a"}, want: []string{"NIDO", "VM DETAILS", "127.0.0.1"}},
		{args: []string{"template", "list"}, want: []string{"TEMPLATES", "base-template"}},
		{args: []string{"cache", "info"}, want: []string{"CACHE STATISTICS", "Total Images"}},
		{args: []string{"doctor"}, want: []string{"SYSTEM DIAGNOSTICS", "Diagnostics completed."}},
	}

	for _, tc := range cases {
		t.Run(tc.args[0], func(t *testing.T) {
			root, err := newRootCommand(app)
			if err != nil {
				t.Fatalf("newRootCommand failed: %v", err)
			}
			stdout, stderr := captureProcessIO(t, func() {
				root.SetArgs(tc.args)
				if err := root.Execute(); err != nil {
					t.Fatalf("Execute(%v) failed: %v", tc.args, err)
				}
			})
			if stderr != "" {
				t.Fatalf("expected empty stderr, got %q", stderr)
			}
			for _, want := range tc.want {
				if !bytes.Contains([]byte(stdout), []byte(want)) {
					t.Fatalf("expected %q in output for %v:\n%s", want, tc.args, stdout)
				}
			}
		})
	}
}

func TestImageInfoAndRemoveJSONStayClean(t *testing.T) {
	app := testAppContext(t)
	writeCatalogFixture(t, app.Cwd)
	diskPath := filepath.Join(app.ImageDir(), "ubuntu-24.04.qcow2")
	if err := os.WriteFile(diskPath, []byte("qcow2"), 0o644); err != nil {
		t.Fatalf("write disk fixture: %v", err)
	}

	stdout, stderr := captureProcessIO(t, func() {
		cmdImageInfo(app.Cwd, app.ImageDir(), []string{"ubuntu:24.04"}, true, "amd64")
	})
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	assertSingleJSON(t, stdout)
	assertCatalogFixtureUsed(t, stdout, app.ImageDir())

	stdout, stderr = captureProcessIO(t, func() {
		cmdImageRemove(app.ImageDir(), fakeProvider{}, []string{"ubuntu:24.04"}, true, "amd64")
	})
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	assertSingleJSON(t, stdout)
}

func TestBlueprintListAndInfoJSONStayClean(t *testing.T) {
	app := testAppContext(t)
	writeBlueprintFixture(t, app.Cwd)

	root, err := newRootCommand(app)
	if err != nil {
		t.Fatalf("newRootCommand failed: %v", err)
	}
	stdout, stderr := captureProcessIO(t, func() {
		root.SetArgs([]string{"blueprint", "list", "--json"})
		if err := root.Execute(); err != nil {
			t.Fatalf("Execute(blueprint list) failed: %v", err)
		}
	})
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	if !bytes.Contains([]byte(stdout), []byte("fixture-blueprint")) {
		t.Fatalf("expected fixture blueprint in list output:\n%s", stdout)
	}
	assertSingleJSON(t, stdout)

	root, err = newRootCommand(app)
	if err != nil {
		t.Fatalf("newRootCommand failed: %v", err)
	}
	stdout, stderr = captureProcessIO(t, func() {
		root.SetArgs([]string{"blueprint", "info", "fixture-blueprint", "--json"})
		if err := root.Execute(); err != nil {
			t.Fatalf("Execute(blueprint info) failed: %v", err)
		}
	})
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	if !bytes.Contains([]byte(stdout), []byte("fixture-blueprint.qcow2")) {
		t.Fatalf("expected fixture output image in info output:\n%s", stdout)
	}
	assertSingleJSON(t, stdout)
}

func TestApplyBlueprintImageMetadataAddsSpawnSeedFiles(t *testing.T) {
	app := testAppContext(t)
	dir := filepath.Join(app.Cwd, "registry", "blueprints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir blueprint registry: %v", err)
	}
	data := []byte(`arch: amd64
name: windows-fixture
description: Windows fixture blueprint
version: "0.1.0"
ssh_user: vmuser
ssh_password: nido
iso_url: https://example.test/windows.iso
iso_checksum: ""
build_specs:
  cpu: 1
  memory: 512M
  timeout: 1m
output_image: windows-fixture.qcow2
output_size: 1G
scripts:
  Autounattend.xml: "<unattend/>"
  windows-setup-openssh.ps1: "Write-Host ssh"
`)
	if err := os.WriteFile(filepath.Join(dir, "windows-fixture.yaml"), data, 0o644); err != nil {
		t.Fatalf("write blueprint fixture: %v", err)
	}

	sshUser := ""
	sshPassword := ""
	var seedFiles map[string]string
	applyBlueprintImageMetadata(app, "windows-fixture", &sshUser, &sshPassword, &seedFiles)

	if sshUser != "vmuser" || sshPassword != "nido" {
		t.Fatalf("unexpected SSH metadata: user=%q password=%q", sshUser, sshPassword)
	}
	if seedFiles["windows-setup-openssh.ps1"] != "Write-Host ssh" {
		t.Fatalf("missing Windows setup script seed file: %#v", seedFiles)
	}
	if _, ok := seedFiles["Autounattend.xml"]; ok {
		t.Fatalf("Autounattend.xml should not be included in spawn seed files: %#v", seedFiles)
	}
}

func testAppContext(t *testing.T) *appContext {
	t.Helper()
	nidoDir := t.TempDir()
	cfg := &config.Config{
		BackupDir:      filepath.Join(nidoDir, "backups"),
		SSHUser:        "vmuser",
		ImageDir:       filepath.Join(nidoDir, "images"),
		LinkedClones:   true,
		PortRangeStart: 30000,
		PortRangeEnd:   32767,
	}
	if err := os.MkdirAll(cfg.BackupDir, 0o755); err != nil {
		t.Fatalf("mkdir backup dir: %v", err)
	}
	if err := os.MkdirAll(cfg.ImageDir, 0o755); err != nil {
		t.Fatalf("mkdir image dir: %v", err)
	}
	return &appContext{
		NidoDir:    nidoDir,
		Cwd:        t.TempDir(),
		ConfigPath: filepath.Join(nidoDir, "config.env"),
		Config:     cfg,
		Provider:   fakeProvider{},
	}
}

func writeBlueprintFixture(t *testing.T, cwd string) {
	t.Helper()
	dir := filepath.Join(cwd, "registry", "blueprints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir blueprint registry: %v", err)
	}
	data := []byte(`arch: amd64
name: fixture-blueprint
description: Fixture blueprint
version: "0.1.0"
iso_url: https://example.test/fixture.iso
iso_checksum: ""
build_specs:
  cpu: 1
  memory: 512M
  timeout: 1m
output_image: fixture-blueprint.qcow2
output_size: 1G
scripts:
  setup.cmd: echo ok
`)
	if err := os.WriteFile(filepath.Join(dir, "fixture-blueprint.yaml"), data, 0o644); err != nil {
		t.Fatalf("write blueprint fixture: %v", err)
	}
}

type fakeProvider struct{}

func (fakeProvider) Spawn(name string, opts provider.VMOptions) error { return nil }
func (fakeProvider) Start(name string, opts provider.VMOptions) error { return nil }
func (fakeProvider) Stop(name string) error                           { return nil }
func (fakeProvider) Resume(context.Context, string) error             { return nil }
func (fakeProvider) Shutdown(ctx context.Context, name string, timeout time.Duration) (provider.ShutdownResult, error) {
	return provider.ShutdownResult{Name: name, Mode: "guest", PID: 123}, nil
}
func (fakeProvider) SnapshotCreate(ctx context.Context, name, snapshot string) (provider.DiskSnapshot, error) {
	return provider.DiskSnapshot{Name: snapshot, ID: 1}, nil
}
func (fakeProvider) SnapshotList(ctx context.Context, name string) ([]provider.DiskSnapshot, error) {
	return []provider.DiskSnapshot{{ID: 1, Name: "before-test"}}, nil
}
func (fakeProvider) SnapshotRestore(ctx context.Context, name, snapshot string) error { return nil }
func (fakeProvider) SnapshotDelete(ctx context.Context, name, snapshot string) error  { return nil }
func (fakeProvider) Delete(name string) error                                         { return nil }
func (fakeProvider) List() ([]provider.VMStatus, error) {
	return []provider.VMStatus{{Name: "vm-a", State: "running", PID: 123, SSHPort: 50022, VNCPort: 59000, SSHUser: "vmuser"}}, nil
}
func (fakeProvider) Info(name string) (provider.VMDetail, error) {
	return provider.VMDetail{
		Name: name, State: "running", IP: "127.0.0.1", SSHUser: "vmuser", SSHPort: 50022, VNCPort: 59000, MemoryMB: 2048, VCPUs: 2,
	}, nil
}
func (fakeProvider) ReloadConfig(string) error { return nil }
func (fakeProvider) GetConfig() config.Config  { return config.Config{} }
func (fakeProvider) CreateDisk(name string, size string, templatePath string) error {
	return nil
}
func (fakeProvider) CreateTemplate(vmName string, templateName string) (string, error) {
	return "/tmp/" + templateName + ".compact.qcow2", nil
}
func (fakeProvider) ListTemplates() ([]string, error)                  { return []string{"base-template"}, nil }
func (fakeProvider) ListImages() ([]string, error)                     { return []string{"ubuntu:24.04"}, nil }
func (fakeProvider) ListAccelerators() ([]hardware.Accelerator, error) { return nil, nil }
func (fakeProvider) GetUsedBackingFiles() ([]string, error)            { return nil, nil }
func (fakeProvider) DeleteTemplate(name string, force bool) error      { return nil }
func (fakeProvider) Prune() (int, error)                               { return 1, nil }
func (fakeProvider) Reclaim(ctx context.Context, name string, opts provider.ReclaimOptions) (provider.ReclaimResult, error) {
	return provider.ReclaimResult{ReclaimPlan: provider.ReclaimPlan{VM: name}, Rewritten: true, Verified: true}, nil
}
func (fakeProvider) ListCachedImages() ([]provider.CachedImage, error) {
	return []provider.CachedImage{{Name: "ubuntu", Version: "24.04", Size: "1.2 GB"}}, nil
}
func (fakeProvider) CacheInfo() (provider.CacheInfoResult, error) {
	return provider.CacheInfoResult{Count: 1, TotalSize: "1.2 GB"}, nil
}
func (fakeProvider) CachePrune(unusedOnly bool) (int, int64, error) { return 1, 1024, nil }
func (fakeProvider) CacheRemove(name, version, arch string) error   { return nil }
func (fakeProvider) SSHArgs(name string) ([]string, error) {
	return []string{"ssh", "-p", "50022", "vmuser@127.0.0.1"}, nil
}
func (fakeProvider) WaitReady(ctx context.Context, name string, timeout time.Duration) (provider.GuestReadiness, error) {
	return provider.GuestReadiness{
		Ready:     true,
		State:     provider.ReadinessReady,
		Phase:     provider.ReadinessPhaseReady,
		PID:       123,
		CheckedAt: time.Now().UTC(),
	}, nil
}
func (fakeProvider) PortForward(name string, pf provider.PortForward) (provider.PortForward, error) {
	return pf, nil
}
func (fakeProvider) PortUnforward(name string, guestPort int, protocol string) error  { return nil }
func (fakeProvider) PortList(name string) ([]provider.PortForward, error)             { return nil, nil }
func (fakeProvider) UpdateConfig(name string, updates provider.VMConfigUpdates) error { return nil }
func (fakeProvider) Doctor() []string {
	return []string{"Binary: QEMU [PASS] /usr/bin/qemu-system-x86_64"}
}

func captureProcessIO(t *testing.T, fn func()) (string, string) {
	t.Helper()

	oldStdout := os.Stdout
	oldStderr := os.Stderr
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stderr pipe: %v", err)
	}
	os.Stdout = stdoutW
	os.Stderr = stderrW

	stdoutBuf := &bytes.Buffer{}
	stderrBuf := &bytes.Buffer{}
	doneOut := make(chan struct{})
	doneErr := make(chan struct{})
	go func() {
		_, _ = stdoutBuf.ReadFrom(stdoutR)
		close(doneOut)
	}()
	go func() {
		_, _ = stderrBuf.ReadFrom(stderrR)
		close(doneErr)
	}()

	fn()

	_ = stdoutW.Close()
	_ = stderrW.Close()
	os.Stdout = oldStdout
	os.Stderr = oldStderr
	<-doneOut
	<-doneErr
	_ = stdoutR.Close()
	_ = stderrR.Close()
	return stdoutBuf.String(), stderrBuf.String()
}

func assertSingleJSON(t *testing.T, stdout string) {
	t.Helper()
	if count := bytes.Count([]byte(stdout), []byte("\n")); count != 1 {
		t.Fatalf("expected exactly one JSON line, got %d lines: %q", count, stdout)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
}

func assertCatalogFixtureUsed(t *testing.T, stdout, imageDir string) {
	t.Helper()
	var payload struct {
		Data struct {
			Image struct {
				Version struct {
					URL       string `json:"url"`
					SizeBytes int64  `json:"size_bytes"`
				} `json:"version"`
			} `json:"image"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
	if payload.Data.Image.Version.URL != "https://example.test/ubuntu.qcow2" {
		t.Fatalf("image info did not use fixture catalog: %s", stdout)
	}
	if payload.Data.Image.Version.SizeBytes != 12345 {
		t.Fatalf("image info size_bytes came from the wrong catalog: %s", stdout)
	}
	if _, err := os.Stat(filepath.Join(imageDir, ".catalog.json")); !os.IsNotExist(err) {
		t.Fatalf("image info should not create or use remote catalog cache, stat err = %v", err)
	}
}

func writeCatalogFixture(t *testing.T, cwd string) {
	t.Helper()
	regDir := filepath.Join(cwd, "registry")
	if err := os.MkdirAll(regDir, 0o755); err != nil {
		t.Fatalf("mkdir registry: %v", err)
	}
	data := `{
  "schema_version": "1.0",
  "updated_at": "2026-01-01T00:00:00Z",
  "images": [
    {
      "name": "ubuntu",
      "registry": "official",
      "description": "Ubuntu image",
      "ssh_user": "vmuser",
      "versions": [
        {
          "version": "24.04",
          "aliases": ["latest"],
          "arch": "amd64",
          "url": "https://example.test/ubuntu.qcow2",
          "checksum_type": "sha256",
          "checksum": "abc",
          "size_bytes": 12345,
          "format": "qcow2"
        }
      ]
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(regDir, "images.json"), []byte(data), 0o644); err != nil {
		t.Fatalf("write catalog: %v", err)
	}
}

func (fakeProvider) Virtualization(guest string) hardware.Virtualization {
	return hardware.Virtualization{CPU: "qemu64"}
}

func (fakeProvider) EventPublisher() events.Publisher { return nil }

func (m fakeProvider) MigrateArchitecture() (int, error) { return 0, nil }

type architectureProvider struct {
	fakeProvider
	opts provider.VMOptions
}

func (p *architectureProvider) Spawn(name string, opts provider.VMOptions) error {
	p.opts = opts
	return nil
}

func TestSpawnArchitectureFlag(t *testing.T) {
	for _, arch := range []string{"auto", "amd64", "arm64"} {
		app := testAppContext(t)
		p := &architectureProvider{}
		app.Provider = p
		root, err := newRootCommand(app)
		if err != nil {
			t.Fatal(err)
		}
		root.SetArgs([]string{"spawn", "isa-test", "--arch", arch, "--json"})
		stdout, stderr := captureProcessIO(t, func() {
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
		})
		if p.opts.Arch != arch || stderr != "" || !strings.Contains(stdout, `"status":"ok"`) {
			t.Fatalf("lost architecture: %s %s %#v", stdout, stderr, p.opts)
		}
	}
}

func TestWaitJSONReady(t *testing.T) {
	app := testAppContext(t)
	root, err := newRootCommand(app)
	if err != nil {
		t.Fatalf("newRootCommand failed: %v", err)
	}

	stdout, stderr := captureProcessIO(t, func() {
		root.SetArgs([]string{"wait", "vm-a", "--json"})
		if err := root.Execute(); err != nil {
			t.Fatalf("Execute(wait) failed: %v", err)
		}
	})
	if stderr != "" {
		t.Fatalf("expected empty stderr, got %q", stderr)
	}
	assertSingleJSON(t, stdout)

	var payload struct {
		Status string `json:"status"`
		Data   struct {
			Action struct {
				Name   string `json:"name"`
				Result string `json:"result"`
			} `json:"action"`
			Readiness struct {
				Ready bool   `json:"ready"`
				State string `json:"state"`
			} `json:"readiness"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("decode wait payload: %v\n%s", err, stdout)
	}
	if payload.Status != "ok" || payload.Data.Action.Result != "ready" || !payload.Data.Readiness.Ready || payload.Data.Readiness.State != "ready" {
		t.Fatalf("unexpected wait payload: %s", stdout)
	}
}

func (m fakeProvider) PrepareState(context.Context) error { return nil }
