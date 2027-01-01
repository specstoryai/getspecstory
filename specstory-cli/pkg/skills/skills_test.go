package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/internal/testutil"
)

func TestSanitizeName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"already kebab", "my-skill", "my-skill"},
		{"spaces and caps", "My Cool Skill", "my-cool-skill"},
		{"path traversal", "../../etc/passwd", "etc-passwd"},
		{"keeps dots and underscores", "a.b_c", "a.b_c"},
		{"trims leading/trailing punctuation", "--weird--", "weird"},
		{"empty falls back", "///", "unnamed-skill"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SanitizeName(tt.in); got != tt.want {
				t.Errorf("SanitizeName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// TestInstallAndRemove_ProjectScope verifies the full disk round-trip for a project install:
// the canonical SKILL.md is written and a symlink is created into a detected agent's dir,
// and removeSkillFromDisk cleans both up.
func TestInstallAndRemove_ProjectScope(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("XDG_STATE_HOME", "") // force ~/.agents/.skill-lock.json path

	project := filepath.Join(home, "proj")
	// claude-code is non-universal (.claude/skills); its config root must exist for a
	// project install to materialize the symlink.
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	claude, ok := FindAgent("claude-code")
	if !ok {
		t.Fatal("claude-code agent not in registry")
	}

	res, err := installSkillToDisk("My Skill", "# body\n", false, project, []Agent{claude})
	if err != nil {
		t.Fatalf("install: %v", err)
	}

	canonical := filepath.Join(project, ".agents", "skills", "my-skill", "SKILL.md")
	if _, err := os.Stat(canonical); err != nil {
		t.Errorf("canonical SKILL.md missing: %v", err)
	}
	link := filepath.Join(project, ".claude", "skills", "my-skill")
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("agent symlink missing: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("expected a symlink at %s", link)
	}
	// The symlink must resolve to the canonical SKILL.md.
	if _, err := os.Stat(filepath.Join(link, "SKILL.md")); err != nil {
		t.Errorf("symlink does not resolve to skill content: %v", err)
	}
	if len(res.agents) != 1 || res.agents[0] != "claude-code" {
		t.Errorf("agents = %v, want [claude-code]", res.agents)
	}

	// Now remove and confirm both locations are gone.
	entry := LockEntry{Scope: "project", ProjectPath: project, Agents: []string{"claude-code"}, CanonicalPath: res.canonicalDir}
	if err := removeSkillFromDisk("My Skill", entry); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("symlink not removed: %v", err)
	}
	if _, err := os.Stat(res.canonicalDir); !os.IsNotExist(err) {
		t.Errorf("canonical dir not removed: %v", err)
	}
}

// TestInstall_ProjectSkipsUndetectedAgent verifies a project install does NOT create an
// agent's config tree when the user isn't using that agent in the project.
func TestInstall_ProjectSkipsUndetectedAgent(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	project := filepath.Join(home, "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}

	windsurf, _ := FindAgent("windsurf") // .windsurf/skills, not present in project
	res, err := installSkillToDisk("skill", "# body", false, project, []Agent{windsurf})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if len(res.skipped) != 1 || res.skipped[0] != "windsurf" {
		t.Errorf("skipped = %v, want [windsurf]", res.skipped)
	}
	if _, err := os.Stat(filepath.Join(project, ".windsurf")); !os.IsNotExist(err) {
		t.Errorf(".windsurf should not have been created")
	}
}

// TestLockRoundTripPreservesForeignEntries ensures we never clobber entries or top-level
// keys written by the npx skills CLI when we add a SpecStory entry.
func TestLockRoundTripPreservesForeignEntries(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("XDG_STATE_HOME", "")

	// Seed a lock file as npx skills would write it: a foreign skill + a "dismissed" key.
	seed := `{
  "version": 3,
  "skills": {
    "their-skill": {"source": "owner/repo", "sourceType": "github", "sourceUrl": "https://x", "skillFolderHash": "abc", "installedAt": "t", "updatedAt": "t"}
  },
  "dismissed": {"findSkillsPrompt": true},
  "lastSelectedAgents": ["claude-code"]
}`
	lockDir := filepath.Join(home, ".agents")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, ".skill-lock.json"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	// Add our entry.
	if err := upsertLockEntry("ours", LockEntry{Source: sourceTypeSpecStory, SourceType: sourceTypeSpecStory, Scope: "global"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(lockDir, ".skill-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("reparse: %v", err)
	}
	// Foreign top-level keys preserved.
	if _, ok := doc["dismissed"]; !ok {
		t.Error("dismissed key was dropped")
	}
	if _, ok := doc["lastSelectedAgents"]; !ok {
		t.Error("lastSelectedAgents key was dropped")
	}

	// Both skills present; only ours is SpecStory-owned.
	ours, err := specStoryLockEntries()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ours["ours"]; !ok {
		t.Error("our entry missing")
	}
	if _, ok := ours["their-skill"]; ok {
		t.Error("foreign entry wrongly classified as SpecStory-owned")
	}

	entry, ok, _ := getLockEntry("their-skill")
	if !ok || entry.SourceType != "github" {
		t.Errorf("foreign entry corrupted: %+v", entry)
	}
}

// TestLockWipesOldVersion mirrors npx skills' behavior: a pre-v3 lock is treated as empty.
func TestLockWipesOldVersion(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("XDG_STATE_HOME", "")
	lockDir := filepath.Join(home, ".agents")
	_ = os.MkdirAll(lockDir, 0o755)
	_ = os.WriteFile(filepath.Join(lockDir, ".skill-lock.json"),
		[]byte(`{"version": 2, "skills": {"old": {"sourceType":"github"}}}`), 0o644)

	lf, err := readLock()
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.Skills) != 0 {
		t.Errorf("expected old-version lock to be wiped, got %d skills", len(lf.Skills))
	}
}

func TestResolveTargets(t *testing.T) {
	e := NewEngine(t.TempDir())

	got, err := e.resolveTargets([]string{"claude-code", "codex"})
	if err != nil {
		t.Fatalf("resolveTargets: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("got %d targets, want 2", len(got))
	}

	if _, err := e.resolveTargets([]string{"not-an-agent"}); err == nil {
		t.Error("expected error for unknown agent")
	}
}

// TestEngineAgents verifies the agent list reflects on-disk detection.
func TestEngineAgents(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	// Make only claude-code detectable.
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}

	agents := NewEngine(home).Agents()
	var claudeDetected, foundCursor bool
	for _, a := range agents {
		if a.DisplayName == "" {
			t.Errorf("agent %q missing display name", a.Name)
		}
		if a.Name == "claude-code" {
			claudeDetected = a.Detected
		}
		if a.Name == "cursor" {
			foundCursor = true
			if a.Detected {
				t.Error("cursor should not be detected with an empty HOME")
			}
		}
	}
	if !claudeDetected {
		t.Error("claude-code should be detected when ~/.claude exists")
	}
	if !foundCursor {
		t.Error("expected cursor in the agent registry")
	}
}

func TestUniversalAgentDetection(t *testing.T) {
	codex, _ := FindAgent("codex")
	if !codex.Universal() {
		t.Error("codex should be a universal agent (.agents/skills)")
	}
	claude, _ := FindAgent("claude-code")
	if claude.Universal() {
		t.Error("claude-code should not be universal (.claude/skills)")
	}
}

// TestAntigravityDetection guards the one subtle part of the Antigravity row: it shares the
// ~/.gemini root with the separately-registered Gemini CLI, so detection must key off the
// antigravity-cli subtree and the two agents must never detect each other.
func TestAntigravityDetection(t *testing.T) {
	tests := []struct {
		name            string
		mkdir           string // dir to create under HOME, "" for none
		wantAntigravity bool
		wantGemini      bool
	}{
		{"neither installed", "", false, false},
		{"gemini only", filepath.Join(".gemini"), false, true},
		{"antigravity installed", filepath.Join(".gemini", "antigravity-cli"), true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			testutil.SetHome(t, home)
			if tt.mkdir != "" {
				if err := os.MkdirAll(filepath.Join(home, tt.mkdir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			antigravity, ok := FindAgent("antigravity")
			if !ok {
				t.Fatal("antigravity missing from the registry")
			}
			gemini, _ := FindAgent("gemini")
			if got := antigravity.Detected(); got != tt.wantAntigravity {
				t.Errorf("antigravity Detected() = %v, want %v", got, tt.wantAntigravity)
			}
			if got := gemini.Detected(); got != tt.wantGemini {
				t.Errorf("gemini Detected() = %v, want %v", got, tt.wantGemini)
			}
		})
	}
}

// TestInstallAndRemove_GlobalScopeUniversalAgents covers the global-install rule for universal
// agents: one whose global store differs from the canonical ~/.agents/skills (Antigravity) gets
// a real link there, while one whose global store IS the canonical dir (Cline) must not be
// linked into itself.
func TestInstallAndRemove_GlobalScopeUniversalAgents(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)

	antigravity, _ := FindAgent("antigravity")
	cline, _ := FindAgent("cline")
	res, err := installSkillToDisk("skill", "# body", true, "", []Agent{antigravity, cline})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if len(res.skipped) != 0 {
		t.Errorf("skipped = %v, want none", res.skipped)
	}
	if len(res.agents) != 2 {
		t.Errorf("agents = %v, want both", res.agents)
	}

	// Antigravity reads ~/.gemini/config/skills globally, so the skill must be readable there.
	linked := filepath.Join(home, ".gemini", "config", "skills", "skill", "SKILL.md")
	body, err := os.ReadFile(linked)
	if err != nil {
		t.Fatalf("antigravity global link not readable: %v", err)
	}
	if string(body) != "# body" {
		t.Errorf("linked SKILL.md = %q, want %q", body, "# body")
	}

	// Cline's global store is the canonical dir itself; it must survive untouched.
	canonical := filepath.Join(home, ".agents", "skills", "skill")
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Errorf("canonical dir damaged by self-link: %v", err)
	}

	entry := LockEntry{Scope: "global", Agents: []string{"antigravity", "cline"}, CanonicalPath: canonical}
	if err := removeSkillFromDisk("skill", entry); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".gemini", "config", "skills", "skill")); !os.IsNotExist(err) {
		t.Errorf("antigravity global link not removed: %v", err)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Errorf("canonical dir not removed: %v", err)
	}
}

// TestMistralVibeRow pins the row to the npx skills registry: its canonical name, the shared
// global store, and detection through VIBE_HOME.
func TestMistralVibeRow(t *testing.T) {
	home := t.TempDir()
	testutil.SetHome(t, home)
	vibeHome := filepath.Join(home, "custom-vibe")
	t.Setenv("VIBE_HOME", vibeHome)
	agent, ok := FindAgent("mistral-vibe")
	if !ok {
		t.Fatal("mistral-vibe missing from the registry")
	}
	if !agent.Universal() || agent.GlobalDir != filepath.Join(home, ".agents", "skills") {
		t.Errorf("Universal() = %v, GlobalDir = %q", agent.Universal(), agent.GlobalDir)
	}
	if agent.Detected() {
		t.Error("detected before VIBE_HOME exists")
	}
	if err := os.MkdirAll(vibeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if !agent.Detected() {
		t.Error("not detected through VIBE_HOME")
	}
}
