package voice

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// TakeTurn makes this process the one that listens until done is called. When
// another one already does, first is false and that one is told to finish with
// what it has heard, so a second press of the key means "that was it".
func TakeTurn() (done func(), first bool) {
	path := filepath.Join(runtimeDir(), "nzlauncher-listen.pid")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}, true
	}
	if syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		defer file.Close()
		text, _ := os.ReadFile(path)
		if pid, err := strconv.Atoi(string(text)); err == nil && pid > 1 {
			syscall.Kill(pid, syscall.SIGINT)
		}
		return nil, false
	}
	file.Truncate(0)
	fmt.Fprint(file, os.Getpid())
	return func() { file.Close() }, true
}

func runtimeDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return dir
	}
	return fmt.Sprintf("/run/user/%d", os.Getuid())
}
