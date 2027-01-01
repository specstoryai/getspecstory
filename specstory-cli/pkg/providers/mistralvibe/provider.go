package mistralvibe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/analytics"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/log"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

const (
	providerID   = "vibe"
	providerName = "Mistral Vibe"
	defaultCmd   = "vibe"
	versionFlag  = "--version"
)

// Keep required and optional SPI capabilities checked at the implementation.
var (
	_ spi.Provider           = (*Provider)(nil)
	_ spi.PathSessionReader  = (*Provider)(nil)
	_ spi.ProgressEnumerator = (*Provider)(nil)
)

// Provider implements spi.Provider for the Mistral Vibe CLI coding agent.
// Vibe stores sessions as hash-chained JSONL journals under
// $VIBE_HOME/logs/session/unified/<session-uuid>/.
type Provider struct{}

// NewProvider returns a new Mistral Vibe provider instance.
func NewProvider() *Provider { return &Provider{} }

// Name returns the human-readable provider name.
func (p *Provider) Name() string { return providerName }

// parseVibeCommand splits a custom check/run command into binary + args,
// expanding a leading ~ (spi.SplitCommandLine handles quoting). An empty
// custom command uses the default binary.
func parseVibeCommand(customCommand string) (string, []string) {
	if strings.TrimSpace(customCommand) != "" {
		parts := spi.SplitCommandLine(customCommand)
		if len(parts) > 0 {
			expanded, err := expandTilde(parts[0])
			if err == nil {
				return expanded, parts[1:]
			}
			return parts[0], parts[1:]
		}
	}
	return getDefaultVibeCommand(), nil
}

// buildCheckErrorMessage renders the user-facing Check failure text.
func buildCheckErrorMessage(errorType, command string, isCustom bool, stderr string) string {
	var b strings.Builder
	switch errorType {
	case spi.CheckErrorNotFound:
		b.WriteString("The Mistral Vibe CLI was not found.\n\n")
		if isCustom {
			b.WriteString("• Verify the custom command/path you provided exists and is executable.\n")
			fmt.Fprintf(&b, "• Provided command: %s\n", command)
		} else {
			b.WriteString("• Install Mistral Vibe (see https://docs.mistral.ai/mistral-vibe) and ensure `vibe` is on your PATH.\n")
			b.WriteString("• Re-run `specstory check vibe` after installation.\n")
		}
	case spi.CheckErrorPermissionDenied:
		b.WriteString("SpecStory cannot execute the vibe binary due to permissions.\n\n")
		fmt.Fprintf(&b, "Verify execute permissions for the binary in: %s\n", command)
	default:
		fmt.Fprintf(&b, "`%s %s` failed.\n\n", command, versionFlag)
		if stderr != "" {
			b.WriteString("Error output:\n")
			b.WriteString(stderr)
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "Run `%s %s` manually to diagnose, then retry.", command, versionFlag)
	}
	return b.String()
}

// Check verifies the vibe binary is available and reports its version.
func (p *Provider) Check(customCommand string) (result spi.CheckResult) {
	slog.Info("Check: starting Mistral Vibe version probe", "command", customCommand)
	defer func() {
		slog.Info("Check: Mistral Vibe version probe finished", "success", result.Success, "version", result.Version)
	}()
	isCustom := strings.TrimSpace(customCommand) != ""
	cmdName, cmdArgs := parseVibeCommand(customCommand)
	displayCmd := strings.TrimSpace(customCommand)
	if displayCmd == "" {
		displayCmd = cmdName
	}
	attempt := analytics.CheckAttempt{Provider: providerID, CustomCommand: isCustom, CommandPath: displayCmd, VersionFlag: versionFlag}
	resolved, err := spi.LookPathForCheck(cmdName)
	attempt.ResolvedPath = resolved
	if err != nil {
		errorType := spi.ClassifyCheckError(err)
		slog.Error("Check: Vibe binary lookup failed", "command", cmdName, "error", err)
		analytics.TrackCheckFailure(attempt, errorType, err.Error(), "")
		return spi.CheckResult{
			Success:      false,
			ErrorType:    errorType,
			ErrorMessage: buildCheckErrorMessage(errorType, displayCmd, isCustom, ""),
		}
	}
	var stdout, stderr bytes.Buffer
	slog.Info("Check: resolved Vibe command", "path", resolved)
	versionArgs := append(append([]string{}, cmdArgs...), versionFlag)
	cmd := exec.Command(resolved, versionArgs...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errorType := spi.ClassifyCheckExecutionError(err)
		stderrOutput := strings.TrimSpace(stderr.String())
		slog.Error("Check: Vibe version probe failed", "path", resolved, "error", err, "stderr", stderrOutput)
		analytics.TrackCheckFailure(attempt, errorType, err.Error(), stderrOutput)
		return spi.CheckResult{
			Success:      false,
			ErrorType:    errorType,
			Location:     resolved,
			ErrorMessage: buildCheckErrorMessage(errorType, displayCmd, isCustom, stderrOutput),
		}
	}
	version := strings.TrimSpace(stdout.String())
	if version == "" {
		version = strings.TrimSpace(stderr.String())
	}
	if version == "" {
		version = "unknown"
	}
	analytics.TrackCheckSuccess(attempt, version)
	return spi.CheckResult{Success: true, Version: version, Location: resolved}
}

// DetectAgent reports whether Vibe has created sessions for the given project.
func (p *Provider) DetectAgent(projectPath string, helpOutput bool) bool {
	dirs, err := sessionDirsInProject(projectPath)
	if err != nil {
		slog.Debug("vibe: DetectAgent error", "error", err)
		return false
	}
	if len(dirs) > 0 {
		return true
	}
	if helpOutput {
		log.UserMessage("No Mistral Vibe sessions found for this project yet.\n")
		if root, rootErr := vibeSessionsRoot(); rootErr == nil {
			log.UserMessage("Vibe session store: %s\n", root)
		}
		log.UserMessage("Run vibe inside this project to create a session, then rerun `specstory sync vibe`.\n")
	}
	return false
}

// ExecAgentAndWatch runs vibe interactively (`specstory run vibe`) while
// watching the session store, invoking sessionCallback as vibe writes journal
// records so markdown generation and cloud sync happen live. It blocks until
// vibe exits.
func (p *Provider) ExecAgentAndWatch(projectPath string, customCommand string, resumeSessionID string, debugRaw bool, sessionCallback func(*spi.AgentChatSession)) (runErr error) {
	slog.Info("ExecAgentAndWatch: starting Mistral Vibe", "projectPath", projectPath, "sessionId", resumeSessionID)
	defer func() { slog.Info("ExecAgentAndWatch: Mistral Vibe run finished", "error", runErr) }()
	if resumeSessionID != "" {
		resumeSessionID = strings.TrimSpace(resumeSessionID)
		if resumeSessionID == "" {
			return fmt.Errorf("vibe: resume session id is empty after trimming whitespace")
		}
		slog.Info("ExecAgentAndWatch: resuming Vibe session", "sessionId", resumeSessionID)
	}

	SetWatcherCallback(sessionCallback)
	defer ClearWatcherCallback()
	SetWatcherDebugRaw(debugRaw)

	// Establish the watch before launching so startup errors are returned while
	// the terminal is still ours and the first session write cannot be missed.
	watcher, err := startProjectWatcher(spi.RunningAgentDir(projectPath))
	if err != nil {
		slog.Error("ExecAgentAndWatch: Vibe watcher startup failed", "error", err)
		return fmt.Errorf("vibe: failed to start session watcher: %w", err)
	}

	slog.Info("ExecAgentAndWatch: Vibe watcher ready", "projectPath", projectPath)
	err = ExecuteVibe(projectPath, customCommand, resumeSessionID)
	slog.Info("ExecAgentAndWatch: draining Vibe session saves")
	// Stop the watcher and join in-flight saves BEFORE the exit status is acted
	// on: vibe writes its journal right up to exit, and the callback for that
	// write is what saves the markdown.
	stopWatcher(watcher)
	if err != nil {
		var agentExit *spi.AgentExitError
		if errors.As(err, &agentExit) {
			return errors.Join(err, watcher.err)
		}
		return errors.Join(fmt.Errorf("vibe execution failed: %w", err), watcher.err)
	}
	return watcher.err
}

// WatchAgent watches for Vibe session activity (`specstory watch vibe`) and
// invokes sessionCallback with each parsed session. It does not launch vibe; it
// blocks until the context is cancelled.
func (p *Provider) WatchAgent(ctx context.Context, projectPath string, debugRaw bool, sessionCallback func(*spi.AgentChatSession)) (watchErr error) {
	slog.Info("WatchAgent: starting Mistral Vibe watcher", "projectPath", projectPath)
	defer func() { slog.Info("WatchAgent: Mistral Vibe watcher stopped", "error", watchErr) }()
	SetWatcherCallback(sessionCallback)
	defer ClearWatcherCallback()
	SetWatcherDebugRaw(debugRaw)

	watcher, err := startProjectWatcher(projectPath)
	if err != nil {
		slog.Error("WatchAgent: Vibe watcher startup failed", "error", err)
		return fmt.Errorf("vibe: failed to start watcher: %w", err)
	}
	slog.Info("WatchAgent: Vibe watcher ready", "projectPath", projectPath)
	select {
	case <-ctx.Done():
		slog.Info("WatchAgent: draining Vibe session saves")
		stopWatcher(watcher)
		return errors.Join(ctx.Err(), watcher.err)
	case <-watcher.done:
		stopWatcher(watcher)
		return watcher.err
	}
}

// GetAgentChatSession returns a single Vibe session by ID for the project.
func (p *Provider) GetAgentChatSession(projectPath, sessionID string, debugRaw bool) (*spi.AgentChatSession, error) {
	dir, err := findSessionDir(projectPath, sessionID)
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, nil
	}
	candidates, err := projectCandidates(projectPath)
	if err != nil {
		return nil, err
	}
	return parseToAgentSession(dir, candidates[0], debugRaw)
}

// GetAgentChatSessions returns all Vibe sessions for the project.
func (p *Provider) GetAgentChatSessions(projectPath string, debugRaw bool, progress spi.ProgressCallback) ([]spi.AgentChatSession, error) {
	dirs, err := sessionDirsInProject(projectPath)
	if err != nil {
		return nil, err
	}
	candidates, err := projectCandidates(projectPath)
	if err != nil {
		return nil, err
	}
	total := len(dirs)
	var result []spi.AgentChatSession
	for i, dir := range dirs {
		chat, parseErr := parseToAgentSession(dir, candidates[0], debugRaw)
		if parseErr != nil {
			slog.Warn("vibe: skipping session", "dir", dir, "error", parseErr)
		} else if chat != nil {
			result = append(result, *chat)
		}
		if progress != nil {
			progress(i+1, total)
		}
	}
	return result, nil
}

// parseToAgentSession parses one session directory into an AgentChatSession,
// writing debug-raw artifacts when debugRaw is true.
func parseToAgentSession(dir, projectPath string, debugRaw bool) (*spi.AgentChatSession, error) {
	meta, err := readSessionMeta(dir)
	if err != nil {
		return nil, err
	}
	snapshot, err := readJournal(dir, meta)
	if err != nil {
		return nil, err
	}
	data, err := snapshot.sessionData(dir, projectPath)
	if err != nil {
		return nil, err
	}
	if len(data.Exchanges) == 0 {
		return nil, nil // created but not used yet
	}
	if debugRaw {
		// meta.json is exported first because conversion used it. It stays out
		// of RawData, which is uploaded, because it names the local user.
		debugRecords := append([]json.RawMessage{meta.raw}, snapshot.records...)
		if dErr := writeDebugRaw(data.SessionID, debugRecords); dErr != nil {
			slog.Warn("vibe: debug-raw write failed", "sessionId", data.SessionID, "path", spi.GetDebugDir(data.SessionID), "error", dErr)
		}
	}
	data.Slug = deriveSlug(data)
	var raw strings.Builder
	for _, record := range snapshot.records {
		raw.Write(record)
		raw.WriteByte('\n')
	}
	return &spi.AgentChatSession{
		SessionID:   data.SessionID,
		CreatedAt:   data.CreatedAt,
		Slug:        data.Slug,
		SessionData: data,
		RawData:     raw.String(),
	}, nil
}

// GetAgentChatSessionByPath parses a single Vibe session directly from its
// native directory path, skipping the by-id discovery search. Implements
// spi.PathSessionReader so `specstory reindex` uses the O(N) path-keyed fast
// path instead of the O(N²) by-id lookup.
func (p *Provider) GetAgentChatSessionByPath(nativePath, originCwd string, debugRaw bool) (*spi.AgentChatSession, error) {
	return parseToAgentSession(nativePath, originCwd, debugRaw)
}

// ListAgentChatSessions returns lightweight metadata for all project sessions.
func (p *Provider) ListAgentChatSessions(projectPath string) ([]spi.SessionMetadata, error) {
	dirs, err := sessionDirsInProject(projectPath)
	if err != nil {
		return nil, err
	}
	result := make([]spi.SessionMetadata, 0, len(dirs))
	for _, dir := range dirs {
		scan, scanErr := scanVibeSession(dir)
		if scanErr != nil {
			slog.Debug("vibe: skipping unreadable session dir", "dir", dir, "error", scanErr)
			continue
		}
		if scan == nil || !scan.foundUser {
			continue
		}
		result = append(result, spi.SessionMetadata{
			SessionID: scan.sessionID,
			CreatedAt: scan.timestamp,
			Slug:      spi.GenerateFilenameFromUserMessage(scan.firstUserMessage),
			Name:      scanName(scan),
		})
	}
	return result, nil
}

// ListAllAgentChatSessions enumerates every Vibe session across all projects,
// each ref carrying its originating cwd (read from the session metadata).
func (p *Provider) ListAllAgentChatSessions() ([]spi.GlobalSessionRef, error) {
	return p.ListAllAgentChatSessionsProgress(nil)
}

// ListAllAgentChatSessionsProgress enumerates all Vibe sessions with live scan
// progress. Vibe stores one directory per session (meta.json + journal/*.jsonl
// + chunks/), not a flat set of .jsonl files, so the shared spi.ScanSessionsInParallel
// walker (which hands the scan callback individual *.jsonl file paths) cannot be
// used here; enumeration walks the session directories directly instead.
func (p *Provider) ListAllAgentChatSessionsProgress(r *spi.ScanReporter) ([]spi.GlobalSessionRef, error) {
	dirs, err := listSessionDirs()
	if err != nil {
		return nil, err
	}
	refs := make([]spi.GlobalSessionRef, 0, len(dirs))
	for _, dir := range dirs {
		ref, scanErr := scanSessionDirRef(dir)
		if scanErr != nil {
			// One malformed session must not abort the whole sweep.
			slog.Warn("reindex: failed to scan session", "agent", providerID, "path", dir, "error", scanErr)
			continue
		}
		if ref == nil {
			continue // no user message yet
		}
		refs = append(refs, *ref)
		r.Add(1)
	}
	return refs, nil
}

// scanSessionDirRef builds the GlobalSessionRef for one session directory. A
// panic while parsing is converted into an error so a single malformed session
// is logged and skipped rather than crashing the enumeration sweep.
func scanSessionDirRef(dir string) (ref *spi.GlobalSessionRef, err error) {
	defer func() {
		if r := recover(); r != nil {
			ref, err = nil, fmt.Errorf("panic scanning session: %v", r)
		}
	}()
	scan, err := scanVibeSession(dir)
	if err != nil {
		return nil, err
	}
	if scan == nil {
		return nil, nil
	}
	ref = scanToGlobalRef(scan, dir)
	// Appending to a journal file does not move the session directory's own
	// mtime, so fingerprint the files the session spans, as the watcher does.
	if stamp, sErr := sessionStamp(dir); sErr == nil {
		ref.Fingerprint = &spi.SessionFingerprint{Size: stamp.size, Mtime: stamp.mtime.UnixMilli()}
	}
	return ref, nil
}
