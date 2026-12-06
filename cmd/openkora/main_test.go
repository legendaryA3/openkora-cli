package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/legendaryA3/openkora-cli/pkg/okp"
)

func TestScaffoldAllArchetypes(t *testing.T) {
	cases := []struct {
		name     string
		opts     ScaffoldOptions
		wantFile string
	}{
		{
			name: "full-stack-react",
			opts: ScaffoldOptions{
				ID:         "acme.pharmacy",
				Name:       "Acme Pharmacy",
				Template:   "full-stack",
				Framework:  "react",
				MenuTarget: "sidebar.inventory",
				ExtraSlots: []string{"patients.row.actions"},
			},
			wantFile: "src/ShellBootstrap.tsx",
		},
		{
			name: "full-stack-vue",
			opts: ScaffoldOptions{
				ID:         "acme.lab",
				Name:       "Acme Lab",
				Template:   "full-stack",
				Framework:  "vue",
				MenuTarget: "sidebar.diagnostics",
				ExtraSlots: []string{"patients.row.actions"},
			},
			wantFile: "src/PluginPage.vue",
		},
		{
			name: "full-stack-angular",
			opts: ScaffoldOptions{
				ID:         "acme.billing",
				Name:       "Acme Billing",
				Template:   "full-stack",
				Framework:  "angular",
				MenuTarget: "sidebar.root",
				ExtraSlots: []string{"patients.row.actions"},
			},
			wantFile: "src/plugin-page.component.ts",
		},
		{
			name: "ui-only",
			opts: ScaffoldOptions{
				ID:         "acme.wristband",
				Template:   "ui-only",
				MenuTarget: "none",
				ExtraSlots: []string{"patients.row.actions"},
			},
			wantFile: "src/SlotWidget.tsx",
		},
		{
			name: "backend-worker",
			opts: ScaffoldOptions{
				ID:        "acme.dhis2",
				Template:  "backend-worker",
				Subscribe: "patient.created",
			},
			wantFile: "backend/main.go",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), tc.name)
			tc.opts.OutDir = outDir
			files, err := ScaffoldPlugin(tc.opts)
			if err != nil {
				t.Fatalf("ScaffoldPlugin(%s): %v", tc.name, err)
			}
			if len(files) == 0 {
				t.Fatalf("expected scaffolded files")
			}
			raw, err := os.ReadFile(filepath.Join(outDir, "plugin.json"))
			if err != nil {
				t.Fatalf("read plugin.json: %v", err)
			}
			manifest, err := okp.ParseManifest(raw)
			if err != nil {
				t.Fatalf("ParseManifest: %v", err)
			}
			if manifest.ID != tc.opts.ID {
				t.Fatalf("expected manifest id %q, got %q", tc.opts.ID, manifest.ID)
			}
			if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(tc.wantFile))); err != nil {
				t.Fatalf("expected file %s to exist: %v", tc.wantFile, err)
			}
		})
	}
}

func TestEndToEndScaffoldBuildPackVerifyBackendWorker(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sms-notifier")
	if err := cmdPluginInit([]string{
		"--id", "acme.sms",
		"--name", "SMS Notifier",
		"--template", "backend-worker",
		"--subscribe", "patient.created",
		"--dir", dir,
	}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := cmdPluginBuild([]string{dir}); err != nil {
		t.Fatalf("build: %v", err)
	}
	okpOut := filepath.Join(dir, "dist", "acme.sms-1.0.0.okp")
	if err := cmdPluginPack([]string{dir, okpOut}); err != nil {
		t.Fatalf("pack: %v", err)
	}
	if err := cmdPluginVerify([]string{okpOut}); err != nil {
		t.Fatalf("verify: %v", err)
	}
}
