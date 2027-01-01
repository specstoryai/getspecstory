package mistralvibe

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// envVibeHome overrides the Vibe home directory (sessions live under
// <dir>/logs/session/unified/). Mirrors Vibe's own $VIBE_HOME resolution.
const envVibeHome = "VIBE_HOME"

// vibeHome returns the Vibe home directory, honoring the VIBE_HOME override.
func vibeHome() (string, error) {
	if custom := strings.TrimSpace(os.Getenv(envVibeHome)); custom != "" {
		return expandTilde(custom)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("vibe: cannot resolve home dir: %w", err)
	}
	return filepath.Join(home, ".vibe"), nil
}

// expandTilde expands a leading "~/" to the user's home directory.
func expandTilde(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("vibe: cannot resolve home dir: %w", err)
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

// vibeSessionsRoot returns the directory under which Vibe stores all sessions
// (<vibe home>/logs/session/unified). It does not require the directory to exist.
func vibeSessionsRoot() (string, error) {
	home, err := vibeHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "logs", "session", "unified"), nil
}

// sessionMeta is the subset of meta.json fields the provider needs for project
// scoping, identity, and labeling.
type sessionMeta struct {
	SessionID   string `json:"session_id"`
	StartTime   string `json:"start_time"`
	EndTime     string `json:"end_time"`
	Title       string `json:"title"`
	OriginDir   string `json:"origin_directory"`
	Repository  string `json:"repository_root"`
	Environment struct {
		WorkingDirectory string `json:"working_directory"`
	} `json:"environment"`
	Config struct {
		ActiveModel string `json:"active_model"`
		ModelName   string `json:"model_name"`
	} `json:"config"`

	raw json.RawMessage // the file as read, for the debug export
}

// readSessionMeta reads and parses the meta.json of the session directory dir.
func readSessionMeta(dir string) (*sessionMeta, error) {
	path := filepath.Join(dir, "meta.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var meta sessionMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("vibe: parsing %s: %w", path, err)
	}
	meta.raw = data
	return &meta, nil
}

// metaCwd returns the working directory recorded in the session metadata,
// preferring environment.working_directory and falling back to
// origin_directory.
func metaCwd(meta *sessionMeta) string {
	if meta == nil {
		return ""
	}
	if meta.Environment.WorkingDirectory != "" {
		return meta.Environment.WorkingDirectory
	}
	return meta.OriginDir
}

// metaModel returns the model recorded in the session metadata.
func metaModel(meta *sessionMeta) string {
	if meta == nil {
		return ""
	}
	if meta.Config.ActiveModel != "" {
		return meta.Config.ActiveModel
	}
	return meta.Config.ModelName
}

// projectCandidates returns the canonical local root first, then the original
// absolute spelling as a lookup alias for sessions recorded through a symlink.
func projectCandidates(projectPath string) ([]string, error) {
	cwd := strings.TrimSpace(projectPath)
	if cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("vibe: cannot get working dir: %w", err)
		}
		cwd = wd
	}
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return nil, fmt.Errorf("vibe: cannot resolve %s: %w", cwd, err)
	}
	canonical, err := spi.GetCanonicalPath(abs)
	if err != nil {
		return nil, fmt.Errorf("vibe: canonicalizing project path %s: %w", abs, err)
	}
	candidates := []string{canonical}
	if abs != canonical {
		candidates = append(candidates, abs)
	}
	return candidates, nil
}

// cwdMatchesCandidate reports whether a session's recorded cwd matches one of
// the project's candidate working-directory forms. The recorded path is compared
// as recorded, never resolved against today's disk: the directory may be gone
// or replaced. Windows paths ignore case.
func cwdMatchesCandidate(cwd string, candidates []string) bool {
	if cwd == "" {
		return false
	}
	for _, c := range candidates {
		if cwd == c || (filepath.VolumeName(c) != "" && strings.EqualFold(cwd, c)) {
			return true
		}
	}
	return false
}

// listSessionDirs lists all session directories under the Vibe sessions root.
// Returns an empty slice (no error) if the root does not exist.
func listSessionDirs() ([]string, error) {
	root, err := vibeSessionsRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("vibe: reading sessions root %s: %w", root, err)
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dirs = append(dirs, filepath.Join(root, e.Name()))
	}
	sort.Strings(dirs)
	return dirs, nil
}

// sessionDirsInProject returns the session directories whose recorded working
// directory matches the given project path.
func sessionDirsInProject(projectPath string) ([]string, error) {
	candidates, err := projectCandidates(projectPath)
	if err != nil {
		return nil, err
	}
	dirs, err := listSessionDirs()
	if err != nil {
		return nil, err
	}
	var matched []string
	for _, dir := range dirs {
		meta, err := readSessionMeta(dir)
		if err != nil {
			slog.Debug("vibe: skipping session dir with unreadable meta.json", "dir", dir, "error", err)
			continue
		}
		if cwdMatchesCandidate(metaCwd(meta), candidates) {
			matched = append(matched, dir)
		}
	}
	return matched, nil
}

// findSessionDir locates the session directory with the given ID within the
// project's sessions. Returns "" if not found.
func findSessionDir(projectPath, sessionID string) (string, error) {
	dirs, err := sessionDirsInProject(projectPath)
	if err != nil {
		return "", err
	}
	for _, dir := range dirs {
		if filepath.Base(dir) == sessionID {
			return dir, nil
		}
		meta, err := readSessionMeta(dir)
		if err == nil && meta.SessionID == sessionID {
			return dir, nil
		}
	}
	return "", nil
}

// journalFiles returns the journal JSONL files of a session directory, ordered
// by filename (which is the sequence order — journal files rotate to higher
// zero-padded sequence numbers). Returns an empty slice if none exist.
func journalFiles(sessionDir string) ([]string, error) {
	journalDir := filepath.Join(sessionDir, "journal")
	entries, err := os.ReadDir(journalDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("vibe: reading journal dir %s: %w", journalDir, err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		files = append(files, filepath.Join(journalDir, e.Name()))
	}
	sort.Strings(files)
	return files, nil
}
