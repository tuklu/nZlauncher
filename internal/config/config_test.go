package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemUnderUser(t *testing.T) {
	system, user := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_DIRS", system)
	t.Setenv("XDG_CONFIG_HOME", user)
	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(system, "nzlauncher/config.toml"), "interface = \"gtk\"\nicon_library = \"distro\"\n[fallbacks]\nrun = false\n")
	put(filepath.Join(system, "nzlauncher/themes/mint/nz-tui.toml"), "")
	put(filepath.Join(system, "nzlauncher/theme/nz-tui.toml"), "")

	if s, err := LoadSettings(); err != nil || s.UI() != "gtk" || s.Fallback("run") {
		t.Fatalf("the system's defaults: %+v %v", s, err)
	}
	if got := ThemeFile("nz-tui.toml"); got != filepath.Join(system, "nzlauncher/theme/nz-tui.toml") {
		t.Errorf("theme from %s", got)
	}

	if err := Set("interface", "tui"); err != nil {
		t.Fatal(err)
	}
	if err := Set("theme", "mint"); err != nil {
		t.Fatal(err)
	}
	s, err := LoadSettings()
	if err != nil || s.UI() != "tui" || s.IconLibrary != "distro" || s.Fallback("run") {
		t.Errorf("the user's lines go over them: %+v %v", s, err)
	}
	if got := ThemeFile("nz-tui.toml"); got != filepath.Join(system, "nzlauncher/themes/mint/nz-tui.toml") {
		t.Errorf("theme from %s", got)
	}
	text, _ := os.ReadFile(ConfigPath())
	if strings.Count(string(text), "\n") != strings.Count(string(configTemplate), "\n") || !strings.Contains(string(text), "\ninterface = \"tui\"\n") {
		t.Errorf("Set changed more than its line:\n%s", text)
	}

	// a key that is only in a section is not the setting
	put(ConfigPath(), "[wallpaper]\ntheme = \"x\"\n")
	if err := Set("theme", "mint"); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(ConfigPath()); string(text) != "theme = \"mint\"\n\n[wallpaper]\ntheme = \"x\"\n" {
		t.Errorf("got %q", text)
	}
}

func TestBrokenSystemConfigLeavesNothing(t *testing.T) {
	low, high := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_DIRS", high+":"+low)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for dir, text := range map[string]string{
		low:  "[providers]\nemoji = false\n",
		high: "[providers]\nwifi = false\n[search]\nurl = 5\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, "nzlauncher"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "nzlauncher/config.toml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := LoadSettings(); err != nil || !s.Provider("wifi") || s.Provider("emoji") {
		t.Errorf("%v %v", s.Providers, err)
	}
}

func TestOneBadSettingCostsOnlyItself(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", home)
	os.MkdirAll(filepath.Join(home, "nzlauncher"), 0o755)
	os.WriteFile(filepath.Join(home, "nzlauncher/config.toml"),
		[]byte("icon_library = 5\nterminal = \"foot\"\n[files]\nroots = [\"/srv\"]\n[providers]\nwifi = false\n"), 0o644)
	for range 20 {
		s, err := LoadSettings()
		if err == nil || !strings.Contains(err.Error(), "icon_library") {
			t.Fatalf("the bad setting is not named: %v", err)
		}
		if s.Terminal != "foot" || s.Provider("wifi") || len(s.Files.Roots) != 1 {
			t.Fatalf("lost some of the rest: %+v", s)
		}
	}
}
