package portable

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var percent = regexp.MustCompile(`(\d+)%`)

// VolumeNow is the output volume in percent.
func VolumeNow() (int, bool) {
	if out, err := exec.Command("wpctl", "get-volume", "@DEFAULT_AUDIO_SINK@").Output(); err == nil {
		if fields := strings.Fields(string(out)); len(fields) > 1 {
			v, err := strconv.ParseFloat(fields[1], 64)
			return int(v*100 + 0.5), err == nil
		}
	}
	out, err := exec.Command("pactl", "get-sink-volume", "@DEFAULT_SINK@").Output()
	m := percent.FindSubmatch(out)
	if err != nil || m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(string(m[1]))
	return n, err == nil
}

// BrightnessNow is the backlight in percent; a monitor over DDC is too slow
// to ask.
func BrightnessNow() (int, bool) {
	found, _ := filepath.Glob("/sys/class/backlight/*")
	if len(found) == 0 {
		return 0, false
	}
	read := func(name string) int {
		text, _ := os.ReadFile(filepath.Join(found[0], name))
		n, _ := strconv.Atoi(strings.TrimSpace(string(text)))
		return n
	}
	most := read("max_brightness")
	if most == 0 {
		return 0, false
	}
	return (read("brightness")*100 + most/2) / most, true
}
