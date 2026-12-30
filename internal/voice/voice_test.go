package voice

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakes is a PATH with only these scripts, and the English model in place.
func fakes(t *testing.T, scripts map[string]string) {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n[ \"$1\" = --help ] && exit\nPATH=/usr/bin:/bin\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(dir(), 0o755)
	for _, file := range []string{"en-ru-uk.tzf", "silero_vad.onnx"} {
		if err := os.WriteFile(filepath.Join(dir(), file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	// a script around another program, which has to go too
	microphone = "yes sound; true"
	hears      = `read -r sound
echo '{"partial":"Turn off"}'
echo '{"final":"Turn off the \"wifi\"."}'`
)

func TestListen(t *testing.T) {
	fakes(t, map[string]string{"pw-record": microphone, helper: hears})
	var partials []string
	text, err := Listen(context.Background(), func(s string) { partials = append(partials, s) })
	if err != nil || text != `Turn off the "wifi"` {
		t.Errorf("heard %q, %v", text, err)
	}
	if !slices.Equal(partials, []string{"", "Turn off"}) {
		t.Errorf("on the way %q", partials)
	}
}

func TestListenWithoutPipeWire(t *testing.T) {
	fakes(t, map[string]string{"arecord": microphone, helper: hears})
	if text, err := Listen(context.Background(), func(string) {}); err != nil || text == "" {
		t.Errorf("heard %q, %v", text, err)
	}
}

func TestStoppedEarlyKeepsWhatWasSaid(t *testing.T) {
	fakes(t, map[string]string{"pw-record": microphone, helper: `cat >/dev/null
echo '{"final":"Lock the screen."}'`})
	ctx, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer stop()
	if text, err := Listen(ctx, func(string) {}); err != nil || text != "Lock the screen" {
		t.Errorf("heard %q, %v", text, err)
	}
}

func TestListenSaysWhatIsWrong(t *testing.T) {
	silent := `cat >/dev/null; echo '{"final":""}'`
	for name, c := range map[string]struct {
		scripts map[string]string
		want    string
	}{
		"no helper":      {map[string]string{"pw-record": microphone}, "voice/build.sh"},
		"no recorder":    {map[string]string{helper: hears}, "pw-record, parecord or arecord"},
		"recorder fails": {map[string]string{"pw-record": "echo 'no such device' >&2; exit 1", helper: silent}, "pw-record: no such device"},
		"helper fails":   {map[string]string{"pw-record": microphone, helper: "echo 'nzlauncher-voice: bad model' >&2; exit 1"}, "nzlauncher-voice: bad model"},
		"nothing said":   {map[string]string{"pw-record": "exit 0", helper: silent}, ErrNothing.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			fakes(t, c.scripts)
			text, err := Listen(context.Background(), func(string) {})
			if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "\n") {
				t.Errorf("%q, %v, want an error with %q", text, err, c.want)
			}
		})
	}
}

func TestListenWithoutTheModel(t *testing.T) {
	fakes(t, map[string]string{"pw-record": microphone, helper: hears})
	os.Remove(speech.path())
	if _, err := Listen(context.Background(), func(string) {}); err == nil || !strings.HasSuffix(err.Error(), "run: nzlauncher voice setup") {
		t.Errorf("%v, want what to run", err)
	}
}

func TestSecondListenEndsTheFirst(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	defer signal.Stop(interrupted)
	done, first := TakeTurn()
	if !first {
		t.Fatal("nobody else is listening")
	}
	if _, first := TakeTurn(); first {
		t.Error("two listen at once")
	}
	select {
	case <-interrupted:
	case <-time.After(time.Second):
		t.Error("the first one was not told to finish")
	}
	done()
	if done, first := TakeTurn(); !first {
		t.Error("still taken")
	} else {
		done()
	}
}

func TestSetupKeepsOnlyTheModelItExpects(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	w.Write([]byte("the model"))
	w.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(packed.Bytes()) }))
	defer server.Close()

	sum := sha256.Sum256(packed.Bytes())
	good := model{"good.tzf", int64(packed.Len()), hex.EncodeToString(sum[:])}
	if err := good.download(server.URL); err != nil {
		t.Fatal(err)
	}
	if text, _ := os.ReadFile(good.path()); string(text) != "the model" {
		t.Errorf("stored %q", text)
	}

	// a server that sends something else for a pinned model
	var out bytes.Buffer
	if err := setup(server.URL+"/", &out); err == nil {
		t.Error("a wrong download was accepted")
	}
	if !strings.Contains(out.String(), "silero_vad.onnx.gz (1.9 MB)") {
		t.Errorf("said only %q", out.String())
	}
	if files, _ := os.ReadDir(dir()); len(files) != 1 {
		t.Errorf("left behind: %v", files)
	}
}
