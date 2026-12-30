package engine

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestKeysBeforeFilesAndSentences(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local/share"))
	t.Setenv("XDG_RUNTIME_DIR", home)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "test")
	cache = state{}

	dir := filepath.Join(home, "hypr/test")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	socket, err := net.Listen("unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	go func() {
		for {
			conn, err := socket.Accept()
			if err != nil {
				return
			}
			request := make([]byte, 64)
			conn.Read(request)
			conn.Write([]byte(`[{"key":"XF86AudioMute","description":"Mute","dispatcher":"exec","arg":"true"},
				{"modmask":64,"key":"","keycode":10,"description":"Workspace 1","dispatcher":"workspace","arg":"1"},
				{"modmask":64,"key":"A","description":"Toggle workspace","dispatcher":"exec","arg":"true"}]`))
			conn.Close()
		}
	}()

	for _, q := range []string{"keys", "keys ", "keys mute", "keybindings", "Keyboard shortcuts mute"} {
		if got := ids(t, q); len(got) == 0 || got[0] != "key:XF86AudioMute" {
			t.Errorf("%q: got %v, want the bind first", q, got)
		}
	}
	if got := ids(t, "keys super 1"); len(got) == 0 || got[0] != "key:SUPER + code:10" {
		t.Errorf("bind by keycode: got %v", got)
	}
	if got := ids(t, "keys super a"); got[0] != "key:SUPER + A" || strings.HasPrefix(got[1], "key:") {
		t.Errorf("bind by its key: got %v", got)
	}
	for _, q := range []string{"key files", "keynote"} {
		for _, id := range ids(t, q) {
			if strings.HasPrefix(id, "key:") {
				t.Errorf("%q: listed binds", q)
			}
		}
	}

	socket.Close()
	if got := ids(t, "hotkeys"); !slices.Contains(got, "keybindings") {
		t.Errorf("without Hyprland: got %v, want the normal search", got)
	}
}
