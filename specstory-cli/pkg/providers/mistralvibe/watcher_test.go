package mistralvibe

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// fakeDirWatcher records registrations without a real fsnotify descriptor, so
// the watcher's decision logic is tested without timing-dependent events.
type fakeDirWatcher struct{ added []string }

func (f *fakeDirWatcher) Add(s string) error    { f.added = append(f.added, s); return nil }
func (f *fakeDirWatcher) Remove(s string) error { return nil }
func (f *fakeDirWatcher) WatchList() []string   { return f.added }
func (f *fakeDirWatcher) Close() error          { return nil }

// newTestWatcher builds a vibeWatcher over the store named by VIBE_HOME without
// starting its event loop, so tests drive recordBaseline/reconcileDue directly.
func newTestWatcher(t *testing.T, projectPath string, cb func(*spi.AgentChatSession)) *vibeWatcher {
	t.Helper()
	root, err := vibeSessionsRoot()
	if err != nil {
		t.Fatal(err)
	}
	candidates, err := projectCandidates(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	return &vibeWatcher{
		fs:         &fakeDirWatcher{},
		root:       root,
		candidates: candidates,
		callback:   cb,
		stamps:     make(map[string]fileStamp),
		pending:    make(map[string]time.Time),
		watched:    make(map[string]bool),
		done:       make(chan struct{}),
	}
}

// canonicalTempDir returns a temp dir spelled as Vibe would record it.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	dir, err := spi.GetCanonicalPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// touchJournal appends a byte to a session's journal so its on-disk signature
// (combined size) changes, simulating a write the watcher must notice.
func touchJournal(t *testing.T, sessionDir string) {
	t.Helper()
	files, err := journalFiles(sessionDir)
	if err != nil || len(files) == 0 {
		t.Fatalf("no journal files in %s: %v", sessionDir, err)
	}
	f, err := os.OpenFile(files[0], os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
}

// A session unchanged since the baseline is not republished merely because the
// watcher started or reconciled.
func TestWatcher_BaselineDoesNotRepublishUnchanged(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := t.TempDir()
	seedSession(t, home, fixtureSessionID, project)

	var delivered []string
	w := newTestWatcher(t, project, func(s *spi.AgentChatSession) { delivered = append(delivered, s.SessionID) })
	if err := w.recordBaseline(); err != nil {
		t.Fatal(err)
	}
	if err := w.reconcileDue(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 0 {
		t.Errorf("delivered %v for an unchanged session, want none", delivered)
	}
}

// A session written after the baseline is emitted on the next reconciliation.
func TestWatcher_ChangeAfterBaselineIsEmitted(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := t.TempDir()
	dir := seedSession(t, home, fixtureSessionID, project)

	var delivered []string
	w := newTestWatcher(t, project, func(s *spi.AgentChatSession) { delivered = append(delivered, s.SessionID) })
	if err := w.recordBaseline(); err != nil {
		t.Fatal(err)
	}
	touchJournal(t, dir)
	if err := w.reconcileDue(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 || delivered[0] != fixtureSessionID {
		t.Errorf("delivered %v, want exactly the changed session", delivered)
	}
}

// A session directory that arrives after startup is adopted and emitted even
// though it was absent from the baseline.
func TestWatcher_LateArrivingSessionIsAdopted(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := t.TempDir()

	var delivered []string
	w := newTestWatcher(t, project, func(s *spi.AgentChatSession) { delivered = append(delivered, s.SessionID) })
	if err := w.recordBaseline(); err != nil { // empty store
		t.Fatal(err)
	}
	seedSession(t, home, fixtureSessionID, project)
	if err := w.reconcileDue(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 || delivered[0] != fixtureSessionID {
		t.Errorf("delivered %v, want the late-arriving session", delivered)
	}
}

// The store is global (flat by UUID), so a session recorded for another project
// must never be emitted into this project's history.
func TestWatcher_OnlyProjectSessionsEmitted(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := t.TempDir()
	other := t.TempDir()
	mineDir := seedSession(t, home, fixtureSessionID, project)
	otherDir := seedSession(t, home, "22222222-3333-4444-5555-666666666666", other)

	var delivered []string
	w := newTestWatcher(t, project, func(s *spi.AgentChatSession) { delivered = append(delivered, s.SessionID) })
	if err := w.recordBaseline(); err != nil {
		t.Fatal(err)
	}
	touchJournal(t, mineDir)
	touchJournal(t, otherDir)
	if err := w.reconcileDue(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 || delivered[0] != fixtureSessionID {
		t.Errorf("delivered %v, want only this project's session", delivered)
	}
}

// watchDir follows the nearest existing ancestor when the target does not exist
// yet, so a store that has not been created is still watched.
func TestWatcher_WatchDirFollowsExistingAncestor(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	w := newTestWatcher(t, t.TempDir(), nil)
	fake := w.fs.(*fakeDirWatcher)

	existing := t.TempDir()
	deep := filepath.Join(existing, "a", "b", "c")
	if err := w.watchDir(deep); err != nil {
		t.Fatal(err)
	}
	if len(fake.added) != 1 || fake.added[0] != existing {
		t.Errorf("watched %v, want the nearest existing ancestor %s", fake.added, existing)
	}
}

// startTestWatcher runs the real watcher, event loop included.
func startTestWatcher(t *testing.T, project string) (*vibeWatcher, chan string) {
	t.Helper()
	delivered := make(chan string, 16)
	SetWatcherCallback(func(s *spi.AgentChatSession) { delivered <- s.SessionID })
	t.Cleanup(ClearWatcherCallback)
	w, err := startProjectWatcher(project)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopWatcher(w) })
	return w, delivered
}

// The running loop publishes a session created after startup, in a store that
// did not exist when the watcher started.
func TestWatcher_RunEmitsNewSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := canonicalTempDir(t)
	_, delivered := startTestWatcher(t, project)
	seedSession(t, home, fixtureSessionID, project)
	select {
	case id := <-delivered:
		if id != fixtureSessionID {
			t.Errorf("delivered %q", id)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the new session was never delivered")
	}
}

// Stopping drains a write that no event has reported yet, and stopping with
// nothing pending publishes nothing.
func TestWatcher_StopDrainsOnlyPendingWrites(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := canonicalTempDir(t)
	dir := seedSession(t, home, fixtureSessionID, project)

	w, delivered := startTestWatcher(t, project)
	stopWatcher(w)
	if len(delivered) != 0 {
		t.Fatalf("%d sessions delivered with nothing pending", len(delivered))
	}

	w, delivered = startTestWatcher(t, project)
	touchJournal(t, dir)
	stopWatcher(w)
	if len(delivered) != 1 {
		t.Errorf("%d sessions delivered at shutdown, want 1", len(delivered))
	}
}

// A title change touches only meta.json and must still be noticed.
func TestWatcher_MetadataChangeIsEmitted(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := canonicalTempDir(t)
	dir := seedSession(t, home, fixtureSessionID, project)
	var delivered int
	w := newTestWatcher(t, project, func(*spi.AgentChatSession) { delivered++ })
	if err := w.recordBaseline(); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(dir, "meta.json"), later, later); err != nil {
		t.Fatal(err)
	}
	if err := w.reconcile(); err != nil {
		t.Fatal(err)
	}
	if delivered != 1 {
		t.Errorf("delivered %d times, want 1", delivered)
	}
}

// A session that cannot be read is retried rather than marked as seen.
func TestWatcher_UnreadableSessionIsRetried(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := canonicalTempDir(t)
	dir := seedSession(t, home, fixtureSessionID, project)
	var delivered int
	w := newTestWatcher(t, project, func(*spi.AgentChatSession) { delivered++ })
	current := filepath.Join(dir, "CURRENT")
	if err := os.WriteFile(current, []byte(`{"generation":"missing"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := w.reconcile(); err != nil {
		t.Fatal(err)
	}
	if _, seen := w.stamps[dir]; seen || delivered != 0 {
		t.Fatalf("unreadable session was accepted (delivered %d)", delivered)
	}
	if err := os.Remove(current); err != nil {
		t.Fatal(err)
	}
	if err := w.reconcile(); err != nil {
		t.Fatal(err)
	}
	if delivered != 1 {
		t.Errorf("delivered %d times after recovery, want 1", delivered)
	}
}

// Only recently active sessions hold a filesystem watch.
func TestWatcher_OldSessionsAreNotWatched(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	project := canonicalTempDir(t)
	dir := seedSession(t, home, fixtureSessionID, project)
	w := newTestWatcher(t, project, nil)
	if err := w.ensureWatch(); err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(dir, "journal")
	if !w.watched[journal] {
		t.Fatal("an active session is not watched")
	}
	old := time.Now().AddDate(-1, 0, 0)
	for _, path := range []string{filepath.Join(dir, "meta.json"), filepath.Join(journal, "0000000000000001.jsonl")} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.ensureWatch(); err != nil {
		t.Fatal(err)
	}
	if w.watched[journal] {
		t.Error("an inactive session is still watched")
	}
}
