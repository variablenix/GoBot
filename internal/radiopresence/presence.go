// Package radiopresence defines the small, player-independent radio report
// exchanged by local players and GoBot. It does not handle audio or scrobbles.
package radiopresence

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultDir = "data/radio-presence"
	MaxReport  = 2048
	MaxAge     = 20 * time.Second
)

type Report struct {
	Playing bool   `json:"playing"`
	Station string `json:"station,omitempty"`
	Title   string `json:"title,omitempty"`
	Artist  string `json:"artist,omitempty"`
}

func Decode(raw []byte) (Report, error) {
	if len(raw) > MaxReport || !utf8.Valid(raw) {
		return Report{}, errors.New("invalid radio report size or encoding")
	}
	var wire struct {
		Playing *bool  `json:"playing"`
		Station string `json:"station"`
		Title   string `json:"title"`
		Artist  string `json:"artist"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil || wire.Playing == nil {
		return Report{}, errors.New("invalid radio report")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return Report{}, errors.New("expected a single radio report")
	}
	return validate(Report{*wire.Playing, wire.Station, wire.Title, wire.Artist})
}

func validate(r Report) (Report, error) {
	for _, f := range []struct {
		field *string
		limit int
	}{{&r.Station, 160}, {&r.Title, 320}, {&r.Artist, 200}} {
		field, limit := f.field, f.limit
		if len(*field) > limit || !utf8.ValidString(*field) ||
			strings.Contains(*field, "://") || strings.ContainsFunc(*field, unicode.IsControl) {
			return Report{}, errors.New("invalid radio text field")
		}
		*field = strings.TrimSpace(*field)
	}
	if (r.Playing && r.Station == "") || (!r.Playing && (r.Station != "" || r.Title != "" || r.Artist != "")) {
		return Report{}, errors.New("radio station does not match playback state")
	}
	return r, nil
}

// Scope is bound by the operator/SSH receiver, not by the reporting player.
// Its hashed filename cannot be used to traverse the local report directory.
type Scope struct{ file string }

func AccountScope(network, account string) (Scope, error) {
	network = strings.ToLower(strings.TrimSpace(network))
	account = strings.ToLower(strings.TrimSpace(account))
	for _, component := range []string{network, account} {
		if component == "" || component == "*" || len(component) > 128 ||
			!utf8.ValidString(component) || strings.ContainsFunc(component, unicode.IsControl) {
			return Scope{}, errors.New("radio reporting requires a network and authenticated account")
		}
	}
	sum := sha256.Sum256([]byte(network + "\x00" + account))
	return Scope{file: hex.EncodeToString(sum[:]) + ".json"}, nil
}

// Write publishes one snapshot atomically. Only the operator or a trusted
// receiver with filesystem access can publish. The file's server-side mtime
// is the freshness clock, so clients cannot supply or extend the timestamp.
func Write(dir string, scope Scope, update Report) error {
	if dir == "" || scope.file == "" {
		return errors.New("missing radio report scope or directory")
	}
	update, err := validate(update)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("radio report directory must be private (mode 0700)")
	}
	tmp, err := os.CreateTemp(dir, ".presence-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	enc := json.NewEncoder(tmp)
	enc.SetEscapeHTML(false)
	writeErr := enc.Encode(update)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, scope.file))
}

// Read returns found=false for a missing or expired report. An explicit,
// fresh playing=false report is found and should override other sources.
func Read(dir string, scope Scope, now time.Time) (Report, bool, error) {
	if dir == "" || scope.file == "" {
		return Report{}, false, nil
	}
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	defer root.Close()
	dirInfo, err := root.Stat(".")
	if err != nil || dirInfo.Mode().Perm()&0o077 != 0 {
		return Report{}, false, errors.New("radio report directory must be private (mode 0700)")
	}
	info, err := root.Lstat(scope.file)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > MaxReport {
		return Report{}, false, errors.New("radio report is not a bounded private file")
	}
	f, err := root.Open(scope.file)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, false, nil
	}
	if err != nil {
		return Report{}, false, err
	}
	defer f.Close()
	// Stat the opened file, not the pathname; a publisher may have atomically
	// replaced it since Lstat. A materially future mtime is not trustworthy.
	info, err = f.Stat()
	if err != nil {
		return Report{}, false, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > MaxReport {
		return Report{}, false, errors.New("radio report is not a bounded private file")
	}
	if age := now.Sub(info.ModTime()); age >= MaxAge || age < -2*time.Second {
		return Report{}, false, nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxReport+1))
	if err != nil {
		return Report{}, false, err
	}
	r, err := Decode(raw)
	return r, err == nil, err
}
