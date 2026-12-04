package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Josepavese/nido/v4/internal/events"
	"github.com/Josepavese/nido/v4/internal/machine"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Josepavese/nido/v4/internal/build"
	"github.com/Josepavese/nido/v4/internal/builder"
	"github.com/Josepavese/nido/v4/internal/config"
	"github.com/Josepavese/nido/v4/internal/image"
	"github.com/Josepavese/nido/v4/internal/lifecycle"
	"github.com/Josepavese/nido/v4/internal/pkg/sysutil"
	"github.com/Josepavese/nido/v4/internal/provider"
)

// JSONRPCRequest represents a standard JSON-RPC 2.0 request.
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// JSONRPCResponse represents a standard JSON-RPC 2.0 response.
type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError represents a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// CallParams wraps the tool name and arguments for a tools/call request.
type CallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type ResourceReadParams struct {
	URI string `json:"uri"`
}

type PromptGetParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

// Server handles MCP protocol over stdio.
// It exposes a compact MCP surface tuned for agentic use.
type Server struct {
	Provider          provider.VMProvider
	Events            events.Source
	ConfigFile        string
	output            io.Writer
	outputMu          sync.Mutex
	eventMu           sync.Mutex
	subscriptions     map[string]eventSubscription
	pending           map[string]bool
	recent            []events.Event
	initialized       bool
	connected         bool
	resyncRequired    bool
	eventEpoch        string
	eventSequence     uint64
	configDirty       bool
	observerAvailable bool
}

// NewServer creates a new MCP server with the given VM provider.
func NewServer(p provider.VMProvider) *Server {
	return &Server{Provider: p, subscriptions: map[string]eventSubscription{}, pending: map[string]bool{}}
}

// ToolsCatalog returns the compact MCP tool catalog.
func ToolsCatalog() []map[string]interface{} {
	return []map[string]interface{}{
		eventToolCatalog(),
		{
			"name":        "nido_vm",
			"description": "Operate the VM fleet through a single high-power tool. Use actions such as list, info, create, start, stop, resume, shutdown, wait, delete, ssh, prune, reclaim, config_update, port_forward, port_unforward, port_list, snapshot_create, snapshot_list, snapshot_restore, and snapshot_delete. shutdown asks the guest to power off and never force-terminates; stop is the forced host-process stop. On Linux and macOS, resume continues a paused guest in place after host storage recovers. Snapshots are disk-only, require a stopped VM, and never capture guest memory. reclaim rewrites one stopped VM's qcow2 disk to release host blocks and reports eligible space before mutating. Prefer resources like nido://fleet/vms or nido://vm/{name} for inspection when your client supports resources; use this tool for mutations or as a universal fallback.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":          map[string]interface{}{"type": "string", "enum": []string{"list", "info", "create", "start", "stop", "resume", "shutdown", "wait", "delete", "ssh", "prune", "reclaim", "config_update", "port_forward", "port_unforward", "port_list", "snapshot_create", "snapshot_list", "snapshot_restore", "snapshot_delete"}},
					"name":            map[string]interface{}{"type": "string", "description": "VM name for any action that targets a specific VM."},
					"snapshot_name":   map[string]interface{}{"type": "string", "description": "Disk snapshot tag for snapshot_create, snapshot_restore, or snapshot_delete; spaces are allowed."},
					"scratch_dir":     map[string]interface{}{"type": "string", "description": "For action=reclaim: directory for the temporary rewritten disk; defaults to the VM directory."},
					"template":        map[string]interface{}{"type": "string", "description": "Template name for action=create."},
					"arch":            map[string]interface{}{"type": "string", "enum": append([]string{machine.Auto}, machine.Architectures()...), "description": "Guest ISA; omitted or auto selects the native host architecture."},
					"image":           map[string]interface{}{"type": "string", "description": "Image tag like ubuntu:24.04 for action=create."},
					"user_data":       map[string]interface{}{"type": "string", "description": "Cloud-init user-data content for action=create."},
					"gui":             map[string]interface{}{"type": "boolean"},
					"cmdline":         map[string]interface{}{"type": "string"},
					"memory_mb":       map[string]interface{}{"type": "integer"},
					"vcpus":           map[string]interface{}{"type": "integer"},
					"ports":           map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "Port rules like [\"http:80:30080/tcp\"]."},
					"raw_qemu_args":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}, "description": "For config_update: replace saved arguments in order; omit to preserve, or send [] to clear. Takes effect on next start."},
					"accelerators":    map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
					"mapping":         map[string]interface{}{"type": "string", "description": "Single port mapping used by action=port_forward."},
					"guest_port":      map[string]interface{}{"type": "integer", "description": "Guest port used by action=port_unforward."},
					"protocol":        map[string]interface{}{"type": "string", "description": "Protocol used by action=port_unforward, typically tcp or udp."},
					"timeout_seconds": map[string]interface{}{"type": "integer", "description": "For action=wait or shutdown: maximum seconds to wait (default 60, max 300)."},
					"ssh_port":        map[string]interface{}{"type": "integer"},
					"vnc_port":        map[string]interface{}{"type": "integer"},
					"ssh_user":        map[string]interface{}{"type": "string"},
					"web":             map[string]interface{}{"type": "boolean", "description": "Expose HTTP and HTTPS defaults for action=create."},
					"ftp":             map[string]interface{}{"type": "boolean", "description": "Expose FTP default port for action=create."},
				},
				"required": []string{"action"},
			},
		},
		{
			"name":        "nido_template",
			"description": "Manage reusable VM templates with a single tool. Supported actions are list, create, and delete. Use nido://fleet/templates when you only need to inspect template names.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":        map[string]interface{}{"type": "string", "enum": []string{"list", "create", "delete"}},
					"vm_name":       map[string]interface{}{"type": "string", "description": "Source VM for action=create."},
					"template_name": map[string]interface{}{"type": "string", "description": "Template name for action=create."},
					"name":          map[string]interface{}{"type": "string", "description": "Template name for action=delete."},
				},
				"required": []string{"action"},
			},
		},
		{
			"name":        "nido_image",
			"description": "Manage the image catalog and cache through one namespaced tool. Supported actions are list, info, pull, remove, refresh_catalog, cache_list, cache_info, cache_remove, and cache_prune. Prefer resources like nido://catalog/images, nido://image/{tag}, and nido://storage/cache for inspection to reduce token usage.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"arch":        map[string]interface{}{"type": "string", "enum": append([]string{machine.Auto}, machine.Architectures()...)},
					"action":      map[string]interface{}{"type": "string", "enum": []string{"list", "info", "pull", "remove", "refresh_catalog", "cache_list", "cache_info", "cache_remove", "cache_prune"}},
					"image":       map[string]interface{}{"type": "string", "description": "Image tag like debian:12."},
					"unused_only": map[string]interface{}{"type": "boolean", "description": "Defaults to true. Cache pruning protects all VM backing images; false is rejected."},
				},
				"required": []string{"action"},
			},
		},
		{
			"name":        "nido_blueprint",
			"description": "Manage buildable image blueprints. Supported actions are list, info, and build. Prefer nido://catalog/blueprints and nido://blueprint/{name} for read-only inspection.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":         map[string]interface{}{"type": "string", "enum": []string{"list", "info", "build"}},
					"name":           map[string]interface{}{"type": "string", "description": "Blueprint name for action=info or action=build."},
					"blueprint_name": map[string]interface{}{"type": "string", "description": "Compatibility alias for name."},
				},
				"required": []string{"action"},
			},
		},
		{
			"name":        "nido_system",
			"description": "Access system-wide Nido operations that are not tied to one VM. Supported actions are migrate, doctor, version, update_check, update, config_get, config_set, accel_list, register, completion, build_image, and uninstall. Use read-only resources when possible.",
			"inputSchema": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"action":         map[string]interface{}{"type": "string", "enum": []string{"migrate", "doctor", "version", "update_check", "update", "config_get", "config_set", "accel_list", "register", "completion", "build_image", "uninstall"}},
					"blueprint_name": map[string]interface{}{"type": "string", "description": "Blueprint used by action=build_image."},
					"key":            map[string]interface{}{"type": "string", "description": "Global config key for action=config_set."},
					"value":          map[string]interface{}{"type": "string", "description": "Global config value for action=config_set."},
					"shell":          map[string]interface{}{"type": "string", "enum": []string{"bash", "zsh", "fish", "powershell"}, "description": "Shell for action=completion."},
					"force":          map[string]interface{}{"type": "boolean", "description": "Required for action=uninstall."},
				},
				"required": []string{"action"},
			},
		},
	}
}

// ResourcesCatalog returns fixed read-only resources.
func ResourcesCatalog() []map[string]interface{} {
	return []map[string]interface{}{
		{"name": "Event stream", "uri": events.Stream, "mimeType": "application/json", "description": "Session event subscriptions, stream health and bounded recent core events."},
		{"name": "Fleet VMs", "uri": events.Fleet, "mimeType": "application/json", "description": "Compact fleet summary for all known VMs."},
		{"name": "Fleet Templates", "uri": events.Templates, "mimeType": "application/json", "description": "Template names available for cloning."},
		{"name": "Image Catalog", "uri": events.Images, "mimeType": "application/json", "description": "Compact image catalog summary optimized for agent browsing."},
		{"name": "Blueprint Catalog", "uri": events.Blueprints, "mimeType": "application/json", "description": "Buildable image blueprint summaries, including output cache state."},
		{"name": "Cache Summary", "uri": events.Cache, "mimeType": "application/json", "description": "Cache stats plus cached image entries."},
		{"name": "System Config", "uri": events.Config, "mimeType": "application/json", "description": "Current provider configuration."},
		{"name": "System Doctor", "uri": "nido://system/doctor", "mimeType": "application/json", "description": "Diagnostic report for the local environment."},
		{"name": "System Version", "uri": events.VersionResource, "mimeType": "application/json", "description": "Current Nido version and protocol."},
		{"name": "System Accelerators", "uri": "nido://system/accelerators", "mimeType": "application/json", "description": "PCI accelerator candidates."},
		{"name": "MCP Registration", "uri": "nido://system/mcp-registration", "mimeType": "application/json", "description": "MCP client registration block."},
	}
}

// ResourceTemplatesCatalog returns parameterized resources for targeted inspection.
func ResourceTemplatesCatalog() []map[string]interface{} {
	return []map[string]interface{}{
		{"name": "VM Detail", "uriTemplate": events.VMResourcePrefix + "{name}", "mimeType": "application/json", "description": "Detailed state for one VM."},
		{"name": "Image Detail", "uriTemplate": "nido://image/{tag}{?arch}", "mimeType": "application/json", "description": "Detailed catalog metadata for one image tag."},
		{"name": "Blueprint Detail", "uriTemplate": "nido://blueprint/{name}", "mimeType": "application/json", "description": "Detailed metadata for one image blueprint."},
	}
}

// PromptsCatalog returns helper prompts for MCP clients.
func PromptsCatalog() []map[string]interface{} {
	return []map[string]interface{}{
		{
			"name":        "nido_task_router",
			"description": "Guidance for using Nido efficiently through MCP with low token overhead.",
			"arguments":   []map[string]interface{}{},
		},
	}
}

// HelpPayload returns the machine-readable MCP usage guide.
func HelpPayload() map[string]interface{} {
	return map[string]interface{}{
		"summary": "Nido exposes a compact MCP surface for agents: use resources for inspection and tools for mutations.",
		"transport": map[string]interface{}{
			"type":    "stdio",
			"command": "nido",
			"args":    []string{"mcp"},
		},
		"discovery": map[string]interface{}{
			"tool_listing_method":              "tools/list",
			"resource_listing_method":          "resources/list",
			"resource_template_listing_method": "resources/templates/list",
			"prompt_listing_method":            "prompts/list",
			"prompt_get_method":                "prompts/get",
			"resource_read_method":             "resources/read",
		},
		"usage_rules": []string{
			"Prefer resources for read-only inspection because they are cheaper and easier for agents to plan around.",
			"Use tools only for mutations or when your MCP client cannot read resources.",
			"Use nido_vm for VM lifecycle, inspection fallback, config changes, and port operations.",
			"Use nido_vm action=shutdown to request guest poweroff; reserve action=stop for explicit forced host-process termination.",
			"If a VM reports io-error on Linux or macOS, repair host storage then use nido_vm action=resume to continue the same guest.",
			"Use nido_vm snapshot_* only on stopped VMs. Snapshots are disk-only, not guest-memory checkpoints.",
			"Use nido_vm action=reclaim only on stopped VMs to release host blocks; it reports eligible space and required scratch before rewriting and refuses unsupported snapshot or backing layouts.",
			"Use nido_template for template lifecycle.",
			"Use nido_image for catalog and cache operations.",
			"Use nido_blueprint for blueprint list, inspection, and image builds.",
			"Use nido_system for system operations: doctor, version, update_check, update, config_get, config_set, accel_list, register, completion, build_image, and guarded uninstall.",
			"Use nido_system update, config_set, and uninstall only when the user explicitly asked for those mutations.",
			"Every high-power tool requires an action field.",
			"Use nido_events subscribe for opt-in core resource changes, mute/unmute to suppress and resume, and unsubscribe when finished. No notifications are sent by default.",
		},
		"examples": []map[string]interface{}{
			{
				"goal": "List VMs cheaply",
				"call": map[string]interface{}{
					"method": "resources/read",
					"params": map[string]interface{}{"uri": events.Fleet},
				},
			},
			{
				"goal": "Inspect one VM",
				"call": map[string]interface{}{
					"method": "resources/read",
					"params": map[string]interface{}{"uri": "nido://vm/agent-01"},
				},
			},
			{
				"goal": "Create a VM from an image",
				"call": map[string]interface{}{
					"method": "tools/call",
					"params": map[string]interface{}{
						"name": "nido_vm",
						"arguments": map[string]interface{}{
							"action": "create",
							"name":   "agent-01",
							"image":  "ubuntu:24.04",
						},
					},
				},
			},
			{
				"goal": "Refresh catalog",
				"call": map[string]interface{}{
					"method": "tools/call",
					"params": map[string]interface{}{
						"name":      "nido_image",
						"arguments": map[string]interface{}{"action": "refresh_catalog"},
					},
				},
			},
			{
				"goal": "Build a Windows blueprint image",
				"call": map[string]interface{}{
					"method": "tools/call",
					"params": map[string]interface{}{
						"name":      "nido_blueprint",
						"arguments": map[string]interface{}{"action": "build", "name": "windows"},
					},
				},
			},
		},
		"tools":              ToolsCatalog(),
		"resources":          ResourcesCatalog(),
		"resource_templates": ResourceTemplatesCatalog(),
		"prompts":            PromptsCatalog(),
	}
}

// Serve starts the MCP server loop, reading JSON-RPC requests from stdin
// and writing responses to stdout. Runs until EOF or a fatal error.
func (s *Server) Serve() {
	s.ServeIO(context.Background(), os.Stdin, os.Stdout)
}

// ServeIO owns protocol output and its event worker until EOF/cancellation.
// The caller owns the input and must unblock its reader on cancellation.
func (s *Server) ServeIO(ctx context.Context, input io.Reader, output io.Writer) {
	ctx, cancel := context.WithCancel(ctx)
	s.output = output
	done := make(chan struct{})
	go s.runEvents(ctx, done)
	defer func() { cancel(); <-done }()
	decoder := json.NewDecoder(input)
	for {
		var req JSONRPCRequest
		if err := decoder.Decode(&req); err != nil {
			if err == io.EOF {
				break
			}
			s.sendError(nil, -32700, "Parse error")
			continue
		}
		s.handleRequest(req)
	}
}

func (s *Server) handleRequest(req JSONRPCRequest) {
	if s.ConfigFile != "" && req.ID != nil {
		s.eventMu.Lock()
		dirty := s.configDirty
		s.configDirty = false
		s.eventMu.Unlock()
		if dirty {
			if err := s.Provider.ReloadConfig(s.ConfigFile); err != nil {
				s.eventMu.Lock()
				s.configDirty = true
				s.eventMu.Unlock()
				s.sendError(req.ID, -32603, "Cannot reload Nido configuration")
				return
			}
		}
	}
	switch req.Method {
	case "initialize":
		s.sendResponse(req.ID, map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities": map[string]interface{}{
				"tools":     map[string]interface{}{},
				"resources": map[string]interface{}{"subscribe": true},
				"prompts":   map[string]interface{}{},
			},
			"serverInfo": map[string]string{
				"name":    "nido-local-vm-manager",
				"version": build.Version,
			},
		})
	case "notifications/initialized":
		s.eventMu.Lock()
		s.initialized = true
		s.eventMu.Unlock()
		return
	case "resources/subscribe", "resources/unsubscribe":
		s.handleSubscription(req)
	case "tools/list":
		s.sendResponse(req.ID, map[string]interface{}{"tools": ToolsCatalog()})
	case "tools/call":
		s.handleToolsCall(req)
	case "resources/list":
		s.sendResponse(req.ID, map[string]interface{}{"resources": ResourcesCatalog()})
	case "resources/templates/list":
		s.sendResponse(req.ID, map[string]interface{}{"resourceTemplates": ResourceTemplatesCatalog()})
	case "resources/read":
		s.handleResourceRead(req)
	case "prompts/list":
		s.sendResponse(req.ID, map[string]interface{}{"prompts": PromptsCatalog()})
	case "prompts/get":
		s.handlePromptGet(req)
	default:
		s.sendError(req.ID, -32601, "Method not found")
	}
}

func (s *Server) handleToolsCall(req JSONRPCRequest) {
	var params CallParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.sendError(req.ID, -32602, "Invalid params")
		return
	}

	var (
		payload interface{}
		err     error
	)

	switch params.Name {
	case "nido_events":
		payload, err = s.callEventsTool(params.Arguments)
	case "nido_vm":
		payload, err = s.callVMTool(params.Arguments)
	case "nido_template":
		payload, err = s.callTemplateTool(params.Arguments)
	case "nido_image":
		payload, err = s.callImageTool(params.Arguments)
	case "nido_blueprint":
		payload, err = s.callBlueprintTool(params.Arguments)
	case "nido_system":
		payload, err = s.callSystemTool(params.Arguments)
	default:
		s.sendError(req.ID, -32601, "Tool not found")
		return
	}

	if err != nil {
		s.sendResponse(req.ID, map[string]interface{}{
			"content": []map[string]interface{}{{
				"type": "text",
				"text": jsonText(map[string]interface{}{
					"ok":    false,
					"error": err.Error(),
				}),
			}},
			"isError": true,
		})
		return
	}

	s.sendResponse(req.ID, map[string]interface{}{
		"content": []map[string]interface{}{{
			"type": "text",
			"text": jsonText(payload),
		}},
	})
}

func (s *Server) callVMTool(raw json.RawMessage) (interface{}, error) {
	var args struct {
		Arch           string   `json:"arch"`
		Action         string   `json:"action"`
		Name           string   `json:"name"`
		SnapshotName   string   `json:"snapshot_name"`
		ScratchDir     string   `json:"scratch_dir"`
		Template       string   `json:"template"`
		Image          string   `json:"image"`
		UserData       string   `json:"user_data"`
		Gui            bool     `json:"gui"`
		Cmdline        string   `json:"cmdline"`
		MemoryMB       int      `json:"memory_mb"`
		VCPUs          int      `json:"vcpus"`
		Ports          []string `json:"ports"`
		RawQemuArgs    []string `json:"raw_qemu_args"`
		Accelerators   []string `json:"accelerators"`
		Mapping        string   `json:"mapping"`
		GuestPort      int      `json:"guest_port"`
		Protocol       string   `json:"protocol"`
		SSHPort        *int     `json:"ssh_port"`
		VNCPort        *int     `json:"vnc_port"`
		SSHUser        *string  `json:"ssh_user"`
		Web            bool     `json:"web"`
		FTP            bool     `json:"ftp"`
		TimeoutSeconds int      `json:"timeout_seconds"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}

	switch args.Action {
	case "list":
		vms, err := s.Provider.List()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "list", "vms": vms}, nil
	case "info":
		info, err := s.Provider.Info(args.Name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "info", "vm": info}, nil
	case "create":
		opts := provider.VMOptions{
			Arch:         args.Arch,
			Gui:          args.Gui,
			Cmdline:      args.Cmdline,
			MemoryMB:     args.MemoryMB,
			VCPUs:        args.VCPUs,
			RawQemuArgs:  args.RawQemuArgs,
			Accelerators: args.Accelerators,
		}
		for _, ps := range args.Ports {
			pf, err := parsePortString(ps)
			if err != nil {
				return nil, err
			}
			opts.Forwarding = append(opts.Forwarding, pf)
		}
		if args.Web {
			opts.Forwarding = append(opts.Forwarding,
				provider.PortForward{Label: "HTTP", GuestPort: 80, Protocol: "tcp"},
				provider.PortForward{Label: "HTTPS", GuestPort: 443, Protocol: "tcp"},
			)
		}
		if args.FTP {
			opts.Forwarding = append(opts.Forwarding, provider.PortForward{Label: "FTP", GuestPort: 21, Protocol: "tcp"})
		}
		if args.UserData != "" {
			tmpDir, _ := os.MkdirTemp("", "nido-mcp-*")
			tmpFile := filepath.Join(tmpDir, "user-data")
			if err := os.WriteFile(tmpFile, []byte(args.UserData), 0o644); err != nil {
				return nil, err
			}
			opts.UserDataPath = tmpFile
			defer os.RemoveAll(tmpDir)
		}
		source := chooseSource(args.Image, args.Template)
		if args.Image != "" {
			resolved, err := s.resolveCreateImage(args.Image, args.Arch)
			if err != nil {
				return nil, err
			}
			opts.DiskPath = resolved.DiskPath
			if opts.SSHUser == "" {
				opts.SSHUser = resolved.SSHUser
			}
			if opts.SSHPassword == "" {
				opts.SSHPassword = resolved.SSHPassword
			}
			if opts.Cmdline == "" {
				opts.Cmdline = resolved.Cmdline
			}
			opts.SeedFiles = resolved.SeedFiles
			source = resolved.Source
		} else if args.Template != "" {
			opts.DiskPath = args.Template
		}
		if err := s.Provider.Spawn(args.Name, opts); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "create", "name": args.Name, "source": source, "status": "created"}, nil
	case "start":
		if err := s.Provider.Start(args.Name, provider.VMOptions{Arch: args.Arch, Gui: args.Gui, Cmdline: args.Cmdline}); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "start", "name": args.Name, "status": "started"}, nil
	case "stop":
		if err := s.Provider.Stop(args.Name); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "stop", "name": args.Name, "status": "stopped"}, nil
	case "resume":
		if err := s.Provider.Resume(context.Background(), args.Name); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "resume", "name": args.Name, "status": provider.VMRunning}, nil
	case "shutdown":
		if args.Name == "" {
			return nil, fmt.Errorf("name is required for action=shutdown")
		}
		timeout := provider.DefaultShutdownTimeout
		if args.TimeoutSeconds < 0 || time.Duration(args.TimeoutSeconds)*time.Second > provider.MaxShutdownTimeout {
			return nil, fmt.Errorf("timeout_seconds must be between 1 and %d", int(provider.MaxShutdownTimeout/time.Second))
		}
		if args.TimeoutSeconds > 0 {
			timeout = time.Duration(args.TimeoutSeconds) * time.Second
		}
		result, err := s.Provider.Shutdown(context.Background(), args.Name, timeout)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "shutdown", "name": args.Name, "status": "stopped", "shutdown": result}, nil
	case "snapshot_create":
		if args.Name == "" || args.SnapshotName == "" {
			return nil, fmt.Errorf("name and snapshot_name are required for action=snapshot_create")
		}
		result, err := s.Provider.SnapshotCreate(context.Background(), args.Name, args.SnapshotName)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "snapshot_create", "name": args.Name, "snapshot": result}, nil
	case "snapshot_list":
		if args.Name == "" {
			return nil, fmt.Errorf("name is required for action=snapshot_list")
		}
		snapshots, err := s.Provider.SnapshotList(context.Background(), args.Name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "snapshot_list", "name": args.Name, "snapshots": snapshots}, nil
	case "snapshot_restore":
		if args.Name == "" || args.SnapshotName == "" {
			return nil, fmt.Errorf("name and snapshot_name are required for action=snapshot_restore")
		}
		if err := s.Provider.SnapshotRestore(context.Background(), args.Name, args.SnapshotName); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "snapshot_restore", "name": args.Name, "snapshot_name": args.SnapshotName, "status": "restored"}, nil
	case "snapshot_delete":
		if args.Name == "" || args.SnapshotName == "" {
			return nil, fmt.Errorf("name and snapshot_name are required for action=snapshot_delete")
		}
		if err := s.Provider.SnapshotDelete(context.Background(), args.Name, args.SnapshotName); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "snapshot_delete", "name": args.Name, "snapshot_name": args.SnapshotName, "status": "deleted"}, nil
	case "delete":
		if err := s.Provider.Delete(args.Name); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "delete", "name": args.Name, "status": "deleted"}, nil
	case "ssh":
		cmd, err := s.Provider.SSHArgs(args.Name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "ssh", "name": args.Name, "command": sysutil.ShellCommand(cmd), "argv": cmd}, nil
	case "prune":
		count, err := s.Provider.Prune()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "prune", "removed_count": count}, nil
	case "reclaim":
		if args.Name == "" {
			return nil, fmt.Errorf("name is required for action=reclaim")
		}
		result, err := s.Provider.Reclaim(context.Background(), args.Name, provider.ReclaimOptions{ScratchDir: args.ScratchDir})
		if err != nil {
			return nil, err
		}
		status := "unchanged"
		if result.Rewritten {
			status = "reclaimed"
		}
		return map[string]interface{}{"action": "reclaim", "name": args.Name, "status": status, "reclaim": result}, nil
	case "config_update":
		if fieldPresent(raw, "raw_qemu_args") && args.RawQemuArgs == nil {
			return nil, fmt.Errorf("raw_qemu_args must be an array; use [] to clear")
		}
		updates := provider.VMConfigUpdates{
			MemoryMB:     intPtrIfPresent(args.MemoryMB, raw, "memory_mb"),
			VCPUs:        intPtrIfPresent(args.VCPUs, raw, "vcpus"),
			SSHPort:      args.SSHPort,
			VNCPort:      args.VNCPort,
			Gui:          boolPtr(args.Gui, raw, "gui"),
			SSHUser:      args.SSHUser,
			Cmdline:      stringPtrIfPresent(args.Cmdline, raw, "cmdline"),
			RawQemuArgs:  slicePtrIfPresent(args.RawQemuArgs, raw, "raw_qemu_args"),
			Accelerators: slicePtrIfPresent(args.Accelerators, raw, "accelerators"),
		}
		if fieldPresent(raw, "ports") {
			var fwd []provider.PortForward
			for _, p := range args.Ports {
				pf, err := provider.ParsePortForward(p)
				if err != nil {
					return nil, fmt.Errorf("invalid port: %w", err)
				}
				fwd = append(fwd, pf)
			}
			updates.Forwarding = &fwd
		}
		if err := s.Provider.UpdateConfig(args.Name, updates); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "config_update", "name": args.Name, "status": "updated"}, nil
	case "port_forward":
		pf, err := parsePortString(args.Mapping)
		if err != nil {
			return nil, err
		}
		res, err := s.Provider.PortForward(args.Name, pf)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "port_forward", "name": args.Name, "forward": res}, nil
	case "port_unforward":
		if err := s.Provider.PortUnforward(args.Name, args.GuestPort, args.Protocol); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "port_unforward", "name": args.Name, "guest_port": args.GuestPort, "protocol": args.Protocol}, nil
	case "port_list":
		list, err := s.Provider.PortList(args.Name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "port_list", "name": args.Name, "forwarding": list}, nil
	case "wait":
		if args.Name == "" {
			return nil, fmt.Errorf("name is required for action=wait")
		}
		const (
			defaultWait = 60 * time.Second
			maxWait     = 5 * time.Minute
		)
		timeout := defaultWait
		if args.TimeoutSeconds < 0 || time.Duration(args.TimeoutSeconds)*time.Second > maxWait {
			return nil, fmt.Errorf("timeout_seconds must be between 1 and %d", int(maxWait/time.Second))
		}
		if args.TimeoutSeconds > 0 {
			timeout = time.Duration(args.TimeoutSeconds) * time.Second
		}
		readiness, err := s.Provider.WaitReady(context.Background(), args.Name, timeout)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "wait", "name": args.Name, "ready": readiness.Ready, "readiness": readiness}, nil
	default:
		return nil, fmt.Errorf("unsupported nido_vm action %q", args.Action)
	}
}

func (s *Server) callTemplateTool(raw json.RawMessage) (interface{}, error) {
	var args struct {
		Action       string `json:"action"`
		VMName       string `json:"vm_name"`
		TemplateName string `json:"template_name"`
		Name         string `json:"name"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	switch args.Action {
	case "list":
		tpls, err := s.Provider.ListTemplates()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "list", "templates": tpls}, nil
	case "create":
		path, err := s.Provider.CreateTemplate(args.VMName, args.TemplateName)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "create", "vm_name": args.VMName, "template_name": args.TemplateName, "path": path}, nil
	case "delete":
		if err := s.Provider.DeleteTemplate(args.Name, false); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "delete", "name": args.Name, "status": "deleted"}, nil
	default:
		return nil, fmt.Errorf("unsupported nido_template action %q", args.Action)
	}
}

func (s *Server) callImageTool(raw json.RawMessage) (interface{}, error) {
	var args struct {
		Arch       string `json:"arch"`
		Action     string `json:"action"`
		Image      string `json:"image"`
		UnusedOnly bool   `json:"unused_only"`
	}
	args.UnusedOnly = true
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}

	switch args.Action {
	case "list":
		summaries, err := s.imageCatalogSummary()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "list", "images": summaries}, nil
	case "info":
		detail, err := s.imageDetail(args.Image, args.Arch)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "info", "image": detail}, nil
	case "pull":
		if _, err := s.resolveImagePath(args.Image, args.Arch); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "pull", "image": args.Image, "status": "ready"}, nil
	case "remove":
		name, ver := splitImageTag(args.Image)
		if ver == "" {
			ver = "latest"
		}
		if err := s.Provider.CacheRemove(name, ver, args.Arch); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "remove", "image": fmt.Sprintf("%s:%s", name, ver), "status": "removed"}, nil
	case "refresh_catalog":
		_, err := image.RefreshCatalog(s.imageDir(), s.Provider.EventPublisher())
		if err != nil {
			return nil, err
		}
		summaries, err := s.imageCatalogSummary()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "refresh_catalog", "image_count": len(summaries)}, nil
	case "cache_list":
		catalog, err := s.loadCatalog(image.DefaultCacheTTL)
		if err != nil {
			return nil, err
		}
		cached, err := catalog.GetCachedImages(s.imageDir())
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "cache_list", "entries": cached}, nil
	case "cache_info":
		catalog, err := s.loadCatalog(image.DefaultCacheTTL)
		if err != nil {
			return nil, err
		}
		stats, err := catalog.GetCacheStats(s.imageDir())
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "cache_info", "stats": stats}, nil
	case "cache_remove":
		name, ver := splitImageTag(args.Image)
		if ver == "" {
			ver = "latest"
		}
		if err := s.Provider.CacheRemove(name, ver, args.Arch); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "cache_remove", "image": fmt.Sprintf("%s:%s", name, ver), "status": "removed"}, nil
	case "cache_prune":
		removed, reclaimed, err := s.Provider.CachePrune(args.UnusedOnly)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "cache_prune", "removed_count": removed, "reclaimed_bytes": reclaimed}, nil
	default:
		return nil, fmt.Errorf("unsupported nido_image action %q", args.Action)
	}
}

func (s *Server) callBlueprintTool(raw json.RawMessage) (interface{}, error) {
	var args struct {
		Action        string `json:"action"`
		Name          string `json:"name"`
		BlueprintName string `json:"blueprint_name"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	name := args.Name
	if name == "" {
		name = args.BlueprintName
	}

	switch args.Action {
	case "list":
		blueprints, err := s.blueprintCatalog()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "list", "blueprints": blueprints}, nil
	case "info":
		info, err := s.blueprintInfo(name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "info", "blueprint": info}, nil
	case "build":
		info, status, err := s.buildBlueprint(name)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "build", "blueprint": info, "status": status}, nil
	default:
		return nil, fmt.Errorf("unsupported nido_blueprint action %q", args.Action)
	}
}

func (s *Server) callSystemTool(raw json.RawMessage) (interface{}, error) {
	var args struct {
		Action        string `json:"action"`
		BlueprintName string `json:"blueprint_name"`
		Key           string `json:"key"`
		Value         string `json:"value"`
		Shell         string `json:"shell"`
		Force         bool   `json:"force"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}

	switch args.Action {
	case "migrate":
		count, err := s.Provider.MigrateArchitecture()
		return map[string]interface{}{"converted": count}, err

	case "doctor":
		return map[string]interface{}{"action": "doctor", "reports": s.Provider.Doctor()}, nil
	case "version":
		return map[string]interface{}{"action": "version", "version": build.Version, "state": "Evolved", "protocol": "v3.0"}, nil
	case "update_check":
		latest, err := build.GetLatestVersion()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "update_check", "current": build.Version, "latest": latest, "update_available": latest != "" && latest != build.Version}, nil
	case "update":
		out, err := runSelfCommand("update")
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "update", "output": out, "status": "completed"}, nil
	case "config_get":
		return map[string]interface{}{"action": "config_get", "config_path": s.configPath(), "config": s.Provider.GetConfig()}, nil
	case "config_set":
		key := strings.ToUpper(strings.TrimSpace(args.Key))
		if key == "" {
			return nil, fmt.Errorf("config key is required")
		}
		if !supportedConfigKey(key) {
			return nil, fmt.Errorf("invalid config key %q", key)
		}
		if err := config.UpdateConfig(s.configPath(), key, args.Value, s.Provider.EventPublisher()); err != nil {
			return nil, err
		}
		if err := s.Provider.ReloadConfig(s.configPath()); err != nil {
			return nil, err
		}
		cfg := s.Provider.GetConfig()
		return map[string]interface{}{"action": "config_set", "key": key, "value": args.Value, "config_path": s.configPath(), "config": cfg}, nil
	case "accel_list":
		devs, err := s.Provider.ListAccelerators()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "accel_list", "devices": devs}, nil
	case "register":
		return map[string]interface{}{"action": "register", "registration": s.registrationPayload()}, nil
	case "completion":
		out, err := s.shellCompletion(args.Shell)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "completion", "shell": args.Shell, "script": out}, nil
	case "build_image":
		info, status, err := s.buildBlueprint(args.BlueprintName)
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "build_image", "blueprint_name": info.Name, "output_image": info.OutputImage, "output_tag": info.OutputTag, "status": status}, nil
	case "uninstall":
		if !args.Force {
			return nil, fmt.Errorf("uninstall requires force=true")
		}
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if err := lifecycle.Uninstall(s.nidoDir(), exe, s.Provider.EventPublisher()); err != nil {
			return nil, err
		}
		return map[string]interface{}{"action": "uninstall", "status": "uninstalled"}, nil
	default:
		return nil, fmt.Errorf("unsupported nido_system action %q", args.Action)
	}
}

func (s *Server) handleResourceRead(req JSONRPCRequest) {
	var params ResourceReadParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.URI == "" {
		s.sendError(req.ID, -32602, "Invalid params")
		return
	}

	payload, err := s.readResource(params.URI)
	if err != nil {
		s.sendError(req.ID, -32602, err.Error())
		return
	}

	s.sendResponse(req.ID, map[string]interface{}{
		"contents": []map[string]interface{}{{
			"uri":      params.URI,
			"mimeType": "application/json",
			"text":     jsonText(payload),
		}},
	})
}

func (s *Server) readResource(uri string) (interface{}, error) {
	if uri == events.Stream {
		return s.eventStatus(), nil
	}
	switch uri {
	case events.Fleet:
		vms, err := s.Provider.List()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"vms": vms}, nil
	case events.Templates:
		tpls, err := s.Provider.ListTemplates()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"templates": tpls}, nil
	case events.Images:
		summaries, err := s.imageCatalogSummary()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"images": summaries}, nil
	case events.Blueprints:
		blueprints, err := s.blueprintCatalog()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"blueprints": blueprints}, nil
	case events.Cache:
		catalog, err := s.loadCatalog(image.DefaultCacheTTL)
		if err != nil {
			return nil, err
		}
		stats, err := catalog.GetCacheStats(s.imageDir())
		if err != nil {
			return nil, err
		}
		entries, err := catalog.GetCachedImages(s.imageDir())
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"stats": stats, "entries": entries}, nil
	case events.Config:
		return map[string]interface{}{"config_path": s.configPath(), "config": s.Provider.GetConfig()}, nil
	case "nido://system/doctor":
		return map[string]interface{}{"reports": s.Provider.Doctor()}, nil
	case events.VersionResource:
		return map[string]interface{}{"version": build.Version, "state": "Evolved", "protocol": "v3.0"}, nil
	case "nido://system/accelerators":
		devs, err := s.Provider.ListAccelerators()
		if err != nil {
			return nil, err
		}
		return map[string]interface{}{"devices": devs}, nil
	case "nido://system/mcp-registration":
		return s.registrationPayload(), nil
	default:
		if strings.HasPrefix(uri, events.VMResourcePrefix) {
			name, err := events.ParseVMResource(uri)
			if err != nil {
				return nil, err
			}
			vm, err := s.Provider.Info(name)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{"vm": vm}, nil
		}
		if strings.HasPrefix(uri, "nido://image/") {
			parsed, err := url.Parse(uri)
			if err != nil {
				return nil, err
			}
			tag, err := url.PathUnescape(strings.TrimPrefix(parsed.EscapedPath(), "/"))
			if err != nil {
				return nil, err
			}
			detail, err := s.imageDetail(tag, parsed.Query().Get("arch"))
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{"image": detail}, nil
		}
		if strings.HasPrefix(uri, "nido://blueprint/") {
			name, err := url.PathUnescape(strings.TrimPrefix(uri, "nido://blueprint/"))
			if err != nil {
				return nil, err
			}
			info, err := s.blueprintInfo(name)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{"blueprint": info}, nil
		}
		return nil, fmt.Errorf("resource not found")
	}
}

func (s *Server) handlePromptGet(req JSONRPCRequest) {
	var params PromptGetParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		s.sendError(req.ID, -32602, "Invalid params")
		return
	}
	if params.Name != "nido_task_router" {
		s.sendError(req.ID, -32602, "Prompt not found")
		return
	}

	s.sendResponse(req.ID, map[string]interface{}{
		"description": "How to use Nido efficiently over MCP.",
		"messages": []map[string]interface{}{
			{
				"role": "user",
				"content": map[string]interface{}{
					"type": "text",
					"text": "Use resources first for inspection: nido://fleet/vms, nido://vm/{name}, nido://catalog/images, nido://image/{tag}, nido://catalog/blueprints, nido://blueprint/{name}, nido://storage/cache, nido://system/config, nido://system/doctor, nido://system/version, nido://system/accelerators, and nido://system/mcp-registration. Use tools only when you need to mutate state or when your client cannot read resources. Prefer the compact actions on nido_vm, nido_template, nido_image, nido_blueprint, and nido_system instead of planning around many micro-tools. Use nido_events to subscribe, mute or unsubscribe to core resource events. Notifications are opt-in and contain only an invalidated resource URI.",
				},
			},
		},
	})
}

func (s *Server) sendResponse(id interface{}, result interface{}) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	s.writeFrame(resp)
}

func (s *Server) sendError(id interface{}, code int, message string) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &RPCError{
			Code:    code,
			Message: message,
		},
	}
	s.writeFrame(resp)
}

func (s *Server) loadCatalog(ttl time.Duration) (*image.Catalog, error) {
	return image.LoadCatalog(s.imageDir(), ttl)
}

func (s *Server) imageCatalogSummary() ([]map[string]interface{}, error) {
	return s.imageCatalogSummaryWithTTL(image.DefaultCacheTTL)
}

func (s *Server) imageCatalogSummaryWithTTL(ttl time.Duration) ([]map[string]interface{}, error) {
	catalog, err := s.loadCatalog(ttl)
	if err != nil {
		return nil, err
	}

	var summaries []map[string]interface{}
	for _, img := range catalog.Images {
		for _, ver := range img.Versions {
			imgPath := filepath.Join(s.imageDir(), ver.CacheFileName(img.Name))
			_, statErr := os.Stat(imgPath)
			summaries = append(summaries, map[string]interface{}{
				"name":       img.Name,
				"version":    ver.Version,
				"arch":       ver.Arch,
				"registry":   img.Registry,
				"aliases":    ver.Aliases,
				"downloaded": statErr == nil,
			})
		}
	}
	return summaries, nil
}

func (s *Server) imageDetail(tag, arch string) (map[string]interface{}, error) {
	catalog, err := s.loadCatalog(image.DefaultCacheTTL)
	if err != nil {
		return nil, err
	}
	name, ver := splitImageTag(tag)
	_, version, err := catalog.FindImage(name, ver, arch)
	if err != nil {
		return nil, err
	}
	data := map[string]interface{}{
		"name":          name,
		"version":       version.Version,
		"arch":          version.Arch,
		"url":           version.URL,
		"size_bytes":    version.SizeBytes,
		"checksum":      version.Checksum,
		"checksum_type": version.ChecksumType,
		"aliases":       version.Aliases,
	}
	return data, nil
}

func (s *Server) blueprintCatalog() ([]builder.BlueprintInfo, error) {
	cwd, _ := os.Getwd()
	return builder.ListBlueprints(cwd, s.nidoDir(), s.imageDir())
}

func (s *Server) blueprintInfo(name string) (builder.BlueprintInfo, error) {
	cwd, _ := os.Getwd()
	_, info, err := builder.LoadBlueprintRef(cwd, s.nidoDir(), s.imageDir(), name)
	if err != nil {
		return builder.BlueprintInfo{}, err
	}
	return info, nil
}

func (s *Server) buildBlueprint(name string) (builder.BlueprintInfo, string, error) {
	cwd, _ := os.Getwd()
	bp, info, err := builder.LoadBlueprintRef(cwd, s.nidoDir(), s.imageDir(), name)
	if err != nil {
		return builder.BlueprintInfo{}, "", err
	}
	if info.Built {
		return info, "ready", nil
	}
	eng := builder.NewEngine(filepath.Join(s.nidoDir(), "cache"), filepath.Join(s.nidoDir(), "tmp"), s.imageDir(), s.Provider.Virtualization(bp.Arch), builder.WithEvents(s.Provider.EventPublisher()))
	if err := eng.Build(bp); err != nil {
		return builder.BlueprintInfo{}, "", err
	}
	info = builder.NewBlueprintInfo(info.Path, info.Source, s.imageDir(), bp)
	return info, "built", nil
}

type createImageResolution struct {
	DiskPath    string
	SSHUser     string
	SSHPassword string
	SeedFiles   map[string]string
	Cmdline     string
	Source      string
}

func (s *Server) resolveCreateImage(tag, arch string) (createImageResolution, error) {
	imageDir := s.imageDir()
	localPath := filepath.Join(imageDir, tag+".qcow2")
	if _, err := os.Stat(localPath); err == nil {
		res := createImageResolution{DiskPath: localPath, Source: "image " + tag}
		s.applyBlueprintMetadata(tag, &res)
		return res, nil
	}
	localPath = filepath.Join(imageDir, tag)
	if _, err := os.Stat(localPath); err == nil {
		res := createImageResolution{DiskPath: localPath, Source: "image " + tag}
		s.applyBlueprintMetadata(tag, &res)
		return res, nil
	}

	catalog, err := s.loadCatalog(image.DefaultCacheTTL)
	if err != nil {
		return createImageResolution{}, err
	}
	name, verRef := splitImageTag(tag)
	img, ver, err := catalog.FindImage(name, verRef, arch)
	if err != nil {
		return createImageResolution{}, err
	}

	imgPath := filepath.Join(imageDir, ver.CacheFileName(img.Name))
	if _, err := os.Stat(imgPath); os.IsNotExist(err) {
		downloader := image.NewTransfer(image.TransferOptions{Events: s.Provider.EventPublisher(), OnProgress: nil})
		if err := downloader.Prepare(*ver, imgPath); err != nil {
			return createImageResolution{}, err
		}
	} else if err != nil {
		return createImageResolution{}, err
	}

	res := createImageResolution{
		DiskPath: imgPath,
		SSHUser:  img.SSHUser,
		Cmdline:  ver.Cmdline,
		Source:   "image " + tag,
	}
	if ver.SSHPassword != "" {
		res.SSHPassword = ver.SSHPassword
	} else {
		res.SSHPassword = img.SSHPassword
	}
	return res, nil
}

func (s *Server) applyBlueprintMetadata(imageTag string, res *createImageResolution) {
	cwd, _ := os.Getwd()
	metadata, ok, err := builder.ResolveBlueprintImageMetadata(cwd, s.nidoDir(), s.imageDir(), imageTag)
	if err != nil || !ok {
		return
	}
	if res.SSHUser == "" {
		res.SSHUser = metadata.SSHUser
	}
	if res.SSHPassword == "" {
		res.SSHPassword = metadata.SSHPassword
	}
	res.SeedFiles = metadata.SeedFiles
}

func (s *Server) resolveImagePath(tag, arch string) (string, error) {
	catalog, err := s.loadCatalog(image.DefaultCacheTTL)
	if err != nil {
		return "", err
	}
	name, ver := splitImageTag(tag)
	img, version, err := catalog.FindImage(name, ver, arch)
	if err != nil {
		return "", err
	}

	imgPath := filepath.Join(s.imageDir(), version.CacheFileName(img.Name))
	if _, err := os.Stat(imgPath); err == nil {
		return imgPath, nil
	}

	downloader := image.NewTransfer(image.TransferOptions{Events: s.Provider.EventPublisher(), OnProgress: nil})
	if err := downloader.Prepare(*version, imgPath); err != nil {
		return "", err
	}
	return imgPath, nil
}

func (s *Server) configPath() string {
	if s.ConfigFile != "" {
		return s.ConfigFile
	}
	return filepath.Join(s.nidoDir(), "config.env")
}

func (s *Server) registrationPayload() map[string]interface{} {
	exe, _ := os.Executable()
	return map[string]interface{}{
		"mcpServers": map[string]interface{}{
			"nido-local-vm-manager": map[string]interface{}{
				"command": exe,
				"args":    []string{"mcp"},
			},
		},
	}
}

func (s *Server) shellCompletion(shell string) (string, error) {
	switch shell {
	case "bash", "zsh", "fish", "powershell":
	default:
		return "", fmt.Errorf("unsupported shell %q", shell)
	}
	return runSelfCommand("completion", shell)
}

func runSelfCommand(args ...string) (string, error) {
	out, err := sysutil.RunSelf(args...)
	if err != nil {
		text := strings.TrimSpace(string(out))
		if text != "" {
			return text, fmt.Errorf("%s: %w", text, err)
		}
		return "", err
	}
	return string(out), nil
}

func supportedConfigKey(key string) bool {
	for _, candidate := range config.SupportedGlobalConfigKeys() {
		if key == candidate {
			return true
		}
	}
	return false
}

func jsonText(v interface{}) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func chooseSource(imageTag, template string) string {
	if imageTag != "" {
		return "image"
	}
	if template != "" {
		return "template"
	}
	return "default"
}

func splitImageTag(tag string) (string, string) {
	if strings.Contains(tag, ":") {
		parts := strings.SplitN(tag, ":", 2)
		return parts[0], parts[1]
	}
	return tag, ""
}

func fieldPresent(raw json.RawMessage, field string) bool {
	var args map[string]json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return false
	}
	_, ok := args[field]
	return ok
}

func intPtrIfPresent(v int, raw json.RawMessage, field string) *int {
	if !fieldPresent(raw, field) {
		return nil
	}
	return &v
}

func boolPtr(v bool, raw json.RawMessage, field string) *bool {
	if !fieldPresent(raw, field) {
		return nil
	}
	return &v
}

func stringPtrIfPresent(v string, raw json.RawMessage, field string) *string {
	if !fieldPresent(raw, field) {
		return nil
	}
	return &v
}

func slicePtrIfPresent(v []string, raw json.RawMessage, field string) *[]string {
	if !fieldPresent(raw, field) {
		return nil
	}
	return &v
}

// parsePortString is a helper for MCP to reuse parsing logic.
func parsePortString(val string) (provider.PortForward, error) {
	return provider.ParsePortForward(val)
}

func (s *Server) imageDir() string {
	cfg := s.Provider.GetConfig()
	if cfg.ImageDir != "" {
		return cfg.ImageDir
	}
	return filepath.Join(sysutil.NidoHome(), "images")
}

func (s *Server) nidoDir() string {
	return sysutil.NidoHome()
}

func (s *Server) writeFrame(frame interface{}) {
	s.outputMu.Lock()
	defer s.outputMu.Unlock()
	s.encodeFrame(frame)
}

func (s *Server) encodeFrame(frame interface{}) error {
	out := s.output
	if out == nil {
		out = os.Stdout
	}
	if deadline, ok := out.(interface{ SetWriteDeadline(time.Time) error }); ok {
		_ = deadline.SetWriteDeadline(time.Now().Add(events.IOTimeout))
		defer deadline.SetWriteDeadline(time.Time{})
	}
	return json.NewEncoder(out).Encode(frame)
}
