package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const DefaultPath = "/etc/do-droplets-tui/config.json"

// LocalProfilePath returns the user-local config path (~/.config/do-droplets-tui/config.json).
// Returns "" if the home directory cannot be determined.
func LocalProfilePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "do-droplets-tui", "config.json")
}

// ResolvePath returns the config file path to use.
// If explicit is non-empty (--config flag was passed), it is returned as-is.
// Otherwise the local profile (~/.config/do-droplets-tui/config.json) is used
// when it exists, falling back to the system default (/etc/do-droplets-tui/config.json).
func ResolvePath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if local := LocalProfilePath(); local != "" {
		if _, err := os.Stat(local); err == nil {
			return local
		}
	}
	return DefaultPath
}

type Config struct {
	DigitalOcean DigitalOceanConfig `json:"digitalocean"`
	// Profiles are named accounts/teams. The active one's token is mirrored
	// into digitalocean.token so the Electron app, which reads the same file,
	// follows the same switch.
	Profiles      []Profile       `json:"profiles,omitempty"`
	ActiveProfile string          `json:"active_profile,omitempty"`
	UI            UIConfig        `json:"ui"`
	Spaces        SpacesConfig    `json:"spaces"`
	Inference     InferenceConfig `json:"inference"`
	Gradient      GradientConfig  `json:"gradient"`

	// path is where this config was loaded from, so Save writes back to it.
	path string
}

type Profile struct {
	Name  string `json:"name"`
	Token string `json:"token"`
}

// GradientConfig points the agent playground at a deployed agent. Its endpoint
// and key are per-agent and separate from the model access key.
type GradientConfig struct {
	AgentURL string `json:"agent_url"`
	AgentKey string `json:"agent_key"`
}

type SpacesConfig struct {
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Region    string `json:"region"` // e.g. "fra1"
}

type InferenceConfig struct {
	ModelAccessKey string `json:"model_access_key"`
	// BaseURL defaults to https://inference.do-ai.run/v1
	BaseURL string `json:"base_url"`
}

type DigitalOceanConfig struct {
	Token string `json:"token"`
}

type UIConfig struct {
	DefaultRegion string `json:"default_region"`
	DefaultSize   string `json:"default_size"`
	DefaultImage  string `json:"default_image"`
	DefaultTags   string `json:"default_tags"` // CSV, e.g. "dev,tui"
	DefaultIPv6   bool   `json:"default_ipv6"`
	// SSHUser is who `s` on a droplet's details connects as.
	SSHUser string `json:"ssh_user"`
}

func Load(path string) (Config, error) {
	if path == "" {
		path = DefaultPath
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	// Safe defaults
	if cfg.UI.DefaultRegion == "" {
		cfg.UI.DefaultRegion = "fra1"
	}
	if cfg.UI.DefaultSize == "" {
		cfg.UI.DefaultSize = "s-1vcpu-1gb"
	}
	if cfg.UI.DefaultImage == "" {
		cfg.UI.DefaultImage = "ubuntu-24-04-x64"
	}
	if cfg.UI.SSHUser == "" {
		cfg.UI.SSHUser = "root"
	}

	cfg.path = path
	cfg.normalizeProfiles()
	return cfg, nil
}

// Path is the file this config was loaded from.
func (c Config) Path() string { return c.path }

// normalizeProfiles guarantees at least one profile and a valid active
// pointer, adopting a bare digitalocean.token from an older config as
// "default".
func (c *Config) normalizeProfiles() {
	if len(c.Profiles) == 0 {
		c.Profiles = []Profile{{Name: "default", Token: c.DigitalOcean.Token}}
	}
	for _, p := range c.Profiles {
		if p.Name == c.ActiveProfile {
			return
		}
	}
	c.ActiveProfile = c.Profiles[0].Name
}

// ActiveToken is the token of the active profile, falling back to the bare
// digitalocean.token for a config that predates profiles.
func (c Config) ActiveToken() string {
	for _, p := range c.Profiles {
		if p.Name == c.ActiveProfile && strings.TrimSpace(p.Token) != "" {
			return strings.TrimSpace(p.Token)
		}
	}
	return strings.TrimSpace(c.DigitalOcean.Token)
}

// ProfileNames lists the configured profiles in file order.
func (c Config) ProfileNames() []string {
	out := make([]string, 0, len(c.Profiles))
	for _, p := range c.Profiles {
		out = append(out, p.Name)
	}
	return out
}

// SetActiveProfile switches accounts and mirrors the new token into
// digitalocean.token, which is the field the Electron app and older configs
// read.
func (c *Config) SetActiveProfile(name string) error {
	for _, p := range c.Profiles {
		if p.Name == name {
			c.ActiveProfile = name
			c.DigitalOcean.Token = strings.TrimSpace(p.Token)
			return c.Save()
		}
	}
	return fmt.Errorf("no such profile: %s", name)
}

// AddProfile stores a named account and makes it active.
func (c *Config) AddProfile(name, token string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("profile name is required")
	}
	for _, p := range c.Profiles {
		if p.Name == name {
			return fmt.Errorf("profile already exists: %s", name)
		}
	}
	c.Profiles = append(c.Profiles, Profile{Name: name, Token: strings.TrimSpace(token)})
	c.ActiveProfile = name
	c.DigitalOcean.Token = strings.TrimSpace(token)
	return c.Save()
}

func (c *Config) RemoveProfile(name string) error {
	if len(c.Profiles) <= 1 {
		return fmt.Errorf("cannot remove the last profile")
	}
	out := c.Profiles[:0]
	for _, p := range c.Profiles {
		if p.Name != name {
			out = append(out, p)
		}
	}
	if len(out) == len(c.Profiles) {
		return fmt.Errorf("no such profile: %s", name)
	}
	c.Profiles = out
	c.normalizeProfiles()
	c.DigitalOcean.Token = c.ActiveToken()
	return c.Save()
}

// Save writes the config back where it was loaded from, at 0600 so the token
// is not group- or world-readable. A config read from the system-wide path is
// written to the local profile instead, which is the one this user owns.
func (c *Config) Save() error {
	path := c.path
	if path == "" || path == DefaultPath {
		if local := LocalProfilePath(); local != "" {
			path = local
		}
	}
	if path == "" {
		return fmt.Errorf("no writable config path")
	}
	if err := EnsureDirFor(path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config %q: %w", path, err)
	}
	// WriteFile's mode only applies when it creates the file, so a config that
	// already existed would keep whatever permissions it had.
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	c.path = path
	return nil
}

func EnsureDirFor(path string) error {
	dir := filepath.Dir(path)
	return os.MkdirAll(dir, 0o755)
}
