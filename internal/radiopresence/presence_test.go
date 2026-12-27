package radiopresence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReportsAreScopedPrivateAtomicAndFresh(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reports")
	owner, err := AccountScope("ouch", "Listener")
	if err != nil {
		t.Fatal(err)
	}
	same, _ := AccountScope("OUCH", "listener")
	if owner != same {
		t.Fatal("account routing is not case-insensitive")
	}
	active := Report{Playing: true, Station: "Example Jazz", Title: "Example Tune"}
	if err := Write(dir, owner, active); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := Read(dir, same, time.Now()); err != nil || !ok || got != active {
		t.Fatalf("read %v %v %v", got, ok, err)
	}
	for _, accounts := range [][2]string{{"other-network", "listener"}, {"ouch", "someone-else"}} {
		scope, _ := AccountScope(accounts[0], accounts[1])
		if _, ok, err := Read(dir, scope, time.Now()); ok || err != nil {
			t.Fatal("report was visible outside its network and account")
		}
	}
	for _, account := range []string{"", "*", "user\x00other"} {
		if _, err := AccountScope("ouch", account); err == nil {
			t.Fatalf("allowed unauthenticated or malformed account %q", account)
		}
	}
	if _, ok, err := Read(dir, same, time.Now().Add(MaxAge)); ok || err != nil {
		t.Fatal("stale report was returned")
	}
	if _, ok, err := Read(dir, same, time.Now().Add(-time.Minute)); ok || err != nil {
		t.Fatal("future report was returned")
	}
	if err := Write(dir, owner, Report{}); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := Read(dir, same, time.Now()); err != nil || !ok || got != (Report{}) {
		t.Fatal("explicit stopped state did not replace the track")
	}
	items, err := os.ReadDir(dir)
	if err != nil || len(items) != 1 || items[0].Name() != owner.file {
		t.Fatal("report update left staging files behind")
	}
}

func TestRadioReportValidation(t *testing.T) {
	for _, raw := range []string{
		`{}`, `null`, `{"playing":null}`, `{"playing":false,"station":"stale"}`,
		`{"playing":true,"station":" "}`, `{"playing":true,"station":"line\nbreak"}`,
		`{"playing":true,"station":"https://example.test/stream"}`,
		`{"playing":true,"station":"Jazz","account":"someone-else"}`,
		`{"playing":true,"station":"Jazz","url":"http://example.test"}`,
		`{"playing":true,"station":"Jazz"}{}`, strings.Repeat("x", MaxReport+1),
	} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Errorf("accepted invalid input of length %d", len(raw))
		}
	}
	if got, err := Decode([]byte(`{"playing":true,"station":" Example Jazz "}`)); err != nil || got.Station != "Example Jazz" {
		t.Fatalf("valid report=%v err=%v", got, err)
	}
}

func TestReportsRejectSymlinksAndNonPrivatePaths(t *testing.T) {
	scope, _ := AccountScope("ouch", "listener")
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "status")
	if err := os.WriteFile(outside, []byte(`{"playing":true,"station":"Not my station"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, scope.file)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Read(dir, scope, time.Now()); ok || err == nil {
		t.Fatal("read a symlink as a presence file")
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, scope, Report{Playing: true, Station: "Jazz"}); err == nil {
		t.Fatal("wrote a report into a non-private directory")
	}
}
