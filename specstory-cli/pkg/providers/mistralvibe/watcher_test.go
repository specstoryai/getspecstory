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
