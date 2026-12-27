package mistralvibe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVibeHome_Default(t *testing.T) {
	t.Setenv(envVibeHome, "")
	home, err := vibeHome()
	if err != nil {
		t.Fatal(err)
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(userHome, ".vibe")
	if home != want {
		t.Errorf("vibeHome() = %q, want %q", home, want)
	}
}

func TestVibeHome_Override(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(envVibeHome, tmp)
	home, err := vibeHome()
	if err != nil {
		t.Fatal(err)
	}
	if home != tmp {
		t.Errorf("vibeHome() = %q, want %q", home, tmp)
	}
}

func TestVibeSessionsRoot(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(envVibeHome, tmp)
	root, err := vibeSessionsRoot()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(tmp, "logs", "session", "unified")
	if root != want {
		t.Errorf("vibeSessionsRoot() = %q, want %q", root, want)
	}
}

func TestJournalFiles(t *testing.T) {
	dir := fixtureSessionDir(t)
	files, err := journalFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("journalFiles() returned %d files, want 1", len(files))
	}
	if filepath.Base(files[0]) != "0000000000000001.jsonl" {
		t.Errorf("journal file = %q, want 0000000000000001.jsonl", filepath.Base(files[0]))
	}
}

func TestJournalFiles_MissingDir(t *testing.T) {
	files, err := journalFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("journalFiles() on empty dir returned %d files, want 0", len(files))
	}
}

func TestSessionDirsInProject(t *testing.T) {
	writeFixtureStore(t)
	dirs, err := sessionDirsInProject("/home/user/project")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 {
		t.Fatalf("sessionDirsInProject() returned %d dirs, want 1", len(dirs))
	}
	if filepath.Base(dirs[0]) != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("session dir = %q", filepath.Base(dirs[0]))
	}
}

func TestSessionDirsInProject_OtherProject(t *testing.T) {
	writeFixtureStore(t)
	dirs, err := sessionDirsInProject("/some/other/project")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 0 {
		t.Errorf("sessionDirsInProject() returned %d dirs for other project, want 0", len(dirs))
	}
}

func TestFindSessionDir(t *testing.T) {
	writeFixtureStore(t)
	dir, err := findSessionDir("/home/user/project", "11111111-2222-3333-4444-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	if dir == "" {
		t.Fatal("findSessionDir returned empty path")
	}
	if filepath.Base(dir) != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("findSessionDir = %q", dir)
	}
}

func TestFindSessionDir_NotFound(t *testing.T) {
	writeFixtureStore(t)
	dir, err := findSessionDir("/home/user/project", "nonexistent-session")
	if err != nil {
		t.Fatal(err)
	}
	if dir != "" {
		t.Errorf("findSessionDir = %q, want empty for unknown session", dir)
	}
}

func TestFindSessionDir_WrongProject(t *testing.T) {
	writeFixtureStore(t)
	dir, err := findSessionDir("/some/other/project", "11111111-2222-3333-4444-555555555555")
	if err != nil {
		t.Fatal(err)
	}
	if dir != "" {
		t.Errorf("findSessionDir = %q, want empty for wrong project", dir)
	}
}

func TestListSessionDirs_EmptyRoot(t *testing.T) {
	t.Setenv(envVibeHome, t.TempDir())
	dirs, err := listSessionDirs()
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 0 {
		t.Errorf("listSessionDirs() returned %d dirs, want 0", len(dirs))
	}
}

// swapCase returns s with every ASCII letter's case flipped, to build a
// differently-cased spelling of a real directory name.
func swapCase(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z':
			b[i] = c - 'a' + 'A'
		case c >= 'A' && c <= 'Z':
			b[i] = c - 'A' + 'a'
		}
	}
	return string(b)
}

// A project reached through a differently-cased spelling of a real directory
// must still resolve its sessions: the local root's spelling is canonicalized
// at the boundary rather than compared case-insensitively.
func TestSessionDirsInProject_DifferentlyCasedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv(envVibeHome, home)
	parent := t.TempDir()
	real := filepath.Join(parent, "MyProject")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	seedSession(t, home, fixtureSessionID, real)

	alt := filepath.Join(parent, swapCase("MyProject"))
	if _, err := os.Stat(alt); err != nil {
		// Case-sensitive filesystem: the two spellings are genuinely different
		// directories and must not match, so there is nothing to assert here.
		t.Skipf("filesystem is case-sensitive (%s): %v", alt, err)
	}

	dirs, err := sessionDirsInProject(alt)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 {
		t.Errorf("sessionDirsInProject(%q) returned %d dirs, want 1 via the canonicalized match", alt, len(dirs))
	}
}

func TestCwdMatchesCandidate(t *testing.T) {
	candidates := []string{"/home/user/project"}
	if !cwdMatchesCandidate("/home/user/project", candidates) {
		t.Error("exact match should succeed")
	}
	if cwdMatchesCandidate("/home/user/other", candidates) {
		t.Error("different path should not match")
	}
	if cwdMatchesCandidate("", candidates) {
		t.Error("empty cwd should not match")
	}
}

func TestToolBaseName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"file_system.read_file", "read_file"},
		{"file_system.bash", "bash"},
		{"bash", "bash"},
		{"web_search.open_url", "open_url"},
		{"a.b.c", "c"},
	}
	for _, tt := range tests {
		if got := toolBaseName(tt.in); got != tt.want {
			t.Errorf("toolBaseName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestClassifyToolType(t *testing.T) {
	tests := []struct {
		name, want string
	}{
		{"file_system.read_file", "read"},
		{"file_system.write_file", "write"},
		{"file_system.edit", "write"},
		{"file_system.bash", "shell"},
		{"file_system.grep", "search"},
		{"web_search.open_url", "read"},
		{"web_search.web_search", "search"},
		{"todo", "task"},
		{"some_unknown_tool", "unknown"},
	}
	for _, tt := range tests {
		if got := classifyToolType(tt.name); got != tt.want {
			t.Errorf("classifyToolType(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestExtractActionID(t *testing.T) {
	tests := []struct {
		entryID, want string
	}{
		{"assistant-f8232fcf-b23e-5f5e-927f-40a6fe8e7353", "f8232fcf-b23e-5f5e-927f-40a6fe8e7353"},
		{"reasoning-f8232fcf-b23e-5f5e-927f-40a6fe8e7353-0", "f8232fcf-b23e-5f5e-927f-40a6fe8e7353"},
		{"rs-18f4f179223b1aaf", ""},
		{"effect-a725ab68-dec1-52ba-9a9a-c45dc3f38961", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := extractActionID(tt.entryID); got != tt.want {
			t.Errorf("extractActionID(%q) = %q, want %q", tt.entryID, got, tt.want)
		}
	}
}

func TestIsoFromMillis(t *testing.T) {
	if got := isoFromMillis(0); got != "" {
		t.Errorf("isoFromMillis(0) = %q, want empty", got)
	}
	got := isoFromMillis(1768471800000)
	if got == "" {
		t.Error("isoFromMillis(1768471800000) returned empty")
	}
	// 1768471800000 ms = 2026-01-15T10:10:00Z
	if got != "2026-01-15T10:10:00Z" {
		t.Errorf("isoFromMillis(1768471800000) = %q, want 2026-01-15T10:10:00Z", got)
	}
}
