package okp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// UISlotDecl declares a frontend UI widget mounted into a core <PluginSlot />.
type UISlotDecl struct {
	Slot        string `json:"slot"`
	RemoteName  string `json:"remote_name"`
	ExposedPath string `json:"exposed_path"`
	Title       string `json:"title"`
}

type PluginRequires struct {
	Core         string            `json:"core"`
	Plugins      map[string]string `json:"plugins"`
	Capabilities []string          `json:"capabilities"`
	Permissions  []string          `json:"permissions"`
}

type PluginProvides struct {
	Capabilities []string     `json:"capabilities"`
	Events       []string     `json:"events"`
	UISlots      []UISlotDecl `json:"ui_slots"`
}

// EventSubscriptionDecl declares a backend domain event topic that automatically
// invokes this plugin's Wasm handler whenever the event fires in an enabled facility.
type EventSubscriptionDecl struct {
	Topic   string `json:"topic"`
	Handler string `json:"handler,omitempty"`
}

// Manifest represents a plugin's plugin.json contract.
type Manifest struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	Version        string                  `json:"version"`
	Description    string                  `json:"description,omitempty"`
	Requires       PluginRequires          `json:"requires"`
	Provides       PluginProvides          `json:"provides"`
	Subscribes     []EventSubscriptionDecl `json:"subscribes,omitempty"`
	BackendWasm    string                  `json:"backend_wasm,omitempty"`
	FrontendRemote string                  `json:"frontend_remote,omitempty"`
}

func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("invalid plugin.json: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func (m Manifest) Validate() error {
	if strings.TrimSpace(m.ID) == "" {
		return errors.New("plugin manifest missing required field 'id'")
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("plugin manifest missing required field 'name'")
	}
	if _, err := ParseSemVer(m.Version); err != nil {
		return fmt.Errorf("plugin manifest invalid semver 'version' %q: %w", m.Version, err)
	}
	return nil
}

type SemVer struct {
	Major int
	Minor int
	Patch int
}

func ParseSemVer(v string) (SemVer, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return SemVer{}, fmt.Errorf("invalid semver %q", v)
	}
	maj, err := strconv.Atoi(parts[0])
	if err != nil {
		return SemVer{}, err
	}
	min, err := strconv.Atoi(parts[1])
	if err != nil {
		return SemVer{}, err
	}
	pat, err := strconv.Atoi(parts[2])
	if err != nil {
		return SemVer{}, err
	}
	return SemVer{Major: maj, Minor: min, Patch: pat}, nil
}
