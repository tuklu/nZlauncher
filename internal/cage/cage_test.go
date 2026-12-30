package cage

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCage(t *testing.T) {
	if !Available() || exec.Command("bwrap", "--ro-bind", "/", "/", "--unshare-all", "true").Run() != nil {
		t.Skip("bubblewrap does not work here")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SOME_TOKEN", "hunter2")
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	dir := filepath.Join(home, "it's a block")
	for path, text := range map[string]string{
		filepath.Join(home, "secret"): "private", filepath.Join(dir, "data"): "own",
		filepath.Join(home, "run/socket"): "session",
	} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Addr().String())

	run := func(script string, allow ...string) string {
		out, _ := exec.Command("sh", "-c", Wrap(script, dir, allow), "sh", "an 'arg'").CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	dial := "exec 3<>/dev/tcp/127.0.0.1/" + port + " && echo reached"
	dial = "bash -c '" + dial + "' 2>/dev/null"

	for _, c := range []struct {
		name, script, want string
		allow              []string
	}{
		{"its own folder", `cat data; printf ' %s' "$1"`, "own an 'arg'", nil},
		{"home", `cat ~/secret 2>/dev/null`, "", nil},
		{"home allowed", `cat ~/secret`, "private", []string{"files"}},
		{"home stays read only", `echo x >~/secret; cat ~/secret`, "private", []string{"files"}},
		{"session", `cat "$HOME/run/socket" 2>/dev/null`, "", nil},
		{"session allowed", `cat "$XDG_RUNTIME_DIR/socket"`, "session", []string{"desktop"}},
		{"tokens", `echo "$SOME_TOKEN"`, "", []string{"network", "files", "desktop", "power"}},
		{"network", dial, "", nil},
		{"network allowed", dial, "reached", []string{"network"}},
		{"everything", `cat ../secret; echo " $SOME_TOKEN"`, "private hunter2", []string{"all"}},
	} {
		got := run(c.script, c.allow...)
		if c.name == "home stays read only" {
			got = got[strings.LastIndexByte(got, '\n')+1:]
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
