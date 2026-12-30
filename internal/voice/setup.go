package voice

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tuklu/nZlauncher/internal/config"
)

// The models are Telegram's TinyASR, Apache-2.0, at one revision.
const modelsURL = "https://huggingface.co/TelegramMessenger/TinyASR/resolve/0b8ad96c026b90e3d47e20fa2b3d7b0c87a68239/models/"

// model is a file as it is stored; it is downloaded gzipped, and size and
// sha256 are the download's.
type model struct {
	file   string
	size   int64
	sha256 string
}

var (
	speech = model{"en-ru-uk.tzf", 33400935, "5215d4e6c90b9c119f1267862d83833ba5b6ea9c28c5df4ebefe4265e26f2f53"}
	// tells speech from silence
	speechEnds = model{"silero_vad.onnx", 1936861, "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13"}
)

func dir() string { return filepath.Join(config.DataDir(), "voice") }

func (m model) path() string { return filepath.Join(dir(), m.file) }

func (m model) missing() bool {
	_, err := os.Stat(m.path())
	return err != nil
}

// Setup downloads the models that are not here yet, saying what and how big
// on out first.
func Setup(out io.Writer) error {
	return setup(modelsURL, out)
}

func setup(from string, out io.Writer) error {
	for _, m := range []model{speechEnds, speech} {
		if !m.missing() {
			fmt.Fprintf(out, "%s is already there\n", m.path())
			continue
		}
		url := from + m.file + ".gz"
		fmt.Fprintf(out, "downloading %s (%.1f MB) to %s\n", url, float64(m.size)/1e6, m.path())
		if err := m.download(url); err != nil {
			return fmt.Errorf("%s: %w", m.file, err)
		}
	}
	return nil
}

// download unpacks the model next to its place and moves it there only when
// the checksum is right.
func (m model) download(url string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}
	if err := os.MkdirAll(dir(), 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir(), m.file+".*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	sum := sha256.New()
	// no more than the pinned size, whatever the server sends
	packed := io.TeeReader(io.LimitReader(resp.Body, m.size), sum)
	unpacked, err := gzip.NewReader(packed)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, unpacked); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, packed); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != m.sha256 {
		return fmt.Errorf("the download is not the file expected (sha256 %s, not %s), nothing was kept", got, m.sha256)
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), m.path())
}
