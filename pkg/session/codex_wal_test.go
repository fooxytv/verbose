package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Codex's databases are in WAL mode: what a running thread writes lands in the
// -wal file, and the database's own mtime only moves when SQLite checkpoints,
// which on a real machine was minutes apart. A poll that looked at the
// database alone left a working session showing its last checkpoint — on
// pidash, an agent eight minutes into a turn read as idle since 08:42:51,
// which was the database's mtime to the second.
func TestCodexMtimeSeesAWriteStillInTheWAL(t *testing.T) {
	dir := t.TempDir()
	checkpoint := time.Date(2026, 12, 30, 8, 42, 51, 0, time.UTC)
	touch := func(name string, at time.Time) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	touch("state_5.sqlite", checkpoint.Add(-time.Hour))
	touch("thread_history_1.sqlite", checkpoint)

	got, ok := codexMtime(dir)
	if !ok || !got.Equal(checkpoint) {
		t.Fatalf("with no WAL, mtime = %v, %v; want the history database's %v", got, ok, checkpoint)
	}

	// The thread carries on; only the WAL moves.
	running := checkpoint.Add(8 * time.Minute)
	touch("thread_history_1.sqlite-wal", running)
	got, ok = codexMtime(dir)
	if !ok || !got.Equal(running) {
		t.Fatalf("with a newer history WAL, mtime = %v, %v; want %v", got, ok, running)
	}

	// The metadata database has a WAL too: a rename or a new thread lands there.
	renamed := running.Add(time.Minute)
	touch("state_5.sqlite-wal", renamed)
	got, ok = codexMtime(dir)
	if !ok || !got.Equal(renamed) {
		t.Fatalf("with a newer state WAL, mtime = %v, %v; want %v", got, ok, renamed)
	}

	// A WAL beside a generation Codex migrated away from is not this home's
	// data, however recent.
	touch("thread_history_0.sqlite", checkpoint.Add(-time.Hour))
	touch("thread_history_0.sqlite-wal", renamed.Add(time.Hour))
	got, ok = codexMtime(dir)
	if !ok || !got.Equal(renamed) {
		t.Fatalf("an old generation's WAL moved the mtime to %v, want %v", got, renamed)
	}
}
