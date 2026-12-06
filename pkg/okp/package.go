package okp

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	FormatVersion = 1
	PackageType   = "openkora.plugin"
	Extension     = ".okp"
	MimeType      = "application/vnd.openkora.plugin+zip"
	MetaFilename  = "okp.json"
)

var ErrIntegrityFailed = errors.New("plugin package integrity check failed")

// Metadata is stored as okp.json inside every .okp (OpenKora Package) archive.
type Metadata struct {
	FormatVersion int               `json:"format_version"`
	PackageType   string            `json:"package_type"`
	PluginID      string            `json:"plugin_id"`
	Version       string            `json:"version"`
	PackedAt      string            `json:"packed_at"`
	SHA256        map[string]string `json:"sha256"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func normalizeZipPath(name string) string {
	clean := path.Clean(strings.ReplaceAll(name, "\\", "/"))
	clean = strings.TrimPrefix(clean, "./")
	clean = strings.TrimPrefix(clean, "/")
	return clean
}

// VerifyBundle inspects a .okp or .zip plugin archive in memory, enforcing
// zip-slip safety, valid plugin.json manifest, and (when okp.json is present)
// strict SHA-256 integrity verification across every listed file.
func VerifyBundle(bundleBytes []byte) (Manifest, *Metadata, error) {
	zr, err := zip.NewReader(bytes.NewReader(bundleBytes), int64(len(bundleBytes)))
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("invalid plugin archive: %w", err)
	}

	files := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := normalizeZipPath(f.Name)
		if norm == "" || norm == "." || strings.HasPrefix(norm, "..") || strings.Contains(norm, "/../") {
			return Manifest{}, nil, fmt.Errorf("zip-slip path rejected: %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return Manifest{}, nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		_ = rc.Close()
		if err != nil {
			return Manifest{}, nil, err
		}
		files[norm] = data
	}

	manifestBytes, ok := files["plugin.json"]
	if !ok {
		for k, v := range files {
			if path.Base(k) == "plugin.json" {
				manifestBytes = v
				break
			}
		}
	}
	if len(manifestBytes) == 0 {
		return Manifest{}, nil, errors.New("plugin bundle missing plugin.json")
	}

	manifest, err := ParseManifest(manifestBytes)
	if err != nil {
		return Manifest{}, nil, err
	}

	metaBytes, hasMeta := files[MetaFilename]
	if !hasMeta {
		return manifest, nil, nil
	}

	var meta Metadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return Manifest{}, nil, fmt.Errorf("%w: invalid okp.json: %v", ErrIntegrityFailed, err)
	}
	if meta.FormatVersion != FormatVersion {
		return Manifest{}, nil, fmt.Errorf("%w: unsupported okp format_version %d", ErrIntegrityFailed, meta.FormatVersion)
	}
	if meta.PackageType != PackageType {
		return Manifest{}, nil, fmt.Errorf("%w: invalid package_type %q", ErrIntegrityFailed, meta.PackageType)
	}
	if meta.PluginID != manifest.ID {
		return Manifest{}, nil, fmt.Errorf("%w: okp.json plugin_id %q does not match plugin.json id %q", ErrIntegrityFailed, meta.PluginID, manifest.ID)
	}
	if meta.Version != manifest.Version {
		return Manifest{}, nil, fmt.Errorf("%w: okp.json version %q does not match plugin.json version %q", ErrIntegrityFailed, meta.Version, manifest.Version)
	}
	if len(meta.SHA256) == 0 {
		return Manifest{}, nil, fmt.Errorf("%w: okp.json sha256 map is empty", ErrIntegrityFailed)
	}

	for relPath, expectedHex := range meta.SHA256 {
		norm := normalizeZipPath(relPath)
		content, exists := files[norm]
		if !exists {
			return Manifest{}, nil, fmt.Errorf("%w: missing file %q listed in okp.json", ErrIntegrityFailed, norm)
		}
		if !strings.EqualFold(sha256Hex(content), expectedHex) {
			return Manifest{}, nil, fmt.Errorf("%w: sha256 mismatch for %q", ErrIntegrityFailed, norm)
		}
	}

	return manifest, &meta, nil
}

// BuildBundle packages a plugin directory (containing plugin.json, optional backend_wasm,
// and optional dist/frontend assets) into a verified .okp archive with okp.json SHA-256 checksums.
func BuildBundle(pluginDir string) ([]byte, Manifest, Metadata, error) {
	rawManifest, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	if err != nil {
		return nil, Manifest{}, Metadata{}, fmt.Errorf("read plugin.json: %w", err)
	}
	manifest, err := ParseManifest(rawManifest)
	if err != nil {
		return nil, Manifest{}, Metadata{}, err
	}

	entries := make(map[string][]byte)

	frontendDistDir := filepath.Join(pluginDir, "dist", "frontend")
	hasFrontendDist := false
	if info, statErr := os.Stat(frontendDistDir); statErr == nil && info.IsDir() {
		if _, reErr := os.Stat(filepath.Join(frontendDistDir, "remoteEntry.js")); reErr == nil {
			hasFrontendDist = true
		}
	}

	packagedManifest := manifest
	if hasFrontendDist {
		packagedManifest.FrontendRemote = "dist/frontend/remoteEntry.js"
	}
	normalizedManifestBytes, err := json.MarshalIndent(packagedManifest, "", "  ")
	if err != nil {
		return nil, Manifest{}, Metadata{}, err
	}
	entries["plugin.json"] = normalizedManifestBytes

	if packagedManifest.BackendWasm != "" {
		wasmFull := filepath.Join(pluginDir, filepath.FromSlash(packagedManifest.BackendWasm))
		wasmBytes, err := os.ReadFile(wasmFull)
		if err != nil {
			return nil, Manifest{}, Metadata{}, fmt.Errorf("read backend_wasm %s: %w", packagedManifest.BackendWasm, err)
		}
		entries[normalizeZipPath(packagedManifest.BackendWasm)] = wasmBytes
	}

	if hasFrontendDist {
		err := filepath.Walk(frontendDistDir, func(p string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			relFromPlugin, err := filepath.Rel(pluginDir, p)
			if err != nil {
				return err
			}
			base := filepath.Base(p)
			if strings.HasPrefix(base, ".dev-server") || strings.HasPrefix(base, "@mf-types") {
				if info.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if info.IsDir() {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			entries[normalizeZipPath(relFromPlugin)] = data
			return nil
		})
		if err != nil {
			return nil, Manifest{}, Metadata{}, fmt.Errorf("walk dist/frontend: %w", err)
		}
	}

	checksums := make(map[string]string, len(entries))
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		checksums[k] = sha256Hex(entries[k])
	}

	meta := Metadata{
		FormatVersion: FormatVersion,
		PackageType:   PackageType,
		PluginID:      packagedManifest.ID,
		Version:       packagedManifest.Version,
		PackedAt:      time.Now().UTC().Format(time.RFC3339),
		SHA256:        checksums,
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, Manifest{}, Metadata{}, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeEntry := func(name string, data []byte) error {
		fh := &zip.FileHeader{Name: name, Method: zip.Deflate}
		fh.SetModTime(time.Now().UTC())
		w, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	if err := writeEntry(MetaFilename, metaBytes); err != nil {
		_ = zw.Close()
		return nil, Manifest{}, Metadata{}, err
	}
	for _, k := range keys {
		if err := writeEntry(k, entries[k]); err != nil {
			_ = zw.Close()
			return nil, Manifest{}, Metadata{}, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, Manifest{}, Metadata{}, err
	}

	return buf.Bytes(), packagedManifest, meta, nil
}
