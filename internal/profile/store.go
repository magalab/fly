package profile

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/magalab/fly/internal/config"
)

// AppSettings stores user-configurable application preferences.
// Sensitive credentials (such as WebDAV password) are NEVER stored here;
// they are stored exclusively in the OS keyring.
type AppSettings struct {
	MixedPort          int      `json:"mixed_port"`
	AllowLAN           bool     `json:"allow_lan,omitempty"`
	ProxyMode          string   `json:"proxy_mode,omitempty"` // "rule" | "global" | "direct"
	TestURL            string   `json:"test_url"`
	AutoStart          bool     `json:"auto_start"`
	AutoConnect        bool     `json:"auto_connect"`
	AutoCheckUpdates   bool     `json:"auto_check_updates"`
	HideDockIcon       bool     `json:"hide_dock_icon"`
	ShowMenuBarSpeed   bool     `json:"show_menubar_speed"`
	Language           string   `json:"language,omitempty"` // "zh" | "en"
	Theme              string   `json:"theme,omitempty"`    // "system" | "light" | "dark"
	Accent             string   `json:"accent,omitempty"`   // "sky" | "indigo" | "emerald" | "amber" | "rose" | "graphite"
	AutoUpdateSubHours int      `json:"auto_update_sub_hours,omitempty"`
	AutoSyncWebDAVMins int      `json:"auto_sync_webdav_mins,omitempty"`
	WebDAVURL          string   `json:"webdav_url,omitempty"`
	WebDAVUsername     string   `json:"webdav_username,omitempty"`
	LastSyncedVersion  int64    `json:"last_synced_version,omitempty"`
	LastSyncedHash     string   `json:"last_synced_hash,omitempty"`
	BypassApps         []string `json:"bypass_apps,omitempty"`
}

// DefaultSettings returns sensible MVP defaults.
func DefaultSettings() AppSettings {
	return AppSettings{
		MixedPort:        7890,
		ProxyMode:        "rule",
		TestURL:          "https://www.gstatic.com/generate_204",
		AutoCheckUpdates: true,
		Language:         "zh",
		Theme:            "system",
		Accent:           "sky",
	}
}

type storeState struct {
	ActiveID string           `json:"active_id"`
	Settings AppSettings      `json:"settings"`
	Profiles []config.Profile `json:"profiles"`
}

// Store manages persisted profiles, raw YAML files, and app settings on disk.
type Store struct {
	mu       sync.RWMutex
	rootDir  string
	state    storeState
	metaFile string
	yamlDir  string
}

// NewStore opens or initializes a profile store inside rootDir.
func NewStore(rootDir string) (*Store, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, errors.New("store rootDir is empty")
	}
	yamlDir := filepath.Join(rootDir, "profiles")
	if err := os.MkdirAll(yamlDir, 0o700); err != nil {
		return nil, fmt.Errorf("create profiles dir: %w", err)
	}

	s := &Store{
		rootDir:  rootDir,
		metaFile: filepath.Join(rootDir, "state.json"),
		yamlDir:  yamlDir,
		state: storeState{
			Settings: DefaultSettings(),
		},
	}

	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.metaFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read store state: %w", err)
	}
	var st storeState
	if err := json.Unmarshal(data, &st); err != nil {
		return fmt.Errorf("parse store state: %w", err)
	}
	if st.Settings.MixedPort <= 0 {
		st.Settings.MixedPort = DefaultSettings().MixedPort
	}
	if st.Settings.ProxyMode == "" {
		st.Settings.ProxyMode = "rule"
	}
	if st.Settings.TestURL == "" {
		st.Settings.TestURL = DefaultSettings().TestURL
	}
	if st.Settings.Language == "" {
		st.Settings.Language = "zh"
	}
	if st.Settings.Theme == "" {
		st.Settings.Theme = "system"
	}
	if st.Settings.Accent == "" {
		st.Settings.Accent = "sky"
	}
	s.state = st
	return nil
}

func (s *Store) persistLocked() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal store state: %w", err)
	}
	tmp := s.metaFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp state: %w", err)
	}
	return os.Rename(tmp, s.metaFile)
}

// RawConfigPath returns the filesystem path of a profile's raw YAML file.
func (s *Store) RawConfigPath(id string) string {
	return filepath.Join(s.yamlDir, id+".yaml")
}

// List returns a copy of all stored profiles.
func (s *Store) List() []config.Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]config.Profile, len(s.state.Profiles))
	copy(out, s.state.Profiles)
	return out
}

// Get returns a profile by ID (metadata only; use RawConfigPath for YAML).
func (s *Store) Get(id string) (config.Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return config.Profile{}, false
}

// Active returns the currently selected profile.
func (s *Store) Active() (config.Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Profiles {
		if p.ID == s.state.ActiveID {
			return p, true
		}
	}
	if len(s.state.Profiles) > 0 {
		return s.state.Profiles[0], true
	}
	return config.Profile{}, false
}

// ActiveID returns the ID of the active profile.
func (s *Store) ActiveID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.ActiveID
}

// SetActive selects the active profile by ID.
func (s *Store) SetActive(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, p := range s.state.Profiles {
		if p.ID == id {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("profile %q not found", id)
	}
	s.state.ActiveID = id
	return s.persistLocked()
}

// Settings returns the current AppSettings.
func (s *Store) Settings() AppSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

// UpdateSettings updates and persists AppSettings.
func (s *Store) UpdateSettings(settings AppSettings) error {
	if settings.MixedPort < 1024 || settings.MixedPort > 65535 {
		return fmt.Errorf("mixed_port %d out of valid range (1024-65535)", settings.MixedPort)
	}
	if strings.TrimSpace(settings.TestURL) == "" {
		settings.TestURL = DefaultSettings().TestURL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Settings = settings
	return s.persistLocked()
}

// Add creates a new profile (local or remote), writes its raw YAML, and persists metadata.
func (s *Store) Add(name string, typ config.ProfileType, source string, rawYAML []byte, meta map[string]string) (config.Profile, error) {
	if len(rawYAML) == 0 {
		return config.Profile{}, errors.New("raw YAML is empty")
	}
	// Validate basic YAML syntax before storing.
	if _, err := config.Merge(rawYAML, config.Override{}); err != nil {
		return config.Profile{}, fmt.Errorf("invalid YAML config: %w", err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未命名配置"
	}

	id, err := newID()
	if err != nil {
		return config.Profile{}, err
	}

	p := config.Profile{
		ID:          id,
		Name:        name,
		Type:        typ,
		Source:      strings.TrimSpace(source),
		LastUpdated: time.Now(),
		Metadata:    cloneMeta(meta),
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.WriteFile(s.RawConfigPath(id), rawYAML, 0o600); err != nil {
		return config.Profile{}, fmt.Errorf("write profile YAML: %w", err)
	}
	s.state.Profiles = append(s.state.Profiles, p)
	if s.state.ActiveID == "" {
		s.state.ActiveID = id
	}
	if err := s.persistLocked(); err != nil {
		return config.Profile{}, err
	}
	return p, nil
}

// UpdateRaw replaces a profile's raw YAML content and metadata (e.g., after subscription refresh).
func (s *Store) UpdateRaw(id string, rawYAML []byte, meta map[string]string) (config.Profile, error) {
	if _, err := config.Merge(rawYAML, config.Override{}); err != nil {
		return config.Profile{}, fmt.Errorf("invalid YAML config: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, p := range s.state.Profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return config.Profile{}, fmt.Errorf("profile %q not found", id)
	}

	if err := os.WriteFile(s.RawConfigPath(id), rawYAML, 0o600); err != nil {
		return config.Profile{}, fmt.Errorf("write profile YAML: %w", err)
	}
	s.state.Profiles[idx].LastUpdated = time.Now()
	if len(meta) > 0 {
		if s.state.Profiles[idx].Metadata == nil {
			s.state.Profiles[idx].Metadata = make(map[string]string)
		}
		for k, v := range meta {
			s.state.Profiles[idx].Metadata[k] = v
		}
	}
	if err := s.persistLocked(); err != nil {
		return config.Profile{}, err
	}
	return s.state.Profiles[idx], nil
}

// UpdateOverride saves a structured Override onto a profile without modifying its RawConfig.
func (s *Store) UpdateOverride(id string, ov config.Override) (config.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, p := range s.state.Profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return config.Profile{}, fmt.Errorf("profile %q not found", id)
	}
	s.state.Profiles[idx].UserOverride = ov
	if err := s.persistLocked(); err != nil {
		return config.Profile{}, err
	}
	return s.state.Profiles[idx], nil
}

// Rename updates a profile's display name and persists it.
func (s *Store) Rename(id, newName string) (config.Profile, error) {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return config.Profile{}, errors.New("配置名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, p := range s.state.Profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return config.Profile{}, fmt.Errorf("profile %q not found", id)
	}
	s.state.Profiles[idx].Name = newName
	if err := s.persistLocked(); err != nil {
		return config.Profile{}, err
	}
	return s.state.Profiles[idx], nil
}

// UpdateInfo updates a profile's display name and (for remote profiles) its subscription URL.
func (s *Store) UpdateInfo(id, newName, newURL string) (config.Profile, bool, error) {
	newName = strings.TrimSpace(newName)
	newURL = strings.TrimSpace(newURL)
	if newName == "" {
		return config.Profile{}, false, errors.New("配置名称不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, p := range s.state.Profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return config.Profile{}, false, fmt.Errorf("profile %q not found", id)
	}
	s.state.Profiles[idx].Name = newName
	urlChanged := false
	if s.state.Profiles[idx].Type == config.ProfileRemote && newURL != "" && newURL != s.state.Profiles[idx].Source {
		s.state.Profiles[idx].Source = newURL
		urlChanged = true
	}
	if err := s.persistLocked(); err != nil {
		return config.Profile{}, false, err
	}
	return s.state.Profiles[idx], urlChanged, nil
}

// RenderMergedYAML merges the profile's RawConfig with global settings and its persisted UserOverride.
func (s *Store) RenderMergedYAML(id string) ([]byte, error) {
	p, ok := s.Get(id)
	if !ok {
		return nil, fmt.Errorf("profile %q not found", id)
	}
	raw, err := os.ReadFile(s.RawConfigPath(id))
	if err != nil {
		return nil, fmt.Errorf("read raw profile YAML: %w", err)
	}
	ov := p.UserOverride
	st := s.Settings()
	if ov.MixedPort == nil && st.MixedPort > 0 {
		port := st.MixedPort
		ov.MixedPort = &port
	}
	if ov.AllowLan == nil {
		allow := st.AllowLAN
		ov.AllowLan = &allow
	}
	return config.Merge(raw, ov)
}

// Delete removes a profile and its YAML file from disk.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, p := range s.state.Profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("profile %q not found", id)
	}

	s.state.Profiles = append(s.state.Profiles[:idx], s.state.Profiles[idx+1:]...)
	_ = os.Remove(s.RawConfigPath(id))

	if s.state.ActiveID == id {
		if len(s.state.Profiles) > 0 {
			s.state.ActiveID = s.state.Profiles[0].ID
		} else {
			s.state.ActiveID = ""
		}
	}
	return s.persistLocked()
}

// EnsureDefault seeds a default local profile if the store is currently empty.
func (s *Store) EnsureDefault(name string, defaultYAML []byte) error {
	s.mu.RLock()
	empty := len(s.state.Profiles) == 0
	s.mu.RUnlock()
	if !empty {
		return nil
	}
	_, err := s.Add(name, config.ProfileLocal, "default", defaultYAML, nil)
	return err
}

func newID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "prof-" + hex.EncodeToString(b[:]), nil
}

func cloneMeta(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
