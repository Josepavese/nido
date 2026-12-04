package mcp

import (
	"context"
	"encoding/json"
	"github.com/Josepavese/nido/v4/internal/events"
	"github.com/Josepavese/nido/v4/internal/hardware"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	climeta "github.com/Josepavese/nido/v4/internal/cli"
	"github.com/Josepavese/nido/v4/internal/config"
	"github.com/Josepavese/nido/v4/internal/provider"
)

type mockProvider struct {
	cfg                  config.Config
	cachePruneUnusedOnly bool
	cachePruneCalls      int
	spawnName            string
	spawnOpts            provider.VMOptions
}

func (m *mockProvider) Spawn(name string, opts provider.VMOptions) error {
	m.spawnName = name
	m.spawnOpts = opts
	return nil
}
func (m *mockProvider) Start(name string, opts provider.VMOptions) error               { return nil }
func (m *mockProvider) Stop(name string) error                                         { return nil }
func (m *mockProvider) Resume(context.Context, string) error                           { return nil }
func (m *mockProvider) Delete(name string) error                                       { return nil }
func (m *mockProvider) List() ([]provider.VMStatus, error)                             { return nil, nil }
func (m *mockProvider) Info(name string) (provider.VMDetail, error)                    { return provider.VMDetail{}, nil }
func (m *mockProvider) GetConfig() config.Config                                       { return m.cfg }
func (m *mockProvider) CreateDisk(name string, size string, templatePath string) error { return nil }
func (m *mockProvider) CreateTemplate(vmName string, templateName string) (string, error) {
	return "", nil
}
func (m *mockProvider) ListTemplates() ([]string, error)                  { return nil, nil }
func (m *mockProvider) ListImages() ([]string, error)                     { return nil, nil }
func (m *mockProvider) ListAccelerators() ([]hardware.Accelerator, error) { return nil, nil }
func (m *mockProvider) GetUsedBackingFiles() ([]string, error)            { return nil, nil }
func (m *mockProvider) DeleteTemplate(name string, force bool) error      { return nil }
func (m *mockProvider) Prune() (int, error)                               { return 0, nil }
func (m *mockProvider) ListCachedImages() ([]provider.CachedImage, error) { return nil, nil }
func (m *mockProvider) CacheInfo() (provider.CacheInfoResult, error) {
	return provider.CacheInfoResult{}, nil
}
func (m *mockProvider) CacheRemove(name, version, arch string) error { return nil }
func (m *mockProvider) SSHArgs(name string) ([]string, error)        { return nil, nil }
func (m *mockProvider) Shutdown(ctx context.Context, name string, timeout time.Duration) (provider.ShutdownResult, error) {
	return provider.ShutdownResult{Name: name, Mode: "guest"}, nil
}
func (m *mockProvider) SnapshotCreate(ctx context.Context, name, snapshot string) (provider.DiskSnapshot, error) {
	return provider.DiskSnapshot{Name: snapshot, ID: 1}, nil
}
func (m *mockProvider) SnapshotList(ctx context.Context, name string) ([]provider.DiskSnapshot, error) {
	return []provider.DiskSnapshot{{ID: 1, Name: "before-test"}}, nil
}
func (m *mockProvider) SnapshotRestore(ctx context.Context, name, snapshot string) error { return nil }
func (m *mockProvider) SnapshotDelete(ctx context.Context, name, snapshot string) error  { return nil }
func (m *mockProvider) Reclaim(ctx context.Context, name string, opts provider.ReclaimOptions) (provider.ReclaimResult, error) {
	return provider.ReclaimResult{ReclaimPlan: provider.ReclaimPlan{VM: name}, Rewritten: true, Verified: true}, nil
}
func (m *mockProvider) WaitReady(ctx context.Context, name string, timeout time.Duration) (provider.GuestReadiness, error) {
	return provider.GuestReadiness{Ready: true, State: provider.ReadinessReady, Phase: provider.ReadinessPhaseReady}, nil
}
func (m *mockProvider) PortForward(name string, pf provider.PortForward) (provider.PortForward, error) {
	return pf, nil
}
func (m *mockProvider) PortUnforward(name string, guestPort int, protocol string) error  { return nil }
func (m *mockProvider) PortList(name string) ([]provider.PortForward, error)             { return nil, nil }
func (m *mockProvider) UpdateConfig(name string, updates provider.VMConfigUpdates) error { return nil }
func (m *mockProvider) Doctor() []string                                                 { return []string{"ok"} }
func (m *mockProvider) CachePrune(unusedOnly bool) (int, int64, error) {
	m.cachePruneCalls++
	m.cachePruneUnusedOnly = unusedOnly
	return 7, 1234, nil
}

func TestToolsCatalogIncludesExpectedToolsAndOmitsPassword(t *testing.T) {
	tools := ToolsCatalog()
	expected := map[string]bool{
		"nido_vm":        false,
		"nido_template":  false,
		"nido_image":     false,
		"nido_blueprint": false,
		"nido_system":    false,
	}

	for _, tool := range tools {
		name, _ := tool["name"].(string)
		if _, ok := expected[name]; ok {
			expected[name] = true
		}
		switch name {
		case "nido_vm":
			schema, _ := tool["inputSchema"].(map[string]interface{})
			props, _ := schema["properties"].(map[string]interface{})
			if _, ok := props["ssh_password"]; ok {
				t.Fatal("nido_vm must not expose ssh_password")
			}
		}
	}

	for name, found := range expected {
		if !found {
			t.Fatalf("%s not present in tool catalog", name)
		}
	}
}

func TestResourceAndPromptCatalogsExposeCompactSurface(t *testing.T) {
	if len(ResourcesCatalog()) != 11 {
		t.Fatalf("ResourcesCatalog() count = %d, want 11", len(ResourcesCatalog()))
	}
	if len(ResourceTemplatesCatalog()) != 3 {
		t.Fatalf("ResourceTemplatesCatalog() count = %d, want 3", len(ResourceTemplatesCatalog()))
	}
	if len(PromptsCatalog()) != 1 {
		t.Fatalf("PromptsCatalog() count = %d, want 1", len(PromptsCatalog()))
	}
}

func TestSystemToolCatalogCoversCLISystemActions(t *testing.T) {
	tools := ToolsCatalog()
	var actions []string
	for _, tool := range tools {
		if tool["name"] != "nido_system" {
			continue
		}
		schema, _ := tool["inputSchema"].(map[string]interface{})
		props, _ := schema["properties"].(map[string]interface{})
		action, _ := props["action"].(map[string]interface{})
		actions = stringEnum(action["enum"])
	}
	seen := map[string]bool{}
	for _, action := range actions {
		seen[action] = true
	}
	for _, want := range []string{"doctor", "version", "update_check", "update", "config_get", "config_set", "accel_list", "register", "completion", "build_image", "uninstall"} {
		if !seen[want] {
			t.Fatalf("nido_system action %q not present in tool catalog", want)
		}
	}
}

func TestMCPActionsCoverCLIManifest(t *testing.T) {
	manifest, err := climeta.LoadManifest()
	if err != nil {
		t.Fatal(err)
	}
	toolActions := toolActionsByName(ToolsCatalog())
	coverage := map[string]struct {
		tool   string
		action string
	}{
		"vm.list":                      {"nido_vm", "list"},
		"vm.info":                      {"nido_vm", "info"},
		"vm.spawn":                     {"nido_vm", "create"},
		"vm.start":                     {"nido_vm", "start"},
		"vm.stop":                      {"nido_vm", "stop"},
		"vm.shutdown":                  {"nido_vm", "shutdown"},
		"vm.resume":                    {"nido_vm", "resume"},
		"vm.wait":                      {"nido_vm", "wait"},
		"vm.ssh":                       {"nido_vm", "ssh"},
		"vm.delete":                    {"nido_vm", "delete"},
		"vm.prune":                     {"nido_vm", "prune"},
		"vm.reclaim":                   {"nido_vm", "reclaim"},
		"template.list":                {"nido_template", "list"},
		"template.create":              {"nido_template", "create"},
		"template.delete":              {"nido_template", "delete"},
		"snapshot.create":              {"nido_vm", "snapshot_create"},
		"snapshot.list":                {"nido_vm", "snapshot_list"},
		"snapshot.restore":             {"nido_vm", "snapshot_restore"},
		"snapshot.delete":              {"nido_vm", "snapshot_delete"},
		"cache.list":                   {"nido_image", "cache_list"},
		"cache.info":                   {"nido_image", "cache_info"},
		"cache.remove":                 {"nido_image", "cache_remove"},
		"cache.prune":                  {"nido_image", "cache_prune"},
		"images.list":                  {"nido_image", "list"},
		"images.pull":                  {"nido_image", "pull"},
		"images.info":                  {"nido_image", "info"},
		"images.remove":                {"nido_image", "remove"},
		"images.update":                {"nido_image", "refresh_catalog"},
		"blueprint.list":               {"nido_blueprint", "list"},
		"blueprint.info":               {"nido_blueprint", "info"},
		"blueprint.build":              {"nido_blueprint", "build"},
		"build":                        {"nido_blueprint", "build"},
		"system.events":                {"nido_events", "subscribe"},
		"system.migrate":               {"nido_system", "migrate"},
		"system.doctor":                {"nido_system", "doctor"},
		"system.accel.list":            {"nido_system", "accel_list"},
		"system.config":                {"nido_system", "config_get"},
		"system.config.set":            {"nido_system", "config_set"},
		"system.register":              {"nido_system", "register"},
		"system.version":               {"nido_system", "version"},
		"system.update":                {"nido_system", "update"},
		"system.uninstall":             {"nido_system", "uninstall"},
		"system.completion.bash":       {"nido_system", "completion"},
		"system.completion.zsh":        {"nido_system", "completion"},
		"system.completion.fish":       {"nido_system", "completion"},
		"system.completion.powershell": {"nido_system", "completion"},
	}
	exceptions := map[string]string{
		"ui.gui":          "interactive TUI, not an agent MCP operation",
		"system.mcp":      "MCP transport entrypoint",
		"system.mcp_help": "MCP guide is exposed by HelpPayload",
	}

	for _, action := range manifestActions(manifest.Commands) {
		if _, ok := exceptions[action]; ok {
			continue
		}
		mapped, ok := coverage[action]
		if !ok {
			t.Fatalf("CLI action %q has no MCP coverage mapping", action)
		}
		if !toolActions[mapped.tool][mapped.action] {
			t.Fatalf("CLI action %q maps to missing MCP action %s.%s", action, mapped.tool, mapped.action)
		}
	}
}

func manifestActions(commands []climeta.CommandSpec) []string {
	var actions []string
	for _, cmd := range commands {
		if cmd.Action != "" {
			actions = append(actions, cmd.Action)
		}
		actions = append(actions, manifestActions(cmd.Commands)...)
	}
	return actions
}

func toolActionsByName(tools []map[string]interface{}) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, tool := range tools {
		name, _ := tool["name"].(string)
		schema, _ := tool["inputSchema"].(map[string]interface{})
		props, _ := schema["properties"].(map[string]interface{})
		action, _ := props["action"].(map[string]interface{})
		out[name] = map[string]bool{}
		for _, value := range stringEnum(action["enum"]) {
			out[name][value] = true
		}
	}
	return out
}

func stringEnum(raw interface{}) []string {
	switch values := raw.(type) {
	case []string:
		return values
	case []interface{}:
		out := make([]string, 0, len(values))
		for _, value := range values {
			if s, ok := value.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func TestHelpPayloadIncludesGuideSections(t *testing.T) {
	payload := HelpPayload()
	for _, key := range []string{"summary", "transport", "discovery", "usage_rules", "examples", "tools", "resources", "resource_templates", "prompts"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("HelpPayload missing key %q", key)
		}
	}
}

func TestServerImageDirUsesProviderConfig(t *testing.T) {
	p := &mockProvider{
		cfg: config.Config{
			ImageDir: filepath.Join(t.TempDir(), "custom-images"),
		},
	}
	s := NewServer(p)

	if got := s.imageDir(); got != p.cfg.ImageDir {
		t.Fatalf("imageDir() = %q, want %q", got, p.cfg.ImageDir)
	}
}

func TestHandleToolsCallCachePruneDelegatesToProvider(t *testing.T) {
	p := &mockProvider{}
	s := NewServer(p)

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      42,
		Method:  "tools/call",
	}

	params := CallParams{
		Name: "nido_image",
	}
	args, err := json.Marshal(map[string]interface{}{"action": "cache_prune", "unused_only": true})
	if err != nil {
		t.Fatal(err)
	}
	params.Arguments = args
	req.Params, err = json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = oldStdout
	}()

	s.handleToolsCall(req)

	_ = w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if p.cachePruneCalls != 1 {
		t.Fatalf("CachePrune called %d times, want 1", p.cachePruneCalls)
	}
	if !p.cachePruneUnusedOnly {
		t.Fatal("CachePrune should receive unused_only=true")
	}
	if !strings.Contains(string(out), "\\\"removed_count\\\":7") {
		t.Fatalf("unexpected MCP response: %s", string(out))
	}
}

func TestVMCreateFromBuiltBlueprintImageAppliesBlueprintMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	cwd := filepath.Join(tmpDir, "project")
	imageDir := filepath.Join(tmpDir, "images")
	if err := os.MkdirAll(filepath.Join(cwd, "registry", "blueprints"), 0o755); err != nil {
		t.Fatalf("mkdir blueprint registry: %v", err)
	}
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		t.Fatalf("mkdir image dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(imageDir, "windows-fixture.qcow2"), []byte("qcow2"), 0o644); err != nil {
		t.Fatalf("write image fixture: %v", err)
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
	if err := os.WriteFile(filepath.Join(cwd, "registry", "blueprints", "windows-fixture.yaml"), data, 0o644); err != nil {
		t.Fatalf("write blueprint fixture: %v", err)
	}

	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWD)

	p := &mockProvider{cfg: config.Config{ImageDir: imageDir}}
	s := NewServer(p)
	raw, err := json.Marshal(map[string]interface{}{
		"action": "create",
		"name":   "win-vm",
		"image":  "windows-fixture",
		"web":    true,
	})
	if err != nil {
		t.Fatal(err)
	}

	payload, err := s.callVMTool(raw)
	if err != nil {
		t.Fatalf("callVMTool(create) failed: %v", err)
	}
	got, _ := payload.(map[string]interface{})
	if got["source"] != "image windows-fixture" {
		t.Fatalf("source = %v, want image windows-fixture", got["source"])
	}
	if p.spawnName != "win-vm" {
		t.Fatalf("spawn name = %q, want win-vm", p.spawnName)
	}
	if p.spawnOpts.DiskPath != filepath.Join(imageDir, "windows-fixture.qcow2") {
		t.Fatalf("disk path = %q", p.spawnOpts.DiskPath)
	}
	if p.spawnOpts.SSHUser != "vmuser" || p.spawnOpts.SSHPassword != "nido" {
		t.Fatalf("unexpected SSH metadata: user=%q password=%q", p.spawnOpts.SSHUser, p.spawnOpts.SSHPassword)
	}
	if p.spawnOpts.SeedFiles["windows-setup-openssh.ps1"] != "Write-Host ssh" {
		t.Fatalf("missing blueprint support seed files: %#v", p.spawnOpts.SeedFiles)
	}
	if _, ok := p.spawnOpts.SeedFiles["Autounattend.xml"]; ok {
		t.Fatalf("root answer file should not be copied to spawn seed: %#v", p.spawnOpts.SeedFiles)
	}
	if len(p.spawnOpts.Forwarding) != 2 {
		t.Fatalf("web forwarding count = %d, want 2", len(p.spawnOpts.Forwarding))
	}
}

func (m *mockProvider) ReloadConfig(path string) error {
	cfg, err := config.LoadConfig(path)
	if err != nil {
		return err
	}
	m.cfg = *cfg
	return nil
}

func (*mockProvider) Virtualization(guest string) hardware.Virtualization {
	return hardware.Virtualization{CPU: "qemu64"}
}

// A dedicated substitute proves that tool and resource surfaces depend on the
// VM contract, rather than the concrete QEMU implementation.
type acceleratorProvider struct {
	provider.VMProvider
	devices   []hardware.Accelerator
	scanError error
}

func (p acceleratorProvider) ListAccelerators() ([]hardware.Accelerator, error) {
	return p.devices, p.scanError
}
func TestAcceleratorSurfacesShareProviderContract(t *testing.T) {
	devices := []hardware.Accelerator{{ID: "0000:01:00.0", IsSafe: false, Warning: "No IOMMU group"}}
	for _, scanError := range []error{nil, hardware.ErrUnsupported} {
		server := NewServer(acceleratorProvider{VMProvider: &mockProvider{}, devices: devices, scanError: scanError})
		tool, toolError := server.callSystemTool(json.RawMessage(`{"action":"accel_list"}`))
		resource, resourceError := server.readResource("nido://system/accelerators")
		if scanError != nil {
			if toolError == nil || resourceError == nil {
				t.Fatal("unsupported capability reported as success")
			}
			continue
		}
		if toolError != nil || resourceError != nil {
			t.Fatalf("tool %v, resource %v", toolError, resourceError)
		}
		toolJSON, _ := json.Marshal(tool)
		resourceJSON, _ := json.Marshal(resource)
		if !strings.Contains(string(toolJSON), `"IsSafe":false`) || !strings.Contains(string(resourceJSON), `"IsSafe":false`) {
			t.Fatalf("lost hardware safety: %s %s", toolJSON, resourceJSON)
		}
	}
}

type sshProvider struct{ provider.VMProvider }

func (sshProvider) SSHArgs(string) ([]string, error) {
	return []string{"ssh", "-i", "key with spaces", "-l", "user;$HOME", "--", "127.0.0.1"}, nil
}
func TestSSHResponsePreservesStructuredArguments(t *testing.T) {
	server := NewServer(sshProvider{VMProvider: &mockProvider{}})
	result, err := server.callVMTool(json.RawMessage(`{"action":"ssh","name":"fixture"}`))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(result)
	var payload struct {
		Argv    []string `json:"argv"`
		Command string   `json:"command"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Argv) != 7 || payload.Argv[2] != "key with spaces" || payload.Argv[4] != "user;$HOME" {
		t.Fatalf("argv lost boundaries: %s", data)
	}
	if !strings.Contains(payload.Command, "'key with spaces'") || !strings.Contains(payload.Command, "'user;$HOME'") {
		t.Fatalf("unsafe command rendering: %s", data)
	}
}

func (m *mockProvider) EventPublisher() events.Publisher { return nil }

func (m *mockProvider) MigrateArchitecture() (int, error) { return 0, nil }

func TestVMCreatePropagatesArchitecture(t *testing.T) {
	for _, arch := range []string{"auto", "amd64", "arm64"} {
		p := &mockProvider{}
		s := &Server{Provider: p}
		raw, _ := json.Marshal(map[string]interface{}{"action": "create", "name": "isa-test", "arch": arch})
		if _, err := s.callVMTool(raw); err != nil {
			t.Fatal(err)
		}
		if p.spawnOpts.Arch != arch {
			t.Fatalf("architecture lost: %q", p.spawnOpts.Arch)
		}
	}
}

func TestVMWaitReturnsObservation(t *testing.T) {
	s := &Server{Provider: &mockProvider{}}
	raw, _ := json.Marshal(map[string]interface{}{"action": "wait", "name": "vm-a", "timeout_seconds": 5})
	result, err := s.callVMTool(raw)
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("wait result type = %T", result)
	}
	if payload["ready"] != true {
		t.Fatalf("wait result = %#v, want ready", payload)
	}
	readiness, ok := payload["readiness"].(provider.GuestReadiness)
	if !ok || readiness.State != provider.ReadinessReady {
		t.Fatalf("wait readiness = %#v", payload["readiness"])
	}

	invalid, _ := json.Marshal(map[string]interface{}{"action": "wait", "name": "vm-a", "timeout_seconds": 301})
	if _, err := s.callVMTool(invalid); err == nil {
		t.Fatal("timeout_seconds above the bound must fail")
	}
}

func TestVMShutdownReturnsGuestMode(t *testing.T) {
	s := &Server{Provider: &mockProvider{}}
	raw, _ := json.Marshal(map[string]interface{}{"action": "shutdown", "name": "vm-a", "timeout_seconds": 5})
	result, err := s.callVMTool(raw)
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := result.(map[string]interface{})
	if !ok || payload["action"] != "shutdown" || payload["status"] != "stopped" {
		t.Fatalf("shutdown result = %#v", result)
	}
	shutdown, ok := payload["shutdown"].(provider.ShutdownResult)
	if !ok || shutdown.Mode != "guest" {
		t.Fatalf("shutdown detail = %#v", payload["shutdown"])
	}

	invalid, _ := json.Marshal(map[string]interface{}{"action": "shutdown", "name": "vm-a", "timeout_seconds": 301})
	if _, err := s.callVMTool(invalid); err == nil {
		t.Fatal("shutdown timeout above the bound must fail")
	}
}

func TestVMSnapshotActionsUseStoppedDiskContract(t *testing.T) {
	s := &Server{Provider: &mockProvider{}}
	for _, action := range []string{"snapshot_create", "snapshot_list", "snapshot_restore", "snapshot_delete"} {
		raw, _ := json.Marshal(map[string]interface{}{"action": action, "name": "vm-a", "snapshot_name": "before-test"})
		result, err := s.callVMTool(raw)
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		payload, ok := result.(map[string]interface{})
		if !ok {
			t.Fatalf("%s result type = %T", action, result)
		}
		if payload["action"] != action {
			t.Fatalf("%s result = %#v", action, payload)
		}
	}
	missing, _ := json.Marshal(map[string]interface{}{"action": "snapshot_create", "name": "vm-a"})
	if _, err := s.callVMTool(missing); err == nil {
		t.Fatal("snapshot_create without snapshot_name must fail")
	}
}

func TestVMReclaimActionUsesStoppedDiskContract(t *testing.T) {
	s := &Server{Provider: &mockProvider{}}
	raw, _ := json.Marshal(map[string]interface{}{"action": "reclaim", "name": "vm-a", "scratch_dir": "/tmp/scratch"})
	result, err := s.callVMTool(raw)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	payload, ok := result.(map[string]interface{})
	if !ok || payload["action"] != "reclaim" || payload["status"] != "reclaimed" {
		t.Fatalf("reclaim result = %#v", result)
	}
	plan, ok := payload["reclaim"].(provider.ReclaimResult)
	if !ok || plan.VM != "vm-a" || !plan.Rewritten {
		t.Fatalf("reclaim detail = %#v", payload["reclaim"])
	}
	missing, _ := json.Marshal(map[string]interface{}{"action": "reclaim"})
	if _, err := s.callVMTool(missing); err == nil {
		t.Fatal("reclaim without name must fail")
	}
}

func (m *mockProvider) PrepareState(context.Context) error { return nil }
