package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAdoptsBareTokenAsDefaultProfile(t *testing.T) {
	// A config written before profiles existed — the Go TUI's original shape.
	cfg, err := Load(writeConfig(t, `{"digitalocean":{"token":"dop_v1_legacy"}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Profiles) != 1 || cfg.Profiles[0].Name != "default" {
		t.Fatalf("profiles = %+v", cfg.Profiles)
	}
	if cfg.ActiveProfile != "default" {
		t.Errorf("ActiveProfile = %q", cfg.ActiveProfile)
	}
	if cfg.ActiveToken() != "dop_v1_legacy" {
		t.Errorf("ActiveToken = %q", cfg.ActiveToken())
	}
}

func TestLoadAppliesDefaults(t *testing.T) {
	cfg, err := Load(writeConfig(t, `{"digitalocean":{"token":"t"}}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.UI.DefaultRegion != "fra1" || cfg.UI.DefaultSize == "" || cfg.UI.DefaultImage == "" {
		t.Errorf("ui = %+v", cfg.UI)
	}
	if cfg.UI.SSHUser != "root" {
		t.Errorf("SSHUser = %q", cfg.UI.SSHUser)
	}
}

func TestActiveTokenPrefersTheActiveProfile(t *testing.T) {
	cfg, err := Load(writeConfig(t, `{
		"digitalocean":{"token":"stale"},
		"profiles":[{"name":"work","token":"w"},{"name":"home","token":"h"}],
		"active_profile":"home"
	}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ActiveToken() != "h" {
		t.Errorf("ActiveToken = %q", cfg.ActiveToken())
	}
}

func TestActiveProfileFallsBackWhenNamedOneIsMissing(t *testing.T) {
	cfg, err := Load(writeConfig(t, `{
		"profiles":[{"name":"work","token":"w"}],
		"active_profile":"deleted"
	}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ActiveProfile != "work" {
		t.Errorf("ActiveProfile = %q, want the first profile", cfg.ActiveProfile)
	}
}

func TestSetActiveProfileMirrorsTheTokenAndPersists(t *testing.T) {
	path := writeConfig(t, `{
		"profiles":[{"name":"work","token":"w"},{"name":"home","token":"h"}],
		"active_profile":"work"
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := cfg.SetActiveProfile("home"); err != nil {
		t.Fatalf("SetActiveProfile: %v", err)
	}

	// The bare digitalocean.token is the field the Electron app and older
	// configs read, so switching accounts has to update it too.
	var onDisk map[string]any
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	do, _ := onDisk["digitalocean"].(map[string]any)
	if do["token"] != "h" {
		t.Errorf("digitalocean.token on disk = %v, want the newly active token", do["token"])
	}
	if onDisk["active_profile"] != "home" {
		t.Errorf("active_profile on disk = %v", onDisk["active_profile"])
	}

	if err := cfg.SetActiveProfile("nope"); err == nil {
		t.Error("switching to an unknown profile should fail")
	}
}

func TestAddAndRemoveProfile(t *testing.T) {
	path := writeConfig(t, `{"digitalocean":{"token":"t"}}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := cfg.AddProfile("second", "s"); err != nil {
		t.Fatalf("AddProfile: %v", err)
	}
	if cfg.ActiveProfile != "second" || cfg.ActiveToken() != "s" {
		t.Errorf("a new profile should become active, got %q/%q", cfg.ActiveProfile, cfg.ActiveToken())
	}
	if err := cfg.AddProfile("second", "x"); err == nil {
		t.Error("a duplicate profile name should be rejected")
	}
	if err := cfg.AddProfile("  ", "x"); err == nil {
		t.Error("an empty profile name should be rejected")
	}

	if err := cfg.RemoveProfile("second"); err != nil {
		t.Fatalf("RemoveProfile: %v", err)
	}
	if cfg.ActiveProfile != "default" || cfg.ActiveToken() != "t" {
		t.Errorf("after removal, active = %q/%q", cfg.ActiveProfile, cfg.ActiveToken())
	}
	// The last profile is the account itself; removing it would leave nothing.
	if err := cfg.RemoveProfile("default"); err == nil {
		t.Error("removing the last profile should be refused")
	}
}

func TestSaveKeepsTheFilePrivate(t *testing.T) {
	// A pre-existing group-readable file must be tightened, not left as it was:
	// WriteFile's mode only applies when it creates the file.
	path := writeConfig(t, `{"digitalocean":{"token":"t"}}`)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := cfg.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode = %04o, want 0600 — the file holds an API token", perm)
	}
}

func TestSaveRoundTripsProfilesAndGradient(t *testing.T) {
	path := writeConfig(t, `{
		"digitalocean":{"token":"t"},
		"gradient":{"agent_url":"https://a.example.com","agent_key":"k"}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Gradient.AgentURL != "https://a.example.com" || cfg.Gradient.AgentKey != "k" {
		t.Fatalf("gradient = %+v", cfg.Gradient)
	}
	if err := cfg.AddProfile("second", "s"); err != nil {
		t.Fatalf("AddProfile: %v", err)
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.Profiles) != 2 || reloaded.ActiveProfile != "second" {
		t.Errorf("profiles = %+v active = %q", reloaded.Profiles, reloaded.ActiveProfile)
	}
	if reloaded.Gradient.AgentURL != "https://a.example.com" {
		t.Errorf("the gradient section did not survive a save: %+v", reloaded.Gradient)
	}
}

func TestProfileNames(t *testing.T) {
	cfg, err := Load(writeConfig(t, `{"profiles":[{"name":"a"},{"name":"b"}]}`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	names := cfg.ProfileNames()
	if len(names) != 2 || names[0] != "a" || names[1] != "b" {
		t.Errorf("names = %v, want file order", names)
	}
}

func TestLoadReportsMissingAndMalformedFiles(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Error("a missing config should be reported")
	}
	if _, err := Load(writeConfig(t, `{not json`)); err == nil {
		t.Error("a malformed config should be reported")
	}
}
