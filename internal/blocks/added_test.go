package blocks

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/tuklu/nZlauncher/internal/cage"
)

func TestAdded(t *testing.T) {
	if !cage.Available() {
		t.Skip("no bubblewrap")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	from := filepath.Join(t.TempDir(), "weather")
	put := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(from, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(from, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("block.toml", "needs = [\"network\"]\n[[action]]\nid = \"weather\"\nwords = [\"weather\"]\nlist = \"./get.sh\"\n")
	put("get.sh", "echo\n")
	find := func() Block {
		i := slices.IndexFunc(List(), func(b Block) bool { return b.Name == "weather" })
		if i < 0 {
			return Block{}
		}
		return List()[i]
	}

	if _, err := Add(from); err != nil {
		t.Fatal(err)
	}
	if b := find(); b.Problem != nil || len(b.Allow) != 0 || len(b.Actions) != 1 || b.Actions[0].Dir == "" || b.Actions[0].ID != "weather/weather" {
		t.Fatalf("added blocks start caged and allowed nothing: %+v", b)
	}
	if err := Allow("weather", []string{"network"}); err != nil {
		t.Fatal(err)
	}
	if b := find(); !slices.Equal(b.Actions[0].Allow, []string{"network"}) {
		t.Errorf("allowed %v", b.Actions[0].Allow)
	}
	if Allow("weather", []string{"root"}) == nil {
		t.Error("a permission that does not exist was accepted")
	}
	if _, err := Add(from); err != nil || len(find().Allow) != 0 {
		t.Errorf("a new version keeps what the old one was allowed: %v %v", err, find().Allow)
	}

	link := filepath.Join(filepath.Dir(from), "linked")
	if err := os.Symlink(from, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(link); err != nil {
		t.Errorf("a link to a block: %v", err)
	}

	if err := os.Symlink("/etc/passwd", filepath.Join(from, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(from); err == nil {
		t.Error("a link out of the block was copied in")
	}
	if find().Name == "" {
		t.Error("a refused update removed the block that was there")
	}
	if err := Remove("weather"); err != nil || find().Name != "" {
		t.Errorf("still there: %v", err)
	}

	power := filepath.Join(t.TempDir(), "power.toml")
	os.WriteFile(power, []byte("[[action]]\nid = \"x\"\nsay = [\"y\"]\n"), 0o644)
	if _, err := Add(power); err == nil {
		t.Error("an added block took a built-in's name")
	}
}

func TestAddedCannotLeaveTheCage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "focus.toml")
	for _, extra := range []string{`undo = "restart the computer"`, `steps = ["restart the computer"]`} {
		text := "[[action]]\nid = \"focus\"\nname = \"Focus\"\ncmd = \"true\"\n" + extra + "\n"
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Add(file); err == nil {
			t.Errorf("%s was accepted", extra)
		}
	}
}

// The website offers these for "nzlauncher blocks add".
func TestWebsiteBlocks(t *testing.T) {
	files, _ := filepath.Glob("../../web/blocks/*.toml")
	listed, _ := filepath.Glob("../../web/out/listed/*.toml") // web/index.py fetches these
	files = append(files, listed...)
	if len(files) == 0 {
		t.Fatal("no blocks in web/blocks")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, file := range files {
		if _, err := Inspect(file); err != nil {
			t.Error(err)
		}
	}
}
