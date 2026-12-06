package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/legendaryA3/openkora-cli/pkg/okp"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "plugin":
		if len(os.Args) < 3 {
			printPluginUsage()
			os.Exit(2)
		}
		if err := runPluginCmd(os.Args[2], os.Args[3:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Println(`OpenKora CLI — Plugin Scaffolding, Build & Packaging Tool

Usage:
  openkora plugin <command> [flags]

Commands:
  plugin init    Scaffold a new OpenKora plugin project from an archetype
  plugin build   Build a plugin's Go Wasm backend and/or Module Federation UI
  plugin pack    Package a plugin directory into a SHA-256 verified .okp archive
  plugin verify  Inspect and verify integrity of a .okp package`)
}

func printPluginUsage() {
	fmt.Println(`Usage:
  openkora plugin init [flags] [plugin-id]
  openkora plugin build [plugin-dir]
  openkora plugin pack [plugin-dir] [output.okp]
  openkora plugin verify <file.okp>`)
}

func runPluginCmd(sub string, args []string) error {
	switch sub {
	case "init":
		return cmdPluginInit(args)
	case "build":
		return cmdPluginBuild(args)
	case "pack":
		return cmdPluginPack(args)
	case "verify":
		return cmdPluginVerify(args)
	default:
		printPluginUsage()
		return fmt.Errorf("unknown plugin command %q", sub)
	}
}

func cmdPluginInit(args []string) error {
	fs := flag.NewFlagSet("plugin init", flag.ContinueOnError)
	idFlag := fs.String("id", "", "Plugin ID (e.g. acme.pharmacy)")
	nameFlag := fs.String("name", "", "Human-readable plugin name")
	descFlag := fs.String("description", "", "Short plugin description")
	tmplFlag := fs.String("template", "full-stack", "Archetype template: full-stack | ui-only | backend-worker")
	frontFwFlag := fs.String("front-framework", "react", "Frontend UI framework: react | vue | angular (default: react)")
	fwAliasFlag := fs.String("framework", "", "Alias for --front-framework")
	menuFlag := fs.String("menu", "sidebar.root", "Sidebar menu target: sidebar.root | sidebar.inventory | sidebar.diagnostics | sidebar.admin | none")
	slotsFlag := fs.String("slots", "", "Comma-separated extra UI slots (e.g. patients.row.actions,dashboard.widgets)")
	capFlag := fs.String("capability", "", "Backend capability name (defaults to <slug>.execute)")
	subFlag := fs.String("subscribe", "", "Backend event topic to subscribe to (defaults to <slug>.requested)")
	permsFlag := fs.String("permissions", "", "Comma-separated ACL permissions (defaults to <slug>:read,<slug>:write)")
	dirFlag := fs.String("dir", "", "Output directory (defaults to ./<slug>)")
	sdkFlag := fs.String("sdk", "", "@openkora/plugin-sdk version specifier (auto-detects workspace:* vs ^0.1.0)")
	interactive := fs.Bool("interactive", false, "Prompt interactively for plugin options")

	if err := fs.Parse(args); err != nil {
		return err
	}

	pluginID := strings.TrimSpace(*idFlag)
	if pluginID == "" && fs.NArg() > 0 {
		pluginID = strings.TrimSpace(fs.Arg(0))
	}

	chosenFramework := strings.TrimSpace(*frontFwFlag)
	if strings.TrimSpace(*fwAliasFlag) != "" {
		chosenFramework = strings.TrimSpace(*fwAliasFlag)
	}

	opts := ScaffoldOptions{
		ID:          pluginID,
		Name:        strings.TrimSpace(*nameFlag),
		Description: strings.TrimSpace(*descFlag),
		Template:    strings.TrimSpace(*tmplFlag),
		Framework:   chosenFramework,
		MenuTarget:  strings.TrimSpace(*menuFlag),
		Capability:  strings.TrimSpace(*capFlag),
		Subscribe:   strings.TrimSpace(*subFlag),
		OutDir:      strings.TrimSpace(*dirFlag),
		SDKVersion:  strings.TrimSpace(*sdkFlag),
	}
	if strings.TrimSpace(*slotsFlag) != "" {
		opts.ExtraSlots = strings.Split(*slotsFlag, ",")
	}
	if strings.TrimSpace(*permsFlag) != "" {
		for _, p := range strings.Split(*permsFlag, ",") {
			if s := strings.TrimSpace(p); s != "" {
				opts.Permissions = append(opts.Permissions, s)
			}
		}
	}

	if *interactive || opts.ID == "" {
		reader := bufio.NewReader(os.Stdin)
		prompt := func(label, def string) string {
			if def != "" {
				fmt.Printf("%s [%s]: ", label, def)
			} else {
				fmt.Printf("%s: ", label)
			}
			line, _ := reader.ReadString('\n')
			line = strings.TrimSpace(line)
			if line == "" {
				return def
			}
			return line
		}
		opts.ID = prompt("Plugin ID (e.g. acme.pharmacy)", opts.ID)
		if opts.ID == "" {
			return fmt.Errorf("plugin ID is required")
		}
		slug := toSlug(opts.ID)
		opts.Name = prompt("Display Name", firstNonEmpty(opts.Name, toTitle(slug)))
		opts.Template = prompt("Archetype (full-stack | ui-only | backend-worker)", firstNonEmpty(opts.Template, "full-stack"))
		if opts.Template != "backend-worker" {
			opts.Framework = prompt("UI Framework (react | vue | angular)", firstNonEmpty(opts.Framework, "react"))
			opts.MenuTarget = prompt("Menu Target (sidebar.root | sidebar.inventory | sidebar.diagnostics | sidebar.admin | none)", firstNonEmpty(opts.MenuTarget, "sidebar.root"))
		}
		opts.OutDir = prompt("Output Directory", firstNonEmpty(opts.OutDir, slug))
	}

	files, err := ScaffoldPlugin(opts)
	if err != nil {
		return err
	}

	fmt.Printf("Created OpenKora plugin %s (%s, framework=%s) in %s/\n", opts.ID, opts.Template, firstNonEmpty(opts.Framework, "none"), opts.OutDir)
	for _, f := range files {
		fmt.Printf("  + %s\n", f)
	}
	fmt.Printf("\nNext steps:\n  openkora plugin build %s\n  openkora plugin pack %s\n", opts.OutDir, opts.OutDir)
	return nil
}

func cmdPluginBuild(args []string) error {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return fmt.Errorf("read plugin.json in %s: %w", dir, err)
	}
	manifest, err := okp.ParseManifest(manifestBytes)
	if err != nil {
		return err
	}

	// 1. Build Go Wasm backend if backend/go.mod exists
	backendDir := filepath.Join(dir, "backend")
	if _, err := os.Stat(filepath.Join(backendDir, "go.mod")); err == nil {
		wasmRel := manifest.BackendWasm
		if wasmRel == "" {
			wasmRel = filepath.Join("dist", toSlug(manifest.ID)+".wasm")
		}
		wasmOut, err := filepath.Abs(filepath.Join(dir, filepath.FromSlash(wasmRel)))
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(wasmOut), 0o755); err != nil {
			return err
		}
		fmt.Printf("Building Wasm backend -> %s\n", wasmOut)
		cmd := exec.Command("go", "build", "-o", wasmOut, ".")
		cmd.Dir = backendDir
		cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("wasm build failed: %w", err)
		}
	}

	// 2. Build Vite Module Federation frontend if package.json exists
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
		fmt.Printf("Building Module Federation frontend in %s\n", dir)
		cmd := exec.Command("npm", "run", "build")
		cmd.Dir = dir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("frontend build failed: %w", err)
		}
	}

	fmt.Printf("Build complete for %s@%s\n", manifest.ID, manifest.Version)
	return nil
}

func cmdPluginPack(args []string) error {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	okpBytes, manifest, meta, err := okp.BuildBundle(dir)
	if err != nil {
		return err
	}
	outPath := ""
	if len(args) >= 2 {
		outPath = args[1]
	} else {
		outPath = filepath.Join(dir, "dist", fmt.Sprintf("%s-%s%s", manifest.ID, manifest.Version, okp.Extension))
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, okpBytes, 0o644); err != nil {
		return err
	}
	if _, _, err := okp.VerifyBundle(okpBytes); err != nil {
		return fmt.Errorf("self-verification failed: %w", err)
	}
	fmt.Printf("Packed %s@%s -> %s (%d bytes, %d files checksummed)\n",
		manifest.ID, manifest.Version, outPath, len(okpBytes), len(meta.SHA256))
	return nil
}

func cmdPluginVerify(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: openkora plugin verify <file.okp>")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	manifest, meta, err := okp.VerifyBundle(data)
	if err != nil {
		return err
	}
	fmt.Printf("OKP Package Verified: %s\n", args[0])
	fmt.Printf("  Plugin ID:     %s\n", manifest.ID)
	fmt.Printf("  Name:          %s\n", manifest.Name)
	fmt.Printf("  Version:       %s\n", manifest.Version)
	if meta != nil {
		fmt.Printf("  Format:        okp v%d (%d files SHA-256 verified, packed %s)\n",
			meta.FormatVersion, len(meta.SHA256), meta.PackedAt)
	}
	fmt.Printf("  Capabilities:  %d (%s)\n", len(manifest.Provides.Capabilities), strings.Join(manifest.Provides.Capabilities, ", "))
	fmt.Printf("  UI Slots:      %d\n", len(manifest.Provides.UISlots))
	for _, s := range manifest.Provides.UISlots {
		fmt.Printf("    - %s -> %s (%s)\n", s.Slot, s.ExposedPath, s.Title)
	}
	fmt.Printf("  Subscribes:    %d\n", len(manifest.Subscribes))
	for _, sub := range manifest.Subscribes {
		fmt.Printf("    - %s -> %s\n", sub.Topic, sub.Handler)
	}
	fmt.Printf("  Permissions:   %s\n", strings.Join(manifest.Requires.Permissions, ", "))
	return nil
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
