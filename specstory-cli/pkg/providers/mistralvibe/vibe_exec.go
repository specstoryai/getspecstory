package mistralvibe

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// resumeFlag is how Vibe continues an existing session on the command line:
// `vibe --resume <session-id>`. The shared flag helper replaces a configured id
// with the session requested for this run.
const resumeFlag = "--resume"

// parseVibeRunCommand splits a custom run command into the vibe binary and its
// base args (reusing parseVibeCommand for the SplitCommandLine quoting + tilde
// expansion), then sets Vibe's resume flag when a session id is provided. An
// empty custom command falls back to the default `vibe` binary.
func parseVibeRunCommand(customCommand string, resumeSessionID string) (string, []string) {
	cmd, args := parseVibeCommand(customCommand)
	if id := strings.TrimSpace(resumeSessionID); id != "" {
		args = spi.EnsureResumeFlagArgs(args, id, resumeFlag)
	}
	return cmd, args
}

// getDefaultVibeCommand uses PATH so the user controls which Vibe installation runs.
func getDefaultVibeCommand() string {
	return defaultCmd
}

// ExecuteVibe runs vibe in projectPath with terminal passthrough and returns
// its exit status so the watcher can finish saving the last session update
// before the CLI exits.
func ExecuteVibe(projectPath string, customCommand string, resumeSessionID string) error {
	vibeCmd, args := parseVibeRunCommand(customCommand, resumeSessionID)

	if strings.TrimSpace(resumeSessionID) != "" {
		slog.Info("ExecuteVibe: resuming session", "sessionId", resumeSessionID)
	}

	cmd := exec.Command(vibeCmd, args...)
	spi.RunInProject(cmd, projectPath, envVibeHome)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	slog.Info("ExecuteVibe: starting vibe process", "command", vibeCmd)
	if err := cmd.Start(); err != nil {
		slog.Error("ExecuteVibe: Vibe process startup failed", "error", err)
		return fmt.Errorf("failed to start vibe: %w", err)
	}

	slog.Debug("ExecuteVibe: waiting for vibe to exit")
	if err := cmd.Wait(); err != nil {
		// A non-zero exit is normal for an interactive CLI; hand vibe's own exit
		// code up so the caller's shell sees it once the watcher has stopped.
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode := exitErr.ExitCode()
			slog.Info("ExecuteVibe: vibe exited", "exitCode", exitCode)
			return &spi.AgentExitError{Agent: providerName, Code: exitCode}
		}
		return fmt.Errorf("vibe execution failed: %w", err)
	}

	slog.Info("ExecuteVibe: vibe exited normally", "exitCode", 0)
	return nil
}
