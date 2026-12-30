// Package voice turns speech into text on this machine: a recorder that is
// already installed writes to nzlauncher-voice, which runs the model and
// prints what it hears. The sound only passes through a pipe between the two.
package voice

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const helper = "nzlauncher-voice"

// The helper stops by itself within 30 s of sound; this is for a microphone
// that gives none.
const longest = 35 * time.Second

// ErrNothing is silence, or sound with no words in it.
var ErrNothing = errors.New("heard nothing")

// Listen records until the speaker has finished or ctx is done, and returns
// what was said. soFar gets "" once it listens, then the words as they come,
// which may still change.
func Listen(ctx context.Context, soFar func(string)) (string, error) {
	helperPath, err := findHelper()
	if err != nil {
		return "", err
	}
	if speech.missing() || speechEnds.missing() {
		return "", errors.New("no speech model yet, run: nzlauncher voice setup")
	}
	recorder, err := findRecorder()
	if err != nil {
		return "", err
	}

	sound, microphone, err := os.Pipe()
	if err != nil {
		return "", err
	}
	// open until the end, so a recorder that fails did so by itself
	defer sound.Close()
	var recorderSays, helperSays bytes.Buffer
	recorder.Stdout, recorder.Stderr = microphone, &recorderSays
	recognizer := exec.Command(helperPath, speech.path(), speechEnds.path(), "en")
	recognizer.Stdin, recognizer.Stderr = sound, &helperSays
	// Ctrl+C reaches this process only, which then lets them finish
	recorder.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	recognizer.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	lines, err := recognizer.StdoutPipe()
	if err != nil {
		microphone.Close()
		return "", err
	}
	err = recorder.Start()
	microphone.Close()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	stopRecording := context.AfterFunc(ctx, func() { kill(recorder) })
	defer stopRecording()
	if err := recognizer.Start(); err != nil {
		kill(recorder)
		recorder.Wait()
		return "", err
	}

	soFar("")
	text := follow(bufio.NewScanner(lines), soFar)
	helperErr := recognizer.Wait()
	kill(recorder)
	recorder.Wait()
	switch {
	case helperErr != nil:
		return "", fmt.Errorf("%s: %s", helper, cmp.Or(lastLine(helperSays.String()), helperErr.Error()))
	case text != "":
		return text, nil
	case recorder.ProcessState.ExitCode() > 0:
		return "", fmt.Errorf("%s: %s", filepath.Base(recorder.Path), cmp.Or(lastLine(recorderSays.String()), recorder.ProcessState.String()))
	}
	return "", ErrNothing
}

// kill takes the whole group, a recorder can be a script around another.
func kill(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

// follow reads the helper to its last word, which it returns without the full
// stop a sentence gets and a query does not have.
func follow(lines *bufio.Scanner, soFar func(string)) string {
	text := ""
	for lines.Scan() {
		var line struct{ Partial, Final string }
		if json.Unmarshal(lines.Bytes(), &line) != nil {
			continue
		}
		if line.Partial != "" {
			soFar(line.Partial)
		}
		text = strings.TrimRight(line.Final, " .,!?…")
	}
	return text
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.TrimPrefix(lines[len(lines)-1], helper+": ")
}

// The helper lives next to this binary or on PATH, like nzlauncher-gtk.
func findHelper() (string, error) {
	if self, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(self), helper)
		if _, err := os.Stat(sibling); err == nil {
			return sibling, nil
		}
	}
	path, err := exec.LookPath(helper)
	if err != nil {
		return "", errors.New("listening needs " + helper + " on PATH, build it with voice/build.sh from the nzlauncher source")
	}
	return path, nil
}

// findRecorder is a command that writes the default microphone to stdout as
// 16 kHz mono s16le.
func findRecorder() (*exec.Cmd, error) {
	if path, err := exec.LookPath("pw-record"); err == nil {
		args := []string{"--rate", "16000", "--channels", "1", "--format", "s16"}
		// from PipeWire 1.4 stdout gets a header unless told not to, before it there was no --raw
		if help, _ := exec.Command(path, "--help").CombinedOutput(); bytes.Contains(help, []byte("--raw")) {
			args = append(args, "--raw")
		}
		return exec.Command(path, append(args, "-")...), nil
	}
	if path, err := exec.LookPath("parecord"); err == nil {
		return exec.Command(path, "--raw", "--rate=16000", "--channels=1", "--format=s16le", "--latency-msec=50"), nil
	}
	if path, err := exec.LookPath("arecord"); err == nil {
		return exec.Command(path, "-q", "-t", "raw", "-r", "16000", "-c", "1", "-f", "S16_LE"), nil
	}
	return nil, errors.New("listening needs pw-record, parecord or arecord")
}
