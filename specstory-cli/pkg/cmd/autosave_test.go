package cmd

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/cloud"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/utils"
)

// testCloudFlags returns bindings to fresh variables standing in for main's,
// preset to the values main would have resolved from the config file.
func testCloudFlags(noCloudSync, onlyCloudSync bool) CloudFlagBindings {
	return CloudFlagBindings{
		URL:           new(string),
		NoCloudSync:   &noCloudSync,
		OnlyCloudSync: &onlyCloudSync,
	}
}

// Every config-derived default reaches these commands through
// SessionFlagDefaults, so a flag registered with a hardcoded default silently
// ignores config.toml no matter what the user put there. That is exactly how
// output_dir came to be honored by run and sync but not by watch: markdown
// written during a watch landed in the project directory while the configured
// directory held a stale copy.
func TestSessionProcessingFlagDefaults(t *testing.T) {
	defaults := SessionFlagDefaults{
		LocalTimeZone:      true,
		OutputDir:          "/config/markdown",
		DebugDir:           "/config/debug",
		NoTelemetryPrompts: true,
		NoRedactSecrets:    true,
	}

	cloudFlags := testCloudFlags(true, true)
	commands := []struct {
		name string
		cmd  *cobra.Command
	}{
		{"watch", CreateWatchCommand(cloudFlags, defaults)},
		{"resume", CreateResumeCommand(cloudFlags, defaults)},
		{"search", CreateSearchCommand(cloudFlags, defaults)},
	}

	// Every config-derived flag, and the value it must carry.
	expected := map[string]string{
		"output-dir":           defaults.OutputDir,
		"debug-dir":            defaults.DebugDir,
		"local-time-zone":      "true",
		"no-telemetry-prompts": "true",
		"no-redact-secrets":    "true",
		"no-cloud-sync":        "true",
		"only-cloud-sync":      "true",
	}

	for _, command := range commands {
		t.Run(command.name, func(t *testing.T) {
			for flagName, want := range expected {
				flag := command.cmd.Flags().Lookup(flagName)
				if flag == nil {
					t.Errorf("%s does not register --%s", command.name, flagName)
					continue
				}
				if flag.DefValue != want {
					t.Errorf("%s --%s default = %q, want %q",
						command.name, flagName, flag.DefValue, want)
				}
			}
		})
	}
}

// An explicit flag still has to beat the configured default, matching the
// precedence run and sync have always had.
func TestSessionProcessingFlags_ExplicitFlagBeatsConfiguredDefault(t *testing.T) {
	watchCmd := CreateWatchCommand(testCloudFlags(false, false), SessionFlagDefaults{OutputDir: "/config/markdown"})

	if err := watchCmd.Flags().Set("output-dir", "/explicit/markdown"); err != nil {
		t.Fatalf("failed to set output-dir: %v", err)
	}

	got, err := watchCmd.Flags().GetString("output-dir")
	if err != nil {
		t.Fatalf("failed to read output-dir: %v", err)
	}
	if got != "/explicit/markdown" {
		t.Errorf("output-dir = %q, want the explicitly set value", got)
	}
}

// The root command decides whether to upload from main's variables, not from
// the command's own flags, so parsing a cloud flag must write through to them.
// When it did not, --no-cloud-sync was accepted and sessions uploaded anyway.
func TestSessionProcessingFlags_CloudFlagsReachBindings(t *testing.T) {
	commands := []struct {
		name   string
		create func(CloudFlagBindings, SessionFlagDefaults) *cobra.Command
	}{
		{"watch", CreateWatchCommand},
		{"resume", CreateResumeCommand},
		{"search", CreateSearchCommand},
	}
	tests := []struct {
		name       string
		configured bool // value both variables hold before parsing, as if from config
		args       []string
		wantNo     bool
		wantOnly   bool
	}{
		{"no flags", false, nil, false, false},
		{"no-cloud-sync", false, []string{"--no-cloud-sync"}, true, false},
		{"only-cloud-sync", false, []string{"--only-cloud-sync"}, false, true},
		// main can only reject the conflict if it sees both values.
		{"both", false, []string{"--no-cloud-sync", "--only-cloud-sync"}, true, true},
		{"explicit false beats config", true, []string{"--no-cloud-sync=false", "--only-cloud-sync=false"}, false, false},
	}

	for _, command := range commands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				cloudFlags := testCloudFlags(tt.configured, tt.configured)
				cmd := command.create(cloudFlags, SessionFlagDefaults{})
				if err := cmd.ParseFlags(tt.args); err != nil {
					t.Fatalf("ParseFlags(%v) failed: %v", tt.args, err)
				}
				if *cloudFlags.NoCloudSync != tt.wantNo {
					t.Errorf("NoCloudSync = %v, want %v", *cloudFlags.NoCloudSync, tt.wantNo)
				}
				if *cloudFlags.OnlyCloudSync != tt.wantOnly {
					t.Errorf("OnlyCloudSync = %v, want %v", *cloudFlags.OnlyCloudSync, tt.wantOnly)
				}
			})
		}
	}
}

// Turning local files off, by flag or by config, must keep the autosave these
// commands share from writing markdown. The setting used to be dropped before
// it got this far, so files kept appearing.
func TestAutosave_OnlyCloudSyncWritesNoMarkdown(t *testing.T) {
	// Uploads are off so the test can never reach the network, even when run
	// on a machine that is logged in.
	cloud.InitSyncManager(false)

	commands := []struct {
		name   string
		create func(CloudFlagBindings, SessionFlagDefaults) *cobra.Command
	}{
		{"watch", CreateWatchCommand},
		{"resume", CreateResumeCommand},
		{"search", CreateSearchCommand},
	}
	tests := []struct {
		name       string
		configured bool // local_sync turned off in config.toml
		args       []string
		wantFiles  int
	}{
		{"local files on", false, nil, 1},
		{"off by config", true, nil, 0},
		{"off by flag", false, []string{"--only-cloud-sync"}, 0},
	}

	for _, command := range commands {
		for _, tt := range tests {
			t.Run(command.name+"/"+tt.name, func(t *testing.T) {
				cmd := command.create(testCloudFlags(false, tt.configured), SessionFlagDefaults{})
				if err := cmd.ParseFlags(append([]string{"--no-stats"}, tt.args...)); err != nil {
					t.Fatalf("ParseFlags failed: %v", err)
				}
				outConfig, err := utils.SetupOutputConfig(t.TempDir(), t.TempDir())
				if err != nil {
					t.Fatalf("SetupOutputConfig failed: %v", err)
				}

				saved := false
				autosave := NewAutosaveCallback(AutosaveDeps{
					Ctx:        context.Background(),
					Config:     outConfig,
					Processing: ResolveProcessingOptions(cmd, true, false),
					OnSaved:    func(string, *spi.AgentChatSession, bool, int) { saved = true },
				})
				const created = "2026-01-02T03:04:05Z"
				autosave("claude", &spi.AgentChatSession{
					SessionID: "session-1",
					CreatedAt: created,
					Slug:      "hello",
					SessionData: &schema.SessionData{
						SchemaVersion: schema.CurrentSchemaVersion,
						Provider:      schema.ProviderInfo{ID: "claude-code", Name: "Claude Code", Version: "1"},
						SessionID:     "session-1",
						CreatedAt:     created,
						WorkspaceRoot: "/project",
						Exchanges: []schema.Exchange{{
							ExchangeID: "1",
							Messages: []schema.Message{{
								Role:    schema.RoleUser,
								Content: []schema.ContentPart{{Type: "text", Text: "hello"}},
							}},
						}},
					},
				})

				// Without this a failed save would look like a skipped write.
				if !saved {
					t.Fatal("autosave did not complete")
				}
				files, err := filepath.Glob(filepath.Join(outConfig.GetHistoryDir(), "*.md"))
				if err != nil {
					t.Fatalf("Glob failed: %v", err)
				}
				if len(files) != tt.wantFiles {
					t.Errorf("markdown files = %v, want %d", files, tt.wantFiles)
				}
			})
		}
	}
}
