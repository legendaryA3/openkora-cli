package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/legendaryA3/openkora-cli/pkg/okp"
)

type ScaffoldOptions struct {
	ID          string
	Name        string
	Description string
	Template    string // full-stack | ui-only | backend-worker
	Framework   string // react | vue | angular
	MenuTarget  string // sidebar.root | sidebar.inventory | sidebar.diagnostics | sidebar.admin | none
	ExtraSlots  []string
	Capability  string
	Subscribe   string
	Permissions []string
	OutDir      string
	SDKVersion  string
}

var nonAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func toSlug(id string) string {
	parts := strings.Split(id, ".")
	base := parts[len(parts)-1]
	base = strings.ToLower(nonAlphaNum.ReplaceAllString(base, "-"))
	base = strings.Trim(base, "-")
	if base == "" {
		return "plugin"
	}
	return base
}

func toCamel(id string) string {
	words := nonAlphaNum.Split(id, -1)
	var b strings.Builder
	for i, w := range words {
		if w == "" {
			continue
		}
		if i == 0 {
			b.WriteString(strings.ToLower(w))
		} else {
			b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
		}
	}
	if b.Len() == 0 {
		return "openkoraPlugin"
	}
	return b.String()
}

func toTitle(slug string) string {
	words := strings.Split(slug, "-")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func ScaffoldPlugin(opts ScaffoldOptions) ([]string, error) {
	if strings.TrimSpace(opts.ID) == "" {
		return nil, fmt.Errorf("plugin id is required (e.g. acme.pharmacy)")
	}
	slug := toSlug(opts.ID)
	remoteName := toCamel(opts.ID)
	if opts.Name == "" {
		opts.Name = toTitle(slug)
	}
	if opts.Description == "" {
		opts.Description = fmt.Sprintf("OpenKora %s plugin (%s).", opts.Template, opts.Name)
	}
	if opts.Template == "" {
		opts.Template = "full-stack"
	}
	switch opts.Template {
	case "full-stack", "ui-only", "backend-worker":
	default:
		return nil, fmt.Errorf("invalid template %q (expected full-stack, ui-only, or backend-worker)", opts.Template)
	}
	if opts.Framework == "" {
		opts.Framework = "react"
	}
	opts.Framework = strings.ToLower(opts.Framework)
	switch opts.Framework {
	case "react", "vue", "angular":
	default:
		return nil, fmt.Errorf("invalid framework %q (expected react, vue, or angular)", opts.Framework)
	}
	if opts.OutDir == "" {
		opts.OutDir = slug
	}
	if opts.SDKVersion == "" {
		if isInsidePnpmWorkspace(opts.OutDir) {
			opts.SDKVersion = "workspace:*"
		} else {
			opts.SDKVersion = "^0.1.0"
		}
	}

	hasUI := opts.Template == "full-stack" || opts.Template == "ui-only"
	hasBackend := opts.Template == "full-stack" || opts.Template == "backend-worker"

	if len(opts.Permissions) == 0 {
		opts.Permissions = []string{slug + ":read", slug + ":write"}
	}
	if hasBackend && opts.Capability == "" {
		opts.Capability = slug + ".execute"
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return nil, err
	}

	var written []string
	writeFile := func(relPath, content string) error {
		full := filepath.Join(opts.OutDir, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
		written = append(written, relPath)
		return nil
	}

	// Build plugin.json manifest
	manifest := okp.Manifest{
		ID:          opts.ID,
		Name:        opts.Name,
		Version:     "1.0.0",
		Description: opts.Description,
		Requires: okp.PluginRequires{
			Core:         ">=1.0.0",
			Plugins:      map[string]string{},
			Capabilities: []string{},
			Permissions:  opts.Permissions,
		},
		Provides: okp.PluginProvides{
			Capabilities: []string{},
			Events:       []string{},
			UISlots:      []okp.UISlotDecl{},
		},
	}

	if hasBackend {
		manifest.Provides.Capabilities = []string{opts.Capability}
		manifest.Provides.Events = []string{slug + ".completed"}
		manifest.BackendWasm = fmt.Sprintf("dist/%s.wasm", slug)
		if opts.Subscribe != "" {
			manifest.Subscribes = []okp.EventSubscriptionDecl{
				{Topic: opts.Subscribe, Handler: opts.Capability},
			}
		} else {
			manifest.Subscribes = []okp.EventSubscriptionDecl{
				{Topic: slug + ".requested", Handler: opts.Capability},
			}
		}
	}

	exposes := make(map[string]string)
	pageSlot := "page." + slug + ".main"
	ext := ".tsx"
	if opts.Framework == "vue" || opts.Framework == "angular" {
		ext = ".ts"
	}

	if hasUI {
		manifest.FrontendRemote = "dist/frontend/remoteEntry.js"
		if opts.MenuTarget != "" && opts.MenuTarget != "none" {
			manifest.Provides.UISlots = append(manifest.Provides.UISlots,
				okp.UISlotDecl{
					Slot:        "shell.bootstrap",
					RemoteName:  remoteName,
					ExposedPath: "./ShellBootstrap",
					Title:       opts.Name + " Bootstrap",
				},
				okp.UISlotDecl{
					Slot:        pageSlot,
					RemoteName:  remoteName,
					ExposedPath: "./PluginPage",
					Title:       opts.Name,
				},
			)
			exposes["./ShellBootstrap"] = "./src/ShellBootstrap" + ext
			exposes["./PluginPage"] = "./src/PluginPage" + ext
		}
		for _, slot := range opts.ExtraSlots {
			s := strings.TrimSpace(slot)
			if s == "" {
				continue
			}
			manifest.Provides.UISlots = append(manifest.Provides.UISlots, okp.UISlotDecl{
				Slot:        s,
				RemoteName:  remoteName,
				ExposedPath: "./SlotWidget",
				Title:       opts.Name,
			})
			exposes["./SlotWidget"] = "./src/SlotWidget" + ext
		}
		// Ensure at least one widget is exposed for UI plugins
		if len(exposes) == 0 {
			manifest.Provides.UISlots = append(manifest.Provides.UISlots, okp.UISlotDecl{
				Slot:        "dashboard.widgets",
				RemoteName:  remoteName,
				ExposedPath: "./SlotWidget",
				Title:       opts.Name,
			})
			exposes["./SlotWidget"] = "./src/SlotWidget" + ext
		}
	}

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeFile("plugin.json", string(manifestBytes)+"\n"); err != nil {
		return nil, err
	}

	// Frontend files (React, Vue 3, or Angular)
	if hasUI {
		if opts.Framework == "vue" {
			if err := scaffoldVueFrontend(writeFile, opts, slug, remoteName, pageSlot, exposes); err != nil {
				return nil, err
			}
		} else if opts.Framework == "angular" {
			if err := scaffoldAngularFrontend(writeFile, opts, slug, remoteName, pageSlot, exposes); err != nil {
				return nil, err
			}
		} else {
			if err := scaffoldReactFrontend(writeFile, opts, slug, remoteName, pageSlot, exposes); err != nil {
				return nil, err
			}
		}
	}

	// Backend Go Wasm files
	if hasBackend {
		goMod := fmt.Sprintf("module github.com/openkora/plugins/%s\n\ngo 1.22\n", slug)
		if err := writeFile("backend/go.mod", goMod); err != nil {
			return nil, err
		}

		mainGo := fmt.Sprintf(`package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unsafe"
)

//go:wasmimport openkora host_emit_event
func hostEmitEvent(topicPtr, topicLen, payloadPtr, payloadLen uint32) int32

//go:wasmimport openkora host_log_audit
func hostLogAudit(actionPtr, actionLen, resTypePtr, resTypeLen, resIDPtr, resIDLen, metaPtr, metaLen uint32) int32

func strPtrLen(s string) (uint32, uint32) {
	if len(s) == 0 {
		return 0, 0
	}
	b := []byte(s)
	return uint32(uintptr(unsafe.Pointer(&b[0]))), uint32(len(b))
}

type EventEnvelope struct {
	Topic   string          `+"`json:\"topic\"`"+`
	Payload json.RawMessage `+"`json:\"payload\"`"+`
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read stdin: %%v\n", err)
		os.Exit(1)
	}

	payload := raw
	var env EventEnvelope
	if err := json.Unmarshal(raw, &env); err == nil && env.Topic != "" && len(env.Payload) > 0 {
		payload = env.Payload
	}

	out := map[string]any{
		"plugin_id":   %q,
		"facility_id": os.Getenv("OPENKORA_FACILITY_ID"),
		"status":      "ok",
		"received":    json.RawMessage(payload),
	}
	outBytes, _ := json.Marshal(out)

	tPtr, tLen := strPtrLen("%s.completed")
	pPtr, pLen := strPtrLen(string(outBytes))
	hostEmitEvent(tPtr, tLen, pPtr, pLen)

	aPtr, aLen := strPtrLen("%s.completed")
	rtPtr, rtLen := strPtrLen("%s")
	ridPtr, ridLen := strPtrLen(os.Getenv("OPENKORA_FACILITY_ID"))
	hostLogAudit(aPtr, aLen, rtPtr, rtLen, ridPtr, ridLen, pPtr, pLen)

	_, _ = os.Stdout.Write(outBytes)
}
`, opts.ID, slug, slug, slug)
		if err := writeFile("backend/main.go", mainGo); err != nil {
			return nil, err
		}
	}

	readme := fmt.Sprintf(`# %s (`+"`%s`"+`)

%s

## Build & Package (`+"`.okp`"+`)

`+"```bash"+`
# 1. Install frontend dependencies (if UI plugin)
pnpm install # or npm install

# 2. Build Wasm backend + Module Federation frontend
openkora plugin build .

# 3. Package into a verified .okp archive
openkora plugin pack .

# 4. Verify SHA-256 checksums & manifest
openkora plugin verify dist/%s-1.0.0.okp
`+"```"+`

Upload `+"`dist/%s-1.0.0.okp`"+` in **Administration → Plugin Manager**.
`, opts.Name, opts.ID, opts.Description, opts.ID, opts.ID)
	if err := writeFile("README.md", readme); err != nil {
		return nil, err
	}

	return written, nil
}

func isInsidePnpmWorkspace(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	cur := abs
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(cur, "pnpm-workspace.yaml")); err == nil {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return false
}
