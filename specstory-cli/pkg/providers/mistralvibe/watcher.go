package mistralvibe

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

var (
	watcherMutex    sync.Mutex // serializes start/stop and configuration for the next run
	activeWatcher   *vibeWatcher
	watcherCallback func(*spi.AgentChatSession)
	watcherDebugRaw bool
)

const (
	// Coalesce a burst before parsing its final record; reconciliation also
	// catches writes missed while a synchronous consumer was saving the
	// previous update.
	vibeDebounceDelay     = 100 * time.Millisecond
	vibeReconcileInterval = 2 * time.Second
)

// Directory registration is separate from event delivery so virtual-time tests
// can keep all watcher operations inside their synctest bubble.
type vibeDirectoryWatcher interface {
	Add(string) error
	Remove(string) error
	WatchList() []string
	Close() error
}

// vibeWatcher owns one run's state. Only its worker reads or changes stamps
// and pending paths, so parsing, delivery and the final sweep cannot overtake
// each other.
type vibeWatcher struct {
	fs         vibeDirectoryWatcher
	root       string   // sessions root (<vibe home>/logs/session/unified)
	candidates []string // project path candidates for filtering
	callback   func(*spi.AgentChatSession)
	debugRaw   bool
	stamps     map[string]fileStamp // session dir -> signature of its files
	pending    map[string]time.Time // session dir -> debounce deadline
	watched    map[string]bool      // directories currently registered with fs
	cancel     context.CancelFunc
	done       chan struct{}
	wg         sync.WaitGroup
	err        error // published by closing done, after the final callback has returned
}

type fileStamp struct {
	size  int64
	mtime time.Time
}

// SetWatcherCallback sets the callback for the next watcher run.
func SetWatcherCallback(callback func(*spi.AgentChatSession)) {
	watcherMutex.Lock()
	defer watcherMutex.Unlock()
	watcherCallback = callback
}

// ClearWatcherCallback releases the callback configured for the next run.
func ClearWatcherCallback() { SetWatcherCallback(nil) }

// SetWatcherDebugRaw configures debug output for the next watcher run.
func SetWatcherDebugRaw(debugRaw bool) {
	watcherMutex.Lock()
	defer watcherMutex.Unlock()
	watcherDebugRaw = debugRaw
}

// StopWatcher waits for the worker's final scan and every synchronous save.
func StopWatcher() {
	watcherMutex.Lock()
	w := activeWatcher
	watcherMutex.Unlock()
	stopWatcher(w)
}

func stopWatcher(w *vibeWatcher) {
	if w == nil {
		return
	}
	watcherMutex.Lock()
	w.cancel()
	watcherMutex.Unlock()
	w.wg.Wait()
	watcherMutex.Lock()
	if activeWatcher == w {
		activeWatcher = nil
	}
	watcherMutex.Unlock()
}

// WatchForProjectDir establishes the baseline and filesystem watch before
// returning, so an immediately launched agent cannot outrun watcher startup.
func WatchForProjectDir(projectPath string) error {
	_, err := startProjectWatcher(projectPath)
	return err
}

func startProjectWatcher(projectPath string) (*vibeWatcher, error) {
	watcherMutex.Lock()
	defer watcherMutex.Unlock()
	if activeWatcher != nil {
		return nil, fmt.Errorf("vibe: a session watcher is already running")
	}
	root, err := vibeSessionsRoot()
	if err != nil {
		return nil, err
	}
	candidates, err := projectCandidates(projectPath)
	if err != nil {
		return nil, err
	}
	fs, err := spi.NewFSWatcher()
	if err != nil {
		return nil, fmt.Errorf("vibe: creating file watcher: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &vibeWatcher{
		fs: fs, root: root, candidates: candidates,
		callback: watcherCallback, debugRaw: watcherDebugRaw,
		stamps: make(map[string]fileStamp), pending: make(map[string]time.Time),
		watched: make(map[string]bool), cancel: cancel, done: make(chan struct{}),
	}
	// Baseline first: a write that lands while the watches are being registered
	// then differs from it, and the worker's opening reconciliation emits it.
	if err := w.recordBaseline(); err != nil {
		cancel()
		_ = fs.Close()
		return nil, err
	}
	if err := w.ensureWatch(); err != nil {
		cancel()
		_ = fs.Close()
		return nil, err
	}
	activeWatcher = w
	w.wg.Go(func() {
		defer close(w.done)
		defer func() { _ = fs.Close() }()
		w.err = w.run(ctx, fs.Events, fs.Errors)
		if w.err != nil {
			slog.Error("WatchAgent: vibe session watcher failed", "projectPath", projectPath, "error", w.err)
		}
	})
	return w, nil
}

// ensureWatch registers the sessions root and the journal directory of every
// recently active project session. An older session needs no watch: the
// periodic reconciliation notices when it is resumed. Missing ancestors are followed until an
// existing directory is found.
func (w *vibeWatcher) ensureWatch() error {
	if err := w.watchDir(w.root); err != nil {
		return err
	}
	dirs, err := listSessionDirs()
	if err != nil {
		return err
	}
	cutoff := spi.WatchWindowCutoff(time.Now())
	for _, dir := range dirs {
		meta, err := readSessionMeta(dir)
		if err != nil || !cwdMatchesCandidate(metaCwd(meta), w.candidates) {
			continue
		}
		journalDir := filepath.Join(dir, "journal")
		if stamp, err := sessionStamp(dir); err != nil || stamp.mtime.Before(cutoff) {
			if w.watched[journalDir] {
				_ = w.fs.Remove(journalDir)
				delete(w.watched, journalDir)
			}
			continue
		}
		if err := w.watchDir(journalDir); err != nil {
			slog.Debug("vibe: cannot watch journal dir", "dir", dir, "error", err)
		}
	}
	return nil
}

// watchDir registers dir with the filesystem watcher, following the nearest
// existing ancestor when dir does not exist yet.
func (w *vibeWatcher) watchDir(dir string) error {
	target := dir
	for {
		info, err := os.Stat(target)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("vibe: watch path is not a directory: %s", target)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("vibe: inspecting watch directory %s: %w", target, err)
		}
		parent := filepath.Dir(target)
		if parent == target {
			return fmt.Errorf("vibe: no existing watch ancestor for %s", dir)
		}
		target = parent
	}
	if w.watched[target] {
		return nil
	}
	if err := w.fs.Add(target); err != nil {
		return fmt.Errorf("vibe: watching directory %s: %w", target, err)
	}
	w.watched[target] = true
	slog.Info("WatchAgent: watching vibe directory", "path", target, "targetPath", dir)
	return nil
}

// recordBaseline snapshots the current stamps of every project session
// so pre-existing history is not republished on startup.
func (w *vibeWatcher) recordBaseline() error {
	dirs, err := listSessionDirs()
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		meta, err := readSessionMeta(dir)
		if err != nil || !cwdMatchesCandidate(metaCwd(meta), w.candidates) {
			continue
		}
		stamp, err := sessionStamp(dir)
		if err != nil {
			return err
		}
		w.stamps[dir] = stamp
	}
	return nil
}

// sessionStamp returns the combined size and newest mtime of the files that
// decide a session's content: its metadata, the CURRENT checkpoint pointer, and
// the journal. Checkpoint files are immutable and reached through CURRENT, so
// they need no stamp of their own.
func sessionStamp(sessionDir string) (fileStamp, error) {
	files, err := journalFiles(sessionDir)
	if err != nil {
		return fileStamp{}, err
	}
	files = append(files, filepath.Join(sessionDir, "meta.json"), filepath.Join(sessionDir, "CURRENT"))
	var stamp fileStamp
	for _, path := range files {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue // not checkpointed yet, or rotated away since the listing
		}
		if err != nil {
			return fileStamp{}, err
		}
		stamp.size += info.Size()
		if info.ModTime().After(stamp.mtime) {
			stamp.mtime = info.ModTime()
		}
	}
	return stamp, nil
}

// run is the watcher's event loop.
func (w *vibeWatcher) run(ctx context.Context, events <-chan fsnotify.Event, watchErrors <-chan error) (err error) {
	// The last write may still be in the kernel's event queue at process exit.
	// A final on-disk scan, on this same worker, also flushes debounced updates.
	defer func() { err = errors.Join(err, w.reconcile()) }()
	if err := w.reconcile(); err != nil {
		return err
	}
	debounce := time.NewTicker(vibeDebounceDelay)
	defer debounce.Stop()
	reconcile := time.NewTicker(vibeReconcileInterval)
	defer reconcile.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-events:
			if !ok {
				return fmt.Errorf("vibe: filesystem event stream closed")
			}
			w.handleEvent(event)
		case watchErr, ok := <-watchErrors:
			if !ok {
				return fmt.Errorf("vibe: filesystem error stream closed")
			}
			if !errors.Is(watchErr, fsnotify.ErrEventOverflow) {
				return fmt.Errorf("vibe: filesystem watcher: %w", watchErr)
			}
			slog.Warn("WatchAgent: vibe filesystem events overflowed; reconciling sessions", "error", watchErr)
			if err := w.reconcile(); err != nil {
				return err
			}
		case now := <-debounce.C:
			due := false
			for _, deadline := range w.pending {
				if !now.Before(deadline) {
					due = true
					break
				}
			}
			if due {
				if err := w.reconcileDue(now); err != nil {
					return err
				}
			}
		case <-reconcile.C:
			if err := w.ensureWatch(); err != nil {
				return err
			}
			if err := w.reconcileDue(time.Now()); err != nil {
				return err
			}
		}
	}
}

// handleEvent routes a filesystem event to the affected session directory.
func (w *vibeWatcher) handleEvent(event fsnotify.Event) {
	if !event.Has(fsnotify.Create) && !event.Has(fsnotify.Write) {
		return
	}
	// A new session directory appeared under the root: adopt it.
	if filepath.Dir(event.Name) == w.root {
		if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
			meta, err := readSessionMeta(event.Name)
			if err == nil && cwdMatchesCandidate(metaCwd(meta), w.candidates) {
				_ = w.watchDir(filepath.Join(event.Name, "journal"))
				w.pending[event.Name] = time.Now().Add(vibeDebounceDelay)
			}
		}
		return
	}
	// A journal file changed: queue its session directory for reconciliation.
	if strings.HasSuffix(event.Name, ".jsonl") && filepath.Base(filepath.Dir(event.Name)) == "journal" {
		sessionDir := filepath.Dir(filepath.Dir(event.Name))
		w.pending[sessionDir] = time.Now().Add(vibeDebounceDelay)
	}
}

// reconcile ignores debounce deadlines for startup adoption and shutdown.
func (w *vibeWatcher) reconcile() error { return w.reconcileDue(time.Time{}) }

func (w *vibeWatcher) reconcileDue(now time.Time) error {
	dirs, err := listSessionDirs()
	if err != nil {
		return err
	}
	present := make(map[string]bool, len(dirs))
	for _, dir := range dirs {
		present[dir] = true
		if deadline, pending := w.pending[dir]; pending && !now.IsZero() && now.Before(deadline) {
			continue
		}
		delete(w.pending, dir)
		meta, err := readSessionMeta(dir)
		if err != nil {
			continue
		}
		if !cwdMatchesCandidate(metaCwd(meta), w.candidates) {
			continue
		}
		stamp, err := sessionStamp(dir)
		if err != nil {
			return err
		}
		if previous, seen := w.stamps[dir]; seen && previous == stamp {
			continue
		}
		w.emitSession(dir, stamp)
	}
	// Prune disappeared sessions so a long watch does not retain an
	// ever-growing catalog.
	for dir := range w.stamps {
		if !present[dir] {
			delete(w.stamps, dir)
		}
	}
	for dir := range w.pending {
		if !present[dir] {
			delete(w.pending, dir)
		}
	}
	return nil
}

// emitSession parses the session directory and delivers it via the callback.
func (w *vibeWatcher) emitSession(dir string, stamp fileStamp) {
	chat, err := parseToAgentSession(dir, w.candidates[0], w.debugRaw)
	if err != nil {
		// Leave the previous stamp in place for a partially written session so
		// reconciliation can retry even if no further filesystem event arrives.
		slog.Debug("WatchAgent: vibe session is not ready", "dir", dir, "error", err)
		return
	}
	w.stamps[dir] = stamp
	if chat == nil {
		return // no conversation yet; the next write changes the stamp
	}
	spi.DeliverSession(providerName, w.callback, chat)
}
