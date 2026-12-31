package vault

import (
	"bytes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// A Log is a file that grows a line at a time. Every line is sealed by
// itself, so adding one does not rewrite the rest. The first line is the
// header, which says how the key is made and is authenticated with each line,
// and a sealed word that tells a wrong key before it is written with.
type Log struct {
	Header string
	header []byte
	aead   cipher.AEAD
}

const logMagic = "nzlog1"

var lineText = base64.RawStdEncoding

// NewLog starts a log with the key src holds, making one when there is none.
func NewLog(src Source) (*Log, error) {
	secret, err := src.Secret(true)
	if err != nil {
		return nil, err
	}
	header := make([]byte, headerSize)
	copy(header, logMagic)
	header[len(logMagic)] = src.derivation()
	if _, err := rand.Read(header[len(logMagic)+1:]); err != nil {
		return nil, err
	}
	log, err := logWith(secret, header)
	if err != nil {
		return nil, err
	}
	check, err := log.Seal([]byte(logMagic))
	if err != nil {
		return nil, err
	}
	log.Header = lineText.EncodeToString(header) + "." + check
	return log, nil
}

// OpenLog reads on from the first line of a log NewLog started.
func OpenLog(first string, src Source) (*Log, error) {
	start, check, _ := strings.Cut(first, ".")
	header, err := lineText.DecodeString(start)
	if err != nil || len(header) != headerSize || !bytes.HasPrefix(header, []byte(logMagic)) {
		return nil, errors.New("not an encrypted log")
	}
	if header[len(logMagic)] != src.derivation() {
		return nil, fmt.Errorf("the log was encrypted for another kind of key than %s", src)
	}
	secret, err := src.Secret(false)
	if err != nil {
		return nil, err
	}
	log, err := logWith(secret, header)
	if err != nil {
		return nil, err
	}
	if _, err := log.Open([]byte(check)); err != nil {
		return nil, wrongKey(src)
	}
	log.Header = first
	return log, nil
}

func logWith(secret, header []byte) (*Log, error) {
	aead, err := newAEAD(secret, header)
	if err != nil {
		return nil, err
	}
	return &Log{header: header, aead: aead}, nil
}

// Seal encrypts one line, without its newline.
func (l *Log) Seal(plain []byte) (string, error) {
	nonce := make([]byte, l.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return lineText.EncodeToString(l.aead.Seal(nonce, nonce, plain, l.header)), nil
}

// Open decrypts what Seal wrote.
func (l *Log) Open(line []byte) ([]byte, error) {
	sealed, err := lineText.DecodeString(string(line))
	if err != nil || len(sealed) < l.aead.NonceSize() {
		return nil, ErrWrongKey
	}
	n := l.aead.NonceSize()
	plain, err := l.aead.Open(nil, sealed[:n], sealed[n:], l.header)
	if err != nil {
		return nil, ErrWrongKey
	}
	return plain, nil
}

// Wipe overwrites a plain file before removing it. On a copy-on-write
// filesystem (btrfs) or an SSD the old blocks may survive.
func Wipe(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		f.Write(make([]byte, info.Size()))
		f.Sync()
		f.Close()
	}
	return os.Remove(path)
}
