package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/specstoryai/getspecstory/specstory-cli/internal/testutil"
)

// Helper to create a temporary config file with the given content
func createTempConfigFile(t *testing.T, dir, content string) string {
	t.Helper()
	configDir := filepath.Join(dir, SpecStoryDir, CLIDir)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("Failed to create config dir: %v", err)
	}
	configPath := filepath.Join(configDir, ConfigFileName)
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	return configPath
}

// TestProcessTemplate tests the template processing for user/project levels
func TestProcessTemplate(t *testing.T) {
	template := `# Header
# {u This is user-level text.}
# {p This is project-level text.}
# Shared line
`

	t.Run("user level keeps {u} and strips {p}", func(t *testing.T) {
		result := processTemplate(template, "user")
		if !strings.Contains(result, "This is user-level text.") {
			t.Errorf("User template should contain user-level text, got:\n%s", result)
		}
		if strings.Contains(result, "This is project-level text.") {
			t.Errorf("User template should not contain project-level text, got:\n%s", result)
		}
		if !strings.Contains(result, "Shared line") {
			t.Errorf("User template should contain shared lines, got:\n%s", result)
		}
		// Should not contain raw markers
		if strings.Contains(result, "{u") || strings.Contains(result, "{p") {
			t.Errorf("Processed template should not contain raw markers, got:\n%s", result)
		}
	})

	t.Run("project level keeps {p} and strips {u}", func(t *testing.T) {
		result := processTemplate(template, "project")
		if strings.Contains(result, "This is user-level text.") {
			t.Errorf("Project template should not contain user-level text, got:\n%s", result)
		}
		if !strings.Contains(result, "This is project-level text.") {
			t.Errorf("Project template should contain project-level text, got:\n%s", result)
		}
		if !strings.Contains(result, "Shared line") {
			t.Errorf("Project template should contain shared lines, got:\n%s", result)
		}
	})

	t.Run("multi-line blocks", func(t *testing.T) {
		multiLine := `# {u Line one of user block.
# Line two of user block.}
# {p Line one of project block.
# Line two of project block.}
# Common line
`
		result := processTemplate(multiLine, "user")
		if !strings.Contains(result, "Line one of user block.") {
			t.Errorf("Should contain first line of user block, got:\n%s", result)
		}
		if !strings.Contains(result, "Line two of user block.") {
			t.Errorf("Should contain second line of user block, got:\n%s", result)
		}
		if strings.Contains(result, "Line one of project block.") {
			t.Errorf("Should not contain project block content, got:\n%s", result)
		}
		if !strings.Contains(result, "Common line") {
			t.Errorf("Should contain common line, got:\n%s", result)
		}
	})

	t.Run("defaultConfigTemplate produces valid output for user level", func(t *testing.T) {
		result := processTemplate(defaultConfigTemplate, "user")
		if strings.Contains(result, "{u") || strings.Contains(result, "{p") {
			t.Errorf("Processed default template should not contain raw markers, got:\n%s", result)
		}
		// Should still contain the shared content
		if !strings.Contains(result, "SpecStory CLI Configuration") {
			t.Errorf("Processed template should contain header, got:\n%s", result)
		}
	})
}

// TestLoadPrecedence tests that project config overrides user config
func TestLoadPrecedence(t *testing.T) {

	tests := []struct {
		name           string
		userConfig     string
		projectConfig  string
		expectedOutDir string
	}{
		{
			name:           "project config overrides user config",
			userConfig:     "[local_sync]\noutput_dir = \"/user/path\"",
			projectConfig:  "[local_sync]\noutput_dir = \"/project/path\"",
			expectedOutDir: "/project/path",
		},
		{
			name:           "user config used when no project config",
			userConfig:     "[local_sync]\noutput_dir = \"/user/path\"",
			projectConfig:  "",
			expectedOutDir: "/user/path",
		},
		{
			name:           "project config used when no user config",
			userConfig:     "",
			projectConfig:  "[local_sync]\noutput_dir = \"/project/path\"",
			expectedOutDir: "/project/path",
		},
		{
			name:           "empty when no config files",
			userConfig:     "",
			projectConfig:  "",
			expectedOutDir: "",
		},
		{
			name: "project nested config overrides user nested config",
			userConfig: `
[cloud_sync]
enabled = true
`,
			projectConfig: `
[cloud_sync]
enabled = false
`,
			expectedOutDir: "", // We check cloud_sync separately below
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temp directories for HOME and project
			tempHome := t.TempDir()
			tempProject := t.TempDir()

			// Set HOME to temp directory
			testutil.SetHome(t, tempHome)

			// Change to temp project directory
			t.Chdir(tempProject)

			// Create user config if provided
			if tt.userConfig != "" {
				createTempConfigFile(t, tempHome, tt.userConfig)
			}

			// Create project config if provided
			if tt.projectConfig != "" {
				createTempConfigFile(t, tempProject, tt.projectConfig)
			}

			// Load config
			cfg, err := Load(nil)
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}

			// Check output_dir precedence
			if cfg.GetOutputDir() != tt.expectedOutDir {
				t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), tt.expectedOutDir)
			}

			// Special check for nested config test
			if tt.name == "project nested config overrides user nested config" {
				if cfg.IsCloudSyncEnabled() {
					t.Errorf("IsCloudSyncEnabled() = true, want false (project should override user)")
				}
			}
		})
	}
}

// TestConfigMerge tests that user and project configs are merged, not replaced.
// Non-overlapping settings from both levels should coexist, with project-level
// taking precedence where both define the same key.
func TestConfigMerge(t *testing.T) {

	t.Run("non-overlapping settings from both configs are preserved", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// User config sets output_dir and disables analytics
		createTempConfigFile(t, tempHome, `
[local_sync]
output_dir = "/user/output"

[analytics]
enabled = false
`)
		// Project config sets debug_dir and disables cloud sync — no overlap
		createTempConfigFile(t, tempProject, `
[logging]
debug_dir = "/project/debug"

[cloud_sync]
enabled = false
`)

		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		// User-level output_dir should survive (project didn't set it)
		if cfg.GetOutputDir() != "/user/output" {
			t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/user/output")
		}
		// User-level analytics=false should survive (project didn't set it)
		if cfg.IsAnalyticsEnabled() {
			t.Errorf("IsAnalyticsEnabled() = true, want false (from user config)")
		}
		// Project-level debug_dir should be present
		if cfg.GetDebugDir() != "/project/debug" {
			t.Errorf("GetDebugDir() = %q, want %q", cfg.GetDebugDir(), "/project/debug")
		}
		// Project-level cloud_sync=false should be present
		if cfg.IsCloudSyncEnabled() {
			t.Errorf("IsCloudSyncEnabled() = true, want false (from project config)")
		}
	})

	t.Run("project overrides user for same key, preserves rest", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// User sets output_dir and enables console logging
		createTempConfigFile(t, tempHome, `
[local_sync]
output_dir = "/user/output"

[logging]
console = true
`)
		// Project overrides output_dir but doesn't mention console
		createTempConfigFile(t, tempProject, `
[local_sync]
output_dir = "/project/output"
`)

		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		// output_dir should be the project value
		if cfg.GetOutputDir() != "/project/output" {
			t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/project/output")
		}
		// console should still be true from user config
		if !cfg.IsConsoleEnabled() {
			t.Errorf("IsConsoleEnabled() = false, want true (from user config)")
		}
	})

	t.Run("CLI flags override both user and project config", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// User sets output_dir
		createTempConfigFile(t, tempHome, `
[local_sync]
output_dir = "/user/output"
`)
		// Project also sets output_dir
		createTempConfigFile(t, tempProject, `
[local_sync]
output_dir = "/project/output"
`)

		// CLI flag overrides both
		cfg, err := Load(&CLIOverrides{OutputDir: "/cli/output"})
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		if cfg.GetOutputDir() != "/cli/output" {
			t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/cli/output")
		}
	})
}

// TestCLIOverrides tests that CLI flags override config file settings
func TestCLIOverrides(t *testing.T) {

	tests := []struct {
		name       string
		configFile string
		overrides  *CLIOverrides
		checkFunc  func(t *testing.T, cfg *Config)
	}{
		{
			name:       "OutputDir override",
			configFile: "[local_sync]\noutput_dir = \"/config/path\"",
			overrides:  &CLIOverrides{OutputDir: "/cli/path"},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.GetOutputDir() != "/cli/path" {
					t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/cli/path")
				}
			},
		},
		{
			name: "NoVersionCheck override (--no-version-check)",
			configFile: `
[version_check]
enabled = true
`,
			overrides: &CLIOverrides{NoVersionCheck: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.IsVersionCheckEnabled() {
					t.Errorf("IsVersionCheckEnabled() = true, want false")
				}
			},
		},
		{
			name: "NoCloudSync override (--no-cloud-sync)",
			configFile: `
[cloud_sync]
enabled = true
`,
			overrides: &CLIOverrides{NoCloudSync: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.IsCloudSyncEnabled() {
					t.Errorf("IsCloudSyncEnabled() = true, want false")
				}
			},
		},
		{
			name: "OnlyCloudSync override (--only-cloud-sync)",
			configFile: `
[local_sync]
enabled = true
`,
			overrides: &CLIOverrides{OnlyCloudSync: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.IsLocalSyncEnabled() {
					t.Errorf("IsLocalSyncEnabled() = true, want false")
				}
			},
		},
		{
			name: "Console logging override (--console)",
			configFile: `
[logging]
console = false
`,
			overrides: &CLIOverrides{Console: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if !cfg.IsConsoleEnabled() {
					t.Errorf("IsConsoleEnabled() = false, want true")
				}
			},
		},
		{
			name: "Log file override (--log)",
			configFile: `
[logging]
log = false
`,
			overrides: &CLIOverrides{Log: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if !cfg.IsLogEnabled() {
					t.Errorf("IsLogEnabled() = false, want true")
				}
			},
		},
		{
			name: "Debug override (--debug)",
			configFile: `
[logging]
debug = false
`,
			overrides: &CLIOverrides{Debug: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if !cfg.IsDebugEnabled() {
					t.Errorf("IsDebugEnabled() = false, want true")
				}
			},
		},
		{
			name: "Silent override (--silent)",
			configFile: `
[logging]
silent = false
`,
			overrides: &CLIOverrides{Silent: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if !cfg.IsSilentEnabled() {
					t.Errorf("IsSilentEnabled() = false, want true")
				}
			},
		},
		{
			name: "NoAnalytics override (--no-usage-analytics)",
			configFile: `
[analytics]
enabled = true
`,
			overrides: &CLIOverrides{NoAnalytics: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.IsAnalyticsEnabled() {
					t.Errorf("IsAnalyticsEnabled() = true, want false")
				}
			},
		},
		{
			name: "DebugDir override (--debug-dir)",
			configFile: `
[logging]
debug_dir = "/config/debug"
`,
			overrides: &CLIOverrides{DebugDir: "/cli/debug"},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.GetDebugDir() != "/cli/debug" {
					t.Errorf("GetDebugDir() = %q, want %q", cfg.GetDebugDir(), "/cli/debug")
				}
			},
		},
		{
			name:       "LocalTimeZone override (--local-time-zone)",
			configFile: ``,
			overrides:  &CLIOverrides{LocalTimeZone: true},
			checkFunc: func(t *testing.T, cfg *Config) {
				if !cfg.IsLocalTimeZoneEnabled() {
					t.Errorf("IsLocalTimeZoneEnabled() = false, want true")
				}
			},
		},
		{
			name:       "Empty CLI override doesn't change config value",
			configFile: "[local_sync]\noutput_dir = \"/config/path\"",
			overrides:  &CLIOverrides{OutputDir: ""},
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.GetOutputDir() != "/config/path" {
					t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/config/path")
				}
			},
		},
		{
			name:       "Nil CLI overrides doesn't panic",
			configFile: "[local_sync]\noutput_dir = \"/config/path\"",
			overrides:  nil,
			checkFunc: func(t *testing.T, cfg *Config) {
				if cfg.GetOutputDir() != "/config/path" {
					t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/config/path")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temp directories
			tempHome := t.TempDir()
			tempProject := t.TempDir()

			// Set HOME to empty temp dir (no user config)
			testutil.SetHome(t, tempHome)

			// Change to temp project directory
			t.Chdir(tempProject)

			// Create project config
			if tt.configFile != "" {
				createTempConfigFile(t, tempProject, tt.configFile)
			}

			// Load config with overrides
			cfg, err := Load(tt.overrides)
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}

			tt.checkFunc(t, cfg)
		})
	}
}

// TestParseErrorHandling tests that TOML parse errors are returned to the caller
func TestParseErrorHandling(t *testing.T) {

	tests := []struct {
		name          string
		configContent string
		wantError     bool
		errorContains string
	}{
		{
			name:          "valid TOML parses successfully",
			configContent: "[local_sync]\noutput_dir = \"/valid/path\"",
			wantError:     false,
		},
		{
			name:          "invalid TOML returns error",
			configContent: `this is not valid toml [[[`,
			wantError:     true,
			errorContains: "failed to load project config",
		},
		{
			name:          "unclosed quote returns error",
			configContent: "[local_sync]\noutput_dir = \"/unclosed",
			wantError:     true,
			errorContains: "failed to load project config",
		},
		{
			name:          "invalid table syntax returns error",
			configContent: `[cloud_sync`,
			wantError:     true,
			errorContains: "failed to load project config",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temp directories
			tempHome := t.TempDir()
			tempProject := t.TempDir()

			// Set HOME to empty temp dir (no user config)
			testutil.SetHome(t, tempHome)

			// Change to temp project directory
			t.Chdir(tempProject)

			// Create project config with test content
			createTempConfigFile(t, tempProject, tt.configContent)

			// Load config
			_, err := Load(nil)

			if tt.wantError {
				if err == nil {
					t.Errorf("Load() returned no error, want error containing %q", tt.errorContains)
				} else if tt.errorContains != "" && !strings.Contains(err.Error(), tt.errorContains) {
					t.Errorf("Load() error = %q, want error containing %q", err.Error(), tt.errorContains)
				}
			} else {
				if err != nil {
					t.Errorf("Load() returned error: %v, want no error", err)
				}
			}
		})
	}
}

// TestMissingFileHandling tests that missing config files don't cause errors
func TestMissingFileHandling(t *testing.T) {

	tests := []struct {
		name           string
		createUserDir  bool
		createProjDir  bool
		createUserConf bool
		createProjConf bool
		wantError      bool
	}{
		{
			name:           "no config files - no error",
			createUserDir:  false,
			createProjDir:  false,
			createUserConf: false,
			createProjConf: false,
			wantError:      false,
		},
		{
			name:           "only user config exists - no error",
			createUserDir:  true,
			createProjDir:  false,
			createUserConf: true,
			createProjConf: false,
			wantError:      false,
		},
		{
			name:           "only project config exists - no error",
			createUserDir:  false,
			createProjDir:  true,
			createUserConf: false,
			createProjConf: true,
			wantError:      false,
		},
		{
			name:           "both config files exist - no error",
			createUserDir:  true,
			createProjDir:  true,
			createUserConf: true,
			createProjConf: true,
			wantError:      false,
		},
		{
			name:           ".specstory dirs exist but no config files - no error",
			createUserDir:  true,
			createProjDir:  true,
			createUserConf: false,
			createProjConf: false,
			wantError:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temp directories
			tempHome := t.TempDir()
			tempProject := t.TempDir()

			// Set HOME
			testutil.SetHome(t, tempHome)

			// Change to temp project directory
			t.Chdir(tempProject)

			// Create directories if needed
			if tt.createUserDir {
				userConfigDir := filepath.Join(tempHome, SpecStoryDir, CLIDir)
				if err := os.MkdirAll(userConfigDir, 0755); err != nil {
					t.Fatalf("Failed to create user config dir: %v", err)
				}
				if tt.createUserConf {
					configPath := filepath.Join(userConfigDir, ConfigFileName)
					if err := os.WriteFile(configPath, []byte("[local_sync]\noutput_dir = \"/user\""), 0644); err != nil {
						t.Fatalf("Failed to create user config: %v", err)
					}
				}
			}

			if tt.createProjDir {
				projConfigDir := filepath.Join(tempProject, SpecStoryDir, CLIDir)
				if err := os.MkdirAll(projConfigDir, 0755); err != nil {
					t.Fatalf("Failed to create project config dir: %v", err)
				}
				if tt.createProjConf {
					configPath := filepath.Join(projConfigDir, ConfigFileName)
					if err := os.WriteFile(configPath, []byte("[local_sync]\noutput_dir = \"/project\""), 0644); err != nil {
						t.Fatalf("Failed to create project config: %v", err)
					}
				}
			}

			// Load config
			_, err := Load(nil)

			if tt.wantError && err == nil {
				t.Errorf("Load() returned no error, want error")
			}
			if !tt.wantError && err != nil {
				t.Errorf("Load() returned error: %v, want no error", err)
			}
		})
	}
}

// TestDefaultValues tests that default values are returned when config is empty
func TestDefaultValues(t *testing.T) {

	// Create temp directories with no config files
	tempHome := t.TempDir()
	tempProject := t.TempDir()

	testutil.SetHome(t, tempHome)
	t.Chdir(tempProject)

	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	// Test default values
	tests := []struct {
		name     string
		got      bool
		expected bool
	}{
		{"IsVersionCheckEnabled default", cfg.IsVersionCheckEnabled(), true},
		{"IsCloudSyncEnabled default", cfg.IsCloudSyncEnabled(), true},
		{"IsLocalSyncEnabled default", cfg.IsLocalSyncEnabled(), true},
		{"IsAnalyticsEnabled default", cfg.IsAnalyticsEnabled(), true},
		{"IsConsoleEnabled default", cfg.IsConsoleEnabled(), false},
		{"IsLogEnabled default", cfg.IsLogEnabled(), false},
		{"IsDebugEnabled default", cfg.IsDebugEnabled(), false},
		{"IsSilentEnabled default", cfg.IsSilentEnabled(), false},
		{"IsLocalTimeZoneEnabled default", cfg.IsLocalTimeZoneEnabled(), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.expected)
			}
		})
	}

	// OutputDir should be empty string (no default path)
	if cfg.GetOutputDir() != "" {
		t.Errorf("GetOutputDir() = %q, want empty string", cfg.GetOutputDir())
	}

	// DebugDir should be empty string (no default path)
	if cfg.GetDebugDir() != "" {
		t.Errorf("GetDebugDir() = %q, want empty string", cfg.GetDebugDir())
	}
}

// TestEnsureDefaultUserConfig tests auto-creation of the default user config file
func TestEnsureDefaultUserConfig(t *testing.T) {

	t.Run("creates file when none exists", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// Load config — no user config exists, should auto-create
		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		// Verify the file was created at the correct path
		expectedPath := filepath.Join(tempHome, SpecStoryDir, CLIDir, ConfigFileName)
		if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
			t.Fatalf("Default config file was not created at %s", expectedPath)
		}

		// Verify content matches the processed user-level template
		content, err := os.ReadFile(expectedPath)
		if err != nil {
			t.Fatalf("Failed to read created config: %v", err)
		}
		expected := processTemplate(defaultConfigTemplate, "user")
		if string(content) != expected {
			t.Errorf("Created config content does not match processed user template")
		}

		// Verify all config values are still defaults (everything is commented out)
		if cfg.GetOutputDir() != "" {
			t.Errorf("GetOutputDir() = %q, want empty", cfg.GetOutputDir())
		}
		if !cfg.IsVersionCheckEnabled() {
			t.Errorf("IsVersionCheckEnabled() = false, want true")
		}
		if !cfg.IsCloudSyncEnabled() {
			t.Errorf("IsCloudSyncEnabled() = false, want true")
		}
		if !cfg.IsLocalSyncEnabled() {
			t.Errorf("IsLocalSyncEnabled() = false, want true")
		}
		if !cfg.IsAnalyticsEnabled() {
			t.Errorf("IsAnalyticsEnabled() = false, want true")
		}
	})

	t.Run("does not overwrite existing file", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// Create an existing user config with custom settings
		existingContent := "[local_sync]\noutput_dir = \"/my/custom/path\""
		createTempConfigFile(t, tempHome, existingContent)

		// Load config — file exists, should NOT overwrite
		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		// Verify existing config was preserved and loaded
		if cfg.GetOutputDir() != "/my/custom/path" {
			t.Errorf("GetOutputDir() = %q, want %q", cfg.GetOutputDir(), "/my/custom/path")
		}

		// Verify file content is still the original
		configPath := filepath.Join(tempHome, SpecStoryDir, CLIDir, ConfigFileName)
		content, err := os.ReadFile(configPath)
		if err != nil {
			t.Fatalf("Failed to read config: %v", err)
		}
		if string(content) != existingContent {
			t.Errorf("Config file was modified, got %q, want %q", string(content), existingContent)
		}
	})

	t.Run("handles unwritable directory gracefully", func(t *testing.T) {
		// Unix mode bits can't make a directory unwritable on Windows, so the
		// failure this test provokes cannot happen there.
		if runtime.GOOS == "windows" {
			t.Skip("directory write permissions cannot be revoked via mode bits on Windows")
		}
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// Make .specstory directory read-only so config creation fails
		specstoryDir := filepath.Join(tempHome, SpecStoryDir)
		if err := os.MkdirAll(specstoryDir, 0755); err != nil {
			t.Fatalf("Failed to create dir: %v", err)
		}
		if err := os.Chmod(specstoryDir, 0555); err != nil {
			t.Fatalf("Failed to chmod: %v", err)
		}
		// Restore permissions for cleanup
		defer func() { _ = os.Chmod(specstoryDir, 0755) }()

		// Load should succeed even though config creation fails
		_, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v, want no error", err)
		}

		// Verify no config file was created
		configPath := filepath.Join(tempHome, SpecStoryDir, CLIDir, ConfigFileName)
		if _, statErr := os.Stat(configPath); !os.IsNotExist(statErr) {
			t.Errorf("Config file should not exist at %s", configPath)
		}
	})

	t.Run("created file is loadable on subsequent calls", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// First Load — creates the default config
		_, err := Load(nil)
		if err != nil {
			t.Fatalf("First Load() returned error: %v", err)
		}

		// Second Load — reads the created config
		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Second Load() returned error: %v", err)
		}

		// Defaults should still hold
		if cfg.GetOutputDir() != "" {
			t.Errorf("GetOutputDir() = %q, want empty", cfg.GetOutputDir())
		}
		if !cfg.IsVersionCheckEnabled() {
			t.Errorf("IsVersionCheckEnabled() = false, want true")
		}
	})
}

// TestDefaultConfigTemplateParsesWhenUncommented verifies the default config
// template is valid TOML when all comment prefixes are removed. This guards
// against template syntax rot. We process the template first to strip markers.
// A key the template deliberately lists more than once (one URL opener per
// operating system) is kept only the first time, because uncommenting every
// alternative would be a duplicate-key error that no real user would write. Any
// other repeated key is a template mistake and fails the test.
// templateAlternativeKeys are the keys the template intentionally shows with
// several example values.
var templateAlternativeKeys = map[string]bool{"cursorcloud_cmd": true}

func TestDefaultConfigTemplateParsesWhenUncommented(t *testing.T) {
	// Process template to strip {u ...} / {p ...} markers before uncommenting
	processed := processTemplate(defaultConfigTemplate, "user")

	var uncommented strings.Builder
	seenKeys := map[string]bool{}
	for line := range strings.SplitSeq(processed, "\n") {
		trimmed := strings.TrimSpace(line)
		// Skip blank lines
		if trimmed == "" {
			continue
		}
		// Strip leading "# " to inspect the content
		stripped := strings.TrimPrefix(trimmed, "# ")
		// Keep section headers like [logging] and key = value lines
		// A TOML key-value line starts with a word character before the =
		// Skip prose comment lines that happen to contain = (e.g. examples in parentheses)
		isSection := strings.HasPrefix(stripped, "[")
		isKeyValue := strings.Contains(stripped, " = ") && !strings.Contains(stripped, "(")
		if strings.HasPrefix(trimmed, "#") && !isSection && !isKeyValue {
			continue
		}
		if isSection {
			seenKeys = map[string]bool{}
		}
		if isKeyValue {
			key, _, _ := strings.Cut(stripped, " = ")
			if seenKeys[key] {
				if !templateAlternativeKeys[key] {
					t.Errorf("default config template repeats key %q", key)
				}
				continue
			}
			seenKeys[key] = true
		}
		uncommented.WriteString(stripped)
		uncommented.WriteString("\n")
	}

	var cfg Config
	if _, err := toml.Decode(uncommented.String(), &cfg); err != nil {
		t.Fatalf("Default config template is not valid TOML when uncommented:\n%s\nError: %v",
			uncommented.String(), err)
	}
}

// TestValidateConfigFile tests config file validation
func TestValidateConfigFile(t *testing.T) {
	t.Run("non-existent file", func(t *testing.T) {
		result := ValidateConfigFile("/tmp/does-not-exist-config.toml")
		if result.Exists {
			t.Error("Exists should be false for non-existent file")
		}
		if result.ValidTOML {
			t.Error("ValidTOML should be false for non-existent file")
		}
	})

	t.Run("valid config with known keys", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		content := `
[local_sync]
output_dir = "/some/path"
enabled = true

[cloud_sync]
enabled = false

[providers]
claude_cmd = "claude --fast"
`
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write test file: %v", err)
		}

		result := ValidateConfigFile(path)
		if !result.Exists {
			t.Error("Exists should be true")
		}
		if !result.ValidTOML {
			t.Errorf("ValidTOML should be true, got parse error: %s", result.ParseError)
		}
		if len(result.UnknownKeys) > 0 {
			t.Errorf("UnknownKeys should be empty, got: %v", result.UnknownKeys)
		}
	})

	t.Run("invalid TOML syntax", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		if err := os.WriteFile(path, []byte(`this is not valid [[[`), 0644); err != nil {
			t.Fatalf("Failed to write test file: %v", err)
		}

		result := ValidateConfigFile(path)
		if !result.Exists {
			t.Error("Exists should be true")
		}
		if result.ValidTOML {
			t.Error("ValidTOML should be false for invalid TOML")
		}
		if result.ParseError == "" {
			t.Error("ParseError should be set for invalid TOML")
		}
	})

	t.Run("unknown section", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		content := `
[local_sync]
output_dir = "/some/path"

[bogus_section]
foo = "bar"
`
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write test file: %v", err)
		}

		result := ValidateConfigFile(path)
		if !result.ValidTOML {
			t.Errorf("ValidTOML should be true, got parse error: %s", result.ParseError)
		}
		// Should report the unknown section but not its child keys
		if len(result.UnknownKeys) != 1 {
			t.Errorf("UnknownKeys should have exactly 1 entry (the section), got: %v", result.UnknownKeys)
		}
		if len(result.UnknownKeys) > 0 && result.UnknownKeys[0] != "bogus_section" {
			t.Errorf("UnknownKeys[0] = %q, want %q", result.UnknownKeys[0], "bogus_section")
		}
	})

	t.Run("unknown property in known section", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.toml")
		content := `
[logging]
console = true
nonexistent_option = "oops"
`
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write test file: %v", err)
		}

		result := ValidateConfigFile(path)
		if !result.ValidTOML {
			t.Errorf("ValidTOML should be true, got parse error: %s", result.ParseError)
		}
		if len(result.UnknownKeys) == 0 {
			t.Error("UnknownKeys should not be empty for unknown property")
		}
		found := false
		for _, key := range result.UnknownKeys {
			if strings.Contains(key, "nonexistent_option") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("UnknownKeys should contain 'nonexistent_option', got: %v", result.UnknownKeys)
		}
	})
}

// TestGetProviderCmd tests the provider command lookup by provider ID
func TestGetProviderCmd(t *testing.T) {
	cfg := &Config{
		Providers: ProvidersConfig{
			AntigravityCmd:                "agy --sandbox",
			ClaudeCmd:                     "claude --dangerously-skip-permissions",
			CodexCmd:                      "/usr/local/bin/codex",
			CopilotIDECmd:                 "code",
			CopilotCmd:                    "copilot --allow-all-tools",
			CopilotIDEInsidersCmd:         "code-insiders",
			CopilotIDEVSCodiumCmd:         "codium",
			CopilotIDEVSCodiumInsidersCmd: "codium-insiders",
			CursorCmd:                     "cursor-agent --fast",
			CursorIDECmd:                  "cursor --wait",
			DeepSeekCmd:                   "deepseek --model r1",
			DroidCmd:                      "droid --verbose",
			GeminiCmd:                     "gemini --model pro",
			GrokCmd:                       "grok --permission-mode auto",
			MuseCmd:                       "muse --reasoning-effort high",
			OpenCodeCmd:                   "opencode --auto",
			PiCmd:                         "pi --model sonnet",
			QwenCmd:                       "qwen --approval-mode yolo",
			VibeCmd:                       "vibe --model large",
			CursorCloudCmd:                "xdg-open",
		},
	}

	tests := []struct {
		providerID string
		expected   string
	}{
		{"claude", "claude --dangerously-skip-permissions"},
		{"codex", "/usr/local/bin/codex"},
		{"copilot", "copilot --allow-all-tools"},
		{"copilotide", "code"},
		{"copilotide-insiders", "code-insiders"},
		{"copilotide-vscodium", "codium"},
		{"copilotide-vscodium-insiders", "codium-insiders"},
		{"cursor", "cursor-agent --fast"},
		{"cursoride", "cursor --wait"},
		{"cursorcloud", "xdg-open"},
		{"deepseek", "deepseek --model r1"},
		{"droid", "droid --verbose"},
		{"gemini", "gemini --model pro"},
		{"antigravity", "agy --sandbox"},
		{"grok", "grok --permission-mode auto"},
		{"GROK", "grok --permission-mode auto"}, // case-insensitive
		{"muse", "muse --reasoning-effort high"},
		{"MUSE", "muse --reasoning-effort high"}, // case-insensitive
		{"opencode", "opencode --auto"},
		{"OpenCode", "opencode --auto"}, // case-insensitive
		{"pi", "pi --model sonnet"},
		{"Pi", "pi --model sonnet"}, // case-insensitive
		{"qwen", "qwen --approval-mode yolo"},
		{"QWEN", "qwen --approval-mode yolo"}, // case-insensitive
		{"vibe", "vibe --model large"},
		{"VIBE", "vibe --model large"},                      // case-insensitive
		{"Claude", "claude --dangerously-skip-permissions"}, // case-insensitive
		{"CODEX", "/usr/local/bin/codex"},                   // case-insensitive
		{"ANTIGRAVITY", "agy --sandbox"},                    // case-insensitive
		{"unknown", ""},                                     // unknown provider
		{"", ""},                                            // empty provider
	}

	for _, tt := range tests {
		t.Run(tt.providerID, func(t *testing.T) {
			got := cfg.GetProviderCmd(tt.providerID)
			if got != tt.expected {
				t.Errorf("GetProviderCmd(%q) = %q, want %q", tt.providerID, got, tt.expected)
			}
		})
	}
}

// TestProvidersConfigIsFullyWired guards the gap that shipped with the Pi provider:
// ProvidersConfig had no pi_cmd field, so `pi_cmd` in config.toml did nothing. Nothing
// errored — TOML tolerates a key with no struct field, and GetProviderCmd's default arm
// returns "" — so the only symptom was a setting that silently had no effect.
//
// A provider command is only usable when all three are present, so each field is checked
// against the other two: the struct field (here), a line in the config template (so a user
// can discover it), and a GetProviderCmd case (so it takes effect). The provider id is
// derived from the toml key, which also pins the naming convention every provider follows:
// pi_cmd -> "pi", copilotide_insiders_cmd -> "copilotide-insiders".
// nonCommandProviderSettings are [providers] keys that configure a provider without
// being its launch command; pkg/cmd hands them to the provider at startup.
var nonCommandProviderSettings = map[string]bool{
	"cursor_api_key":         true,
	"cursorcloud_mirror_dir": true,
}

func TestProvidersConfigIsFullyWired(t *testing.T) {
	typ := reflect.TypeOf(ProvidersConfig{})

	// A distinct sentinel per field proves which field each id resolves to, not merely
	// that GetProviderCmd returned something non-empty.
	filled := ProvidersConfig{}
	val := reflect.ValueOf(&filled).Elem()
	sentinels := make(map[string]string, typ.NumField())
	for i := range typ.NumField() {
		if val.Field(i).Kind() != reflect.String {
			t.Fatalf("ProvidersConfig.%s is %s, expected string", typ.Field(i).Name, val.Field(i).Kind())
		}
		key := typ.Field(i).Tag.Get("toml")
		sentinels[key] = "sentinel-" + key
		val.Field(i).SetString(sentinels[key])
	}
	cfg := &Config{Providers: filled}

	for i := range typ.NumField() {
		field := typ.Field(i)
		key := field.Tag.Get("toml")
		t.Run(key, func(t *testing.T) {
			if !strings.Contains(defaultConfigTemplate, key) {
				t.Errorf("%s is missing from the config template, so no user can discover it", key)
			}
			// Provider settings that are not launch commands reach their provider through
			// a setter at startup; nonCommandProviderSettings lists them so a new one is
			// a deliberate choice rather than an unwired command.
			if !strings.HasSuffix(key, "_cmd") {
				if !nonCommandProviderSettings[key] {
					t.Errorf("%s does not end in _cmd and is not a known provider setting, so it reaches no provider", key)
				}
				return
			}
			id := strings.ReplaceAll(strings.TrimSuffix(key, "_cmd"), "_", "-")
			if got := cfg.GetProviderCmd(id); got != sentinels[key] {
				t.Errorf("GetProviderCmd(%q) = %q, want %q: %s has no case in GetProviderCmd, so %s in config.toml is silently ignored",
					id, got, sentinels[key], field.Name, key)
			}
		})
	}
}

// TestProviderCmdFromConfig tests that provider commands are loaded from TOML config files
func TestProviderCmdFromConfig(t *testing.T) {

	t.Run("provider commands loaded from user config", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		createTempConfigFile(t, tempHome, `
[providers]
claude_cmd = "claude --allow-dangerously-skip-permissions"
codex_cmd = "/custom/codex"
cursoride_cmd = "cursor --wait"
copilotide_cmd = "code --wait"
pi_cmd = "pi --model sonnet"
`)

		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		if got := cfg.GetProviderCmd("claude"); got != "claude --allow-dangerously-skip-permissions" {
			t.Errorf("GetProviderCmd(claude) = %q, want %q", got, "claude --allow-dangerously-skip-permissions")
		}
		if got := cfg.GetProviderCmd("codex"); got != "/custom/codex" {
			t.Errorf("GetProviderCmd(codex) = %q, want %q", got, "/custom/codex")
		}
		if got := cfg.GetProviderCmd("cursoride"); got != "cursor --wait" {
			t.Errorf("GetProviderCmd(cursoride) = %q, want %q", got, "cursor --wait")
		}
		if got := cfg.GetProviderCmd("copilotide"); got != "code --wait" {
			t.Errorf("GetProviderCmd(copilotide) = %q, want %q", got, "code --wait")
		}
		if got := cfg.GetProviderCmd("pi"); got != "pi --model sonnet" {
			t.Errorf("GetProviderCmd(pi) = %q, want %q", got, "pi --model sonnet")
		}
		// Unset provider should return empty
		if got := cfg.GetProviderCmd("cursor"); got != "" {
			t.Errorf("GetProviderCmd(cursor) = %q, want empty", got)
		}
	})

	t.Run("project config overrides user config for provider commands", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		// User config sets claude_cmd and codex_cmd
		createTempConfigFile(t, tempHome, `
[providers]
claude_cmd = "claude --user-level"
codex_cmd = "codex --user-level"
`)
		// Project config overrides only claude_cmd
		createTempConfigFile(t, tempProject, `
[providers]
claude_cmd = "claude --project-level"
`)

		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		// claude_cmd should be project value
		if got := cfg.GetProviderCmd("claude"); got != "claude --project-level" {
			t.Errorf("GetProviderCmd(claude) = %q, want %q", got, "claude --project-level")
		}
		// codex_cmd should survive from user config
		if got := cfg.GetProviderCmd("codex"); got != "codex --user-level" {
			t.Errorf("GetProviderCmd(codex) = %q, want %q", got, "codex --user-level")
		}
	})

	t.Run("empty config returns empty provider commands", func(t *testing.T) {
		tempHome := t.TempDir()
		tempProject := t.TempDir()

		testutil.SetHome(t, tempHome)
		t.Chdir(tempProject)

		cfg, err := Load(nil)
		if err != nil {
			t.Fatalf("Load() returned error: %v", err)
		}

		for _, id := range []string{
			"antigravity", "claude", "codex", "copilot",
			"copilotide", "copilotide-insiders", "copilotide-vscodium", "copilotide-vscodium-insiders",
			"cursor", "cursoride", "cursorcloud", "deepseek", "droid", "gemini", "grok", "muse", "opencode", "pi", "qwen", "vibe",
		} {
			if got := cfg.GetProviderCmd(id); got != "" {
				t.Errorf("GetProviderCmd(%s) = %q, want empty", id, got)
			}
		}
	})
}

func TestUpsertResumeSection_AppendWhenAbsent(t *testing.T) {
	in := "[local_sync]\n# enabled = false\n"
	out := upsertTOMLSection(in, "resume", []tomlKeyVal{{"view_mode", "sparse"}, {"last_agent", "codex"}})
	if !strings.Contains(out, "[local_sync]") || !strings.Contains(out, "# enabled = false") {
		t.Errorf("existing section/comments not preserved:\n%s", out)
	}
	if !strings.Contains(out, "[resume]") || !strings.Contains(out, `view_mode = "sparse"`) || !strings.Contains(out, `last_agent = "codex"`) {
		t.Errorf("resume section not appended:\n%s", out)
	}
	var cfg Config
	if _, err := toml.Decode(out, &cfg); err != nil {
		t.Fatalf("result is not valid TOML: %v", err)
	}
	if cfg.GetResumeViewMode() != "sparse" || cfg.GetResumeLastAgent() != "codex" {
		t.Errorf("round-trip mismatch: %+v", cfg.Resume)
	}
}

func TestUpsertResumeSection_ReplacePreservingOthers(t *testing.T) {
	in := "[resume]\nview_mode = \"dense\"\nlast_agent = \"claude\"\n\n[providers]\n# claude_cmd = \"claude\"\n"
	out := upsertTOMLSection(in, "resume", []tomlKeyVal{{"view_mode", "sparse"}, {"last_agent", "gemini"}})
	// The other section and its comment must survive untouched.
	if !strings.Contains(out, "[providers]") || !strings.Contains(out, `# claude_cmd = "claude"`) {
		t.Errorf("trailing section clobbered:\n%s", out)
	}
	// Old resume values replaced, not duplicated.
	if strings.Count(out, "[resume]") != 1 {
		t.Errorf("resume section duplicated:\n%s", out)
	}
	var cfg Config
	if _, err := toml.Decode(out, &cfg); err != nil {
		t.Fatalf("invalid TOML: %v", err)
	}
	if cfg.GetResumeViewMode() != "sparse" || cfg.GetResumeLastAgent() != "gemini" {
		t.Errorf("values not replaced: %+v", cfg.Resume)
	}
}

// Every save must change only the section's own keys. A header the code failed to
// recognize once cost users the whole section below [resume], or left a second [resume]
// that made the file unparseable.
func TestUpsertTOMLSection_KeepsEverythingElse(t *testing.T) {
	const newKeys = "view_mode = \"sparse\"\nlast_agent = \"codex\"\n"
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "next header has a comment",
			in:   "[resume]\nview_mode = \"dense\"\n\n[providers] # local commands\nclaude_cmd = \"mine\"\n",
			want: "[resume]\n" + newKeys + "\n[providers] # local commands\nclaude_cmd = \"mine\"\n",
		},
		{
			name: "next header is quoted and contains a bracket",
			in:   "[resume]\n\n[\"a]b\"] # note\nx = 1\n",
			want: "[resume]\n" + newKeys + "\n[\"a]b\"] # note\nx = 1\n",
		},
		{
			name: "next header is an array of tables",
			in:   "[resume]\n\n[[extra]] # note\nx = 1\n",
			want: "[resume]\n" + newKeys + "\n[[extra]] # note\nx = 1\n",
		},
		{
			name: "own header has a comment",
			in:   "[resume] # picker\nview_mode = \"dense\"\n\n[providers]\nclaude_cmd = \"mine\"\n",
			want: "[resume] # picker\n" + newKeys + "\n[providers]\nclaude_cmd = \"mine\"\n",
		},
		{
			name: "own header has inner spaces",
			in:   "[ resume ]\nview_mode = \"dense\"\n",
			want: "[ resume ]\n" + newKeys,
		},
		{
			name: "comments above the next header stay, the section's own go",
			in:   "[resume]\n# about view_mode\nview_mode = \"dense\"\n\n# my agents\n# at work\n[providers]\nclaude_cmd = \"mine\"\n",
			want: "[resume]\n" + newKeys + "\n# my agents\n# at work\n[providers]\nclaude_cmd = \"mine\"\n",
		},
		{
			name: "commented-out header is not a section",
			in:   "# [resume]\n[providers]\nclaude_cmd = \"mine\"\n",
			want: "# [resume]\n[providers]\nclaude_cmd = \"mine\"\n\n[resume]\n" + newKeys,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kvs := []tomlKeyVal{{"view_mode", "sparse"}, {"last_agent", "codex"}}
			got := upsertTOMLSection(tt.in, "resume", kvs)
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			// Runs on every resume, so repeating it must not drift.
			if again := upsertTOMLSection(got, "resume", kvs); again != got {
				t.Errorf("second save changed the file:\n%s\nwant:\n%s", again, got)
			}
			if _, err := toml.Decode(got, &Config{}); err != nil {
				t.Errorf("result is not valid TOML: %v", err)
			}
		})
	}
}

// The user's file must come through a save intact, and must not be touched at all when
// the result would not parse.
func TestSavePrefs_UserConfigFile(t *testing.T) {
	saveResume := func() error { return SaveResumePrefs("sparse", "codex") }
	saveSkills := func() error { return SaveSkillsPrefs("sparse", "global") }
	tests := []struct {
		name    string
		in      string
		save    func() error
		wantErr bool
	}{
		{"resume keeps commented sections", "[resume] # picker\n\n[cloud_sync] # off\nenabled = false\n\n[providers] # mine\nclaude_cmd = \"mine\"\n", saveResume, false},
		{"skills keeps commented sections", "[skills] # browser\n\n[cloud_sync] # off\nenabled = false\n\n[providers] # mine\nclaude_cmd = \"mine\"\n", saveSkills, false},
		// What the earlier bug left behind.
		{"duplicate section is left alone", "[resume] # picker\n\n[cloud_sync]\nenabled = false\n\n[resume]\nview_mode = \"dense\"\n", saveResume, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			testutil.SetHome(t, home)
			t.Chdir(t.TempDir())
			path := createTempConfigFile(t, home, tt.in)

			err := tt.save()
			if (err != nil) != tt.wantErr {
				t.Fatalf("save error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				after, readErr := os.ReadFile(path)
				if readErr != nil {
					t.Fatal(readErr)
				}
				if string(after) != tt.in {
					t.Errorf("file changed despite the error:\n%s", after)
				}
				return
			}

			cfg, err := Load(nil)
			if err != nil {
				t.Fatalf("config no longer loads: %v", err)
			}
			if cfg.IsCloudSyncEnabled() {
				t.Error("cloud_sync setting was lost")
			}
			if got := cfg.GetProviderCmd("claude"); got != "mine" {
				t.Errorf("claude_cmd = %q, want it kept", got)
			}
		})
	}
}

func TestGetResumeViewModeDefaults(t *testing.T) {
	var c Config
	if c.GetResumeViewMode() != "dense" {
		t.Errorf("default view mode = %q; want dense", c.GetResumeViewMode())
	}
	c.Resume.ViewMode = "sparse"
	if c.GetResumeViewMode() != "sparse" {
		t.Errorf("view mode not honored")
	}
}

// TestLoadTightensUserConfigPermissions covers the upgrade case: a user config
// created 0644 by an earlier release is tightened on load because it can hold
// cursor_api_key, while a project config keeps whatever mode the project gave it.
func TestLoadTightensUserConfigPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits do not exist on Windows")
	}
	tempHome := t.TempDir()
	tempProject := t.TempDir()
	testutil.SetHome(t, tempHome)
	t.Chdir(tempProject)

	userPath := createTempConfigFile(t, tempHome, "[providers]\ncursor_api_key = \"crsr_test\"\n")
	projectPath := createTempConfigFile(t, tempProject, "[local_sync]\noutput_dir = \"/project/path\"\n")
	for _, path := range []string{userPath, projectPath} {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Load(nil); err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	tests := []struct {
		name string
		path string
		want os.FileMode
	}{
		{name: "user config tightened", path: userPath, want: 0o600},
		{name: "project config untouched", path: projectPath, want: 0o644},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := os.Stat(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != tt.want {
				t.Errorf("mode = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestLoadTightensUserConfigPermissionsBeforeParsing: the mode is fixed even
// when the file fails to parse, so a credential in a broken config is not left
// readable until the syntax is repaired.
func TestLoadTightensUserConfigPermissionsBeforeParsing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits do not exist on Windows")
	}
	tempHome := t.TempDir()
	testutil.SetHome(t, tempHome)
	t.Chdir(t.TempDir())
	userPath := createTempConfigFile(t, tempHome, "[providers\ncursor_api_key = \"crsr_test\"\n")
	if err := os.Chmod(userPath, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(nil); err == nil {
		t.Fatal("Load() accepted invalid TOML")
	}
	info, err := os.Stat(userPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("mode after a parse error = %v, want 0600", got)
	}
}
