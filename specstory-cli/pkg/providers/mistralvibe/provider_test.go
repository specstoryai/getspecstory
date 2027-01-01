package mistralvibe

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// fixtureSessionDir returns the path to the checked-in sample session directory.
func fixtureSessionDir(t *testing.T) string {
	t.Helper()
	return filepath.Join("testdata", "session-3.2.8", "11111111-2222-3333-4444-555555555555")
}

// writeFixtureStore copies the fixture session into a temp Vibe home and
// returns the temp home, so tests can point VIBE_HOME at it.
func writeFixtureStore(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	src := fixtureSessionDir(t)
	dst := filepath.Join(home, "logs", "session", "unified", "11111111-2222-3333-4444-555555555555")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyDir(src, dst); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envVibeHome, home)
	return home
}

// seedSession copies the checked-in fixture session into home under sessionID,
// rewriting the recorded working directory to cwd so project scoping matches,
// and returns the session directory. The home is NOT pointed at by VIBE_HOME
// here; callers set that themselves.
func seedSession(t *testing.T, home, sessionID, cwd string) string {
	t.Helper()
	dst := filepath.Join(home, "logs", "session", "unified", sessionID)
	if err := copyDir(fixtureSessionDir(t), dst); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(dst, "meta.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	meta["session_id"] = sessionID
	if env, ok := meta["environment"].(map[string]any); ok {
		env["working_directory"] = cwd
	}
	for _, key := range []string{"origin_directory", "repository_root", "checkout_root"} {
		meta[key] = cwd
	}
	out, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(metaPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		srcPath := filepath.Join(src, e.Name())
		dstPath := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dstPath, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func TestBuildCheckErrorMessage(t *testing.T) {
	tests := []struct {
		name      string
		errorType string
		command   string
		isCustom  bool
		stderr    string
		mustHave  []string
	}{
		{
			name:      "not_found default command suggests install",
			errorType: spi.CheckErrorNotFound,
			command:   "vibe",
			isCustom:  false,
			mustHave:  []string{"Mistral Vibe CLI was not found", "PATH", "Install"},
		},
		{
			name:      "not_found custom command echoes provided path",
			errorType: spi.CheckErrorNotFound,
			command:   "/opt/foo",
			isCustom:  true,
			mustHave:  []string{"Mistral Vibe CLI was not found", "/opt/foo"},
		},
		{
			name:      "permission_denied names binary",
			errorType: spi.CheckErrorPermissionDenied,
			command:   "/usr/local/bin/vibe",
			mustHave:  []string{"permissions", "/usr/local/bin/vibe"},
		},
		{
			name:      "unclassified failure includes stderr verbatim",
			errorType: spi.CheckErrorUnknown,
			command:   "vibe",
			stderr:    "vibe: bad runtime, no biscuit",
			mustHave:  []string{"vibe --version", "vibe: bad runtime, no biscuit"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildCheckErrorMessage(tt.errorType, tt.command, tt.isCustom, tt.stderr)
			for _, want := range tt.mustHave {
				if !strings.Contains(got, want) {
					t.Errorf("buildCheckErrorMessage missing %q\nfull message:\n%s", want, got)
				}
			}
		})
	}
}

func TestProvider_SupportsReconstruction(t *testing.T) {
	p := NewProvider()
	if p.SupportsReconstruction() {
		t.Error("SupportsReconstruction() = true, want false (journal store cannot be synthesized)")
	}
	if _, err := p.ReconstructSession(&schema.SessionData{}, spi.ReconstructOptions{}); !errors.Is(err, spi.ErrReconstructionUnsupported) {
		t.Errorf("ReconstructSession error = %v, want ErrReconstructionUnsupported", err)
	}
	if _, err := p.NativeSessionPath("/tmp/project", "file.jsonl"); !errors.Is(err, spi.ErrReconstructionUnsupported) {
		t.Errorf("NativeSessionPath error = %v, want ErrReconstructionUnsupported", err)
	}
}

func TestCheck_CustomCommandArgsPassedToVersionProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixture is POSIX-only")
	}

	tmp := t.TempDir()
	script := filepath.Join(tmp, "vibe-wrapper.sh")
	content := "#!/bin/sh\n" +
		"if [ \"$1\" != \"--ok\" ]; then\n" +
		"  echo \"missing required launcher arg\" >&2\n" +
		"  exit 2\n" +
		"fi\n" +
		"if [ \"$2\" != \"--version\" ]; then\n" +
		"  echo \"missing version flag\" >&2\n" +
		"  exit 3\n" +
		"fi\n" +
		"echo \"vibe 3.2.8\"\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	p := NewProvider()
	res := p.Check(script + " --ok")
	if !res.Success {
		t.Fatalf("Check failed: %s", res.ErrorMessage)
	}
	if res.Version != "vibe 3.2.8" {
		t.Fatalf("version = %q, want %q", res.Version, "vibe 3.2.8")
	}
}

func TestCheckVersionStreamsAndFailures(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable fixtures")
	}
	for _, tt := range []struct {
		name, script, version string
		success               bool
	}{
		{"stderr", "echo 3.2.8 >&2", "3.2.8", true},
		{"stdout preferred", "echo 3.2.8; echo diagnostic >&2", "3.2.8", true},
		{"empty", "exit 0", "unknown", true},
		{"failure", "echo failure >&2; exit 7", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "vibe wrapper")
			if err := os.WriteFile(path, []byte("#!/bin/sh\n"+tt.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			p := NewProvider()
			res := p.Check(`"` + path + `"`)
			if res.Success != tt.success {
				t.Fatalf("Check success = %v, want %v (message: %s)", res.Success, tt.success, res.ErrorMessage)
			}
			if tt.success && res.Version != tt.version {
				t.Fatalf("version = %q, want %q", res.Version, tt.version)
			}
			if !tt.success && res.ErrorMessage == "" {
				t.Fatal("failed check has no explanation")
			}
		})
	}
}

func TestParseVibeRunCommand(t *testing.T) {
	t.Run("default command no resume", func(t *testing.T) {
		cmd, args := parseVibeRunCommand("", "")
		if cmd != "vibe" {
			t.Errorf("cmd = %q, want %q", cmd, "vibe")
		}
		if len(args) != 0 {
			t.Errorf("args = %v, want empty", args)
		}
	})
	t.Run("default command with resume", func(t *testing.T) {
		cmd, args := parseVibeRunCommand("", "session-123")
		if cmd != "vibe" {
			t.Errorf("cmd = %q, want %q", cmd, "vibe")
		}
		if len(args) != 2 || args[0] != "--resume" || args[1] != "session-123" {
			t.Errorf("args = %v, want [--resume session-123]", args)
		}
	})
	t.Run("custom command with args and resume", func(t *testing.T) {
		cmd, args := parseVibeRunCommand("vibe --model large", "session-456")
		if cmd != "vibe" {
			t.Errorf("cmd = %q, want %q", cmd, "vibe")
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--model large") {
			t.Errorf("args = %v, want to contain --model large", args)
		}
		if !strings.Contains(joined, "--resume session-456") {
			t.Errorf("args = %v, want to contain --resume session-456", args)
		}
	})
}
