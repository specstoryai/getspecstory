package copilotide

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/analytics"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/log"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/vscode"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// Variant identifies which VS Code distribution a Provider instance targets.
// The Copilot chat storage layout is identical between VS Code and VS Code
// Insiders — only the application identity differs — so a single provider
// implementation serves both when instantiated with the right variant.
type Variant struct {
	ID          string // provider ID used for registration and in generated session data
	AppName     string // user-facing application label (e.g. "VS Code Insiders")
	DataDirName string // application data directory name under the OS config root (e.g. "Code - Insiders")
	Command     string // CLI launcher expected on PATH (e.g. "code-insiders")
	BundleName  string // macOS app bundle name, for running-process detection (e.g. "Visual Studio Code - Insiders")
}

// VSCode and VSCodeInsiders are the two distributions this provider supports.
var (
	VSCode = Variant{
		ID:          "copilotide",
		AppName:     "VS Code",
		DataDirName: "Code",
		Command:     "code",
		BundleName:  "Visual Studio Code",
	}

	VSCodeInsiders = Variant{
		ID:          "copilotide-insiders",
		AppName:     "VS Code Insiders",
		DataDirName: "Code - Insiders",
		Command:     "code-insiders",
		BundleName:  "Visual Studio Code - Insiders",
	}

	// VSCodium runs Copilot via a sideloaded VSIX (the extension is not on Open
	// VSX), but the chat session store is VS Code OSS core code, so the storage
	// layout is identical to stock VS Code.
	VSCodium = Variant{
		ID:          "copilotide-vscodium",
		AppName:     "VSCodium",
		DataDirName: "VSCodium",
		Command:     "codium",
		BundleName:  "VSCodium",
	}

	VSCodiumInsiders = Variant{
		ID:          "copilotide-vscodium-insiders",
		AppName:     "VSCodium Insiders",
		DataDirName: "VSCodium - Insiders",
		Command:     "codium-insiders",
		BundleName:  "VSCodium - Insiders",
	}
)

// Provider implements the SPI Provider interface for the Copilot chat built
// into a VS Code distribution (stock VS Code or VS Code Insiders).
type Provider struct {
	variant Variant

	// findWorkspaceForReconstruction is the workspace lookup used by the resume
	// flow. Held as an instance field (not a package var) so each variant
	// resolves against its own storage and tests can patch it per instance.
	findWorkspaceForReconstruction func(projectPath string) (*vscode.WorkspaceEntry, error)
}

// NewProvider creates a Copilot IDE provider for the given VS Code variant.
func NewProvider(variant Variant) *Provider {
	p := &Provider{variant: variant}
	// Reconstruction targets mint a workspace entry when the project was never
	// opened in this variant, so a resume into a brand-new folder just works.
	p.findWorkspaceForReconstruction = p.ensureWorkspaceForReconstruction
	return p
}

// Name returns the human-readable name of this provider
func (p *Provider) Name() string {
	return p.variant.AppName + " Copilot IDE"
}

// Check verifies the variant's workspace storage exists and returns info
func (p *Provider) Check(customCommand string) spi.CheckResult {
	attempt := analytics.CheckAttempt{Provider: p.variant.ID}
	slog.Debug("Check: Checking Copilot installation", "app", p.variant.AppName)

	// Check for workspace storage directory
	storagePath, err := checkWorkspaceStorage(p.variant)
	if err != nil {
		errorType := spi.ClassifyCheckError(err)
		analytics.TrackCheckFailure(attempt, errorType, err.Error(), "")
		return spi.CheckResult{
			Success:      false,
			ErrorType:    errorType,
			Version:      "",
			Location:     storagePath,
			ErrorMessage: fmt.Sprintf("Cannot access %s workspace storage: %v", p.variant.AppName, err),
		}
	}

	slog.Debug("Copilot check successful", "app", p.variant.AppName, "storagePath", storagePath)

	attempt.Location = storagePath
	analytics.TrackCheckSuccess(attempt, "")

	return spi.CheckResult{
		Success: true,
		// The app's version would be discoverable via `code --version`, but Check
		// also gates provider availability in latency-sensitive paths (search,
		// session TUI) across four registered variants, so no subprocess is spawned
		// and no version is reported rather than a label that isn't actually one.
		Version:      "",
		Location:     storagePath,
		ErrorMessage: "",
	}
}

// DetectAgent checks if Copilot has been used in the given project path
func (p *Provider) DetectAgent(projectPath string, helpOutput bool) bool {
	slog.Debug("DetectAgent: Checking for Copilot activity", "app", p.variant.AppName, "projectPath", projectPath)

	// Try to find all workspaces for project (WSL may have multiple entries)
	workspaces, err := p.FindAllWorkspacesForProject(projectPath)
	if err != nil {
		slog.Debug("No workspace found for project", "projectPath", projectPath, "error", err)
		if helpOutput {
			fmt.Printf("\n❌ No %s Copilot workspace found for this project\n", p.variant.AppName)
			fmt.Printf("  • Project path: %s\n", projectPath)
			fmt.Printf("  • Workspace storage: %s\n", p.workspaceStoragePath())
			fmt.Printf("  • %s needs to be opened in this directory at least once\n", p.variant.AppName)
			fmt.Println()
		}
		return false
	}

	// Check if any workspace has chat sessions
	totalSessions := 0
	for _, ws := range workspaces {
		sessionFiles, err := LoadAllSessionFiles(ws.Dir)
		if err != nil {
			continue
		}
		totalSessions += len(sessionFiles)
	}

	if totalSessions == 0 {
		slog.Debug("No chat sessions found in any workspace")
		if helpOutput {
			fmt.Printf("\n❌ No %s Copilot chat sessions found\n", p.variant.AppName)
			fmt.Printf("  • Workspaces found: %d\n", len(workspaces))
			fmt.Printf("  • Create at least one chat session in %s Copilot\n", p.variant.AppName)
			fmt.Println()
		}
		return false
	}

	slog.Debug("Copilot activity detected", "app", p.variant.AppName, "sessionCount", totalSessions)
	return true
}

// GetAgentChatSession retrieves a single chat session by ID.
// Returns (nil, nil) when the session is not found — the SPI not-found
// contract — reserving errors for real failures (e.g. an unparseable file).
func (p *Provider) GetAgentChatSession(projectPath string, sessionID string, debugRaw bool) (*spi.AgentChatSession, error) {
	slog.Debug("GetAgentChatSession", "projectPath", projectPath, "sessionID", sessionID, "debugRaw", debugRaw)

	// No matching workspace means this provider simply doesn't have the
	// session — a normal outcome when callers probe every provider for an ID.
	// A project can match several entries (WSL records it under multiple URI
	// forms), and the session lives in exactly one of them, so try each.
	workspaces, err := p.FindAllWorkspacesForProject(projectPath)
	if err != nil {
		slog.Debug("No workspace found for project", "projectPath", projectPath, "error", err)
		return nil, nil
	}

	// The same session can appear in more than one matching entry, enumerated
	// in workspace-hash order — so an empty copy can precede the populated one,
	// the same ordering trap forEachUniqueSession guards against. Prefer the
	// first content-bearing copy; keep an empty copy only as a fallback so
	// explicitly requesting a genuinely empty session still returns it.
	var fallback *spi.AgentChatSession
	var fallbackRaw *VSCodeComposer
	for _, ws := range workspaces {
		session, err := LoadSessionByID(ws.Dir, sessionID)
		if errors.Is(err, errSessionNotFound) {
			slog.Debug("Session not found in workspace", "sessionID", sessionID, "workspace", ws.Dir)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("failed to load session: %w", err)
		}

		// Load state file (optional)
		state, err := LoadStateFile(ws.Dir, sessionID)
		if err != nil {
			slog.Warn("Failed to load state file", "sessionId", sessionID, "error", err)
		}

		// Convert to AgentChatSession
		agentSession := p.ConvertToSessionData(*session, projectPath, state)

		if len(session.Requests) == 0 && !hasEditingActivity(state) {
			slog.Debug("Session copy has no content, checking remaining workspaces",
				"sessionID", sessionID, "workspace", ws.Dir)
			if fallback == nil {
				fallback = &agentSession
				fallbackRaw = session
			}
			continue
		}

		// Write debug files if requested
		if debugRaw {
			if err := WriteDebugFiles(session, sessionID); err != nil {
				slog.Warn("Failed to write debug files", "error", err)
			}
		}

		return &agentSession, nil
	}

	if fallback != nil && debugRaw {
		if err := WriteDebugFiles(fallbackRaw, sessionID); err != nil {
			slog.Warn("Failed to write debug files", "error", err)
		}
	}
	return fallback, nil
}

// GetAgentChatSessions retrieves all chat sessions for the given project path
func (p *Provider) GetAgentChatSessions(projectPath string, debugRaw bool, progress spi.ProgressCallback) ([]spi.AgentChatSession, error) {
	slog.Debug("GetAgentChatSessions", "projectPath", projectPath, "debugRaw", debugRaw)

	// Find all workspaces for project (WSL may have multiple entries)
	workspaces, err := p.FindAllWorkspacesForProject(projectPath)
	if err != nil {
		return nil, fmt.Errorf("failed to find workspace: %w", err)
	}

	allSources := collectSessionSources(workspaces)

	var sessions []spi.AgentChatSession
	processedCount := 0
	totalCount := len(allSources)

	forEachUniqueSession(allSources, func(composer *VSCodeComposer, state *VSCodeStateFile) {
		// Convert to AgentChatSession
		session := p.ConvertToSessionData(*composer, projectPath, state)
		sessions = append(sessions, session)

		// Write debug files if requested
		if debugRaw {
			if err := WriteDebugFiles(composer, composer.SessionID); err != nil {
				slog.Warn("Failed to write debug files", "sessionId", composer.SessionID, "error", err)
			}
		}

		// Report progress
		processedCount++
		if progress != nil {
			progress(processedCount, totalCount)
		}
	})

	slog.Debug("Loaded sessions", "count", len(sessions))
	return sessions, nil
}

// sessionSource pairs a chat session file with the workspace directory it was
// found in, so downstream loading can also locate the session's state file.
type sessionSource struct {
	file         string
	workspaceDir string
}

// collectSessionSources gathers session files from every workspace entry
// matching the project. A workspace whose files cannot be listed is logged and
// skipped so one bad workspace doesn't hide the other workspaces' sessions.
func collectSessionSources(workspaces []vscode.WorkspaceEntry) []sessionSource {
	var sources []sessionSource
	for _, ws := range workspaces {
		files, err := LoadAllSessionFiles(ws.Dir)
		if err != nil {
			slog.Warn("Failed to load session files from workspace", "workspaceID", ws.ID, "error", err)
			continue
		}
		for _, f := range files {
			sources = append(sources, sessionSource{file: f, workspaceDir: ws.Dir})
		}
	}
	return sources
}

// forEachUniqueSession loads each source and hands the surviving sessions to
// handle together with their optional editing state. Skipped along the way:
// files that fail to parse, duplicate session IDs (under WSL the same project
// is recorded under multiple workspace entries, and the same session can
// appear in more than one), and sessions with neither chat messages nor
// editing activity. Among content-bearing copies of the same session, first
// wins.
func forEachUniqueSession(sources []sessionSource, handle func(composer *VSCodeComposer, state *VSCodeStateFile)) {
	seenIDs := make(map[string]bool)

	for _, src := range sources {
		composer, err := LoadSessionFile(src.file)
		if err != nil {
			slog.Warn("Failed to load session", "file", src.file, "error", err)
			continue
		}

		// Skip copies of a session that was already handled
		if seenIDs[composer.SessionID] {
			continue
		}

		// Load state file (optional)
		state, err := LoadStateFile(src.workspaceDir, composer.SessionID)
		if err != nil {
			slog.Warn("Failed to load state file", "sessionId", composer.SessionID, "error", err)
		}

		// Check if session has content (either chat messages or editing operations)
		hasConversations := len(composer.Requests) > 0
		hasEditingOperations := hasEditingActivity(state)

		if !hasConversations && !hasEditingOperations {
			slog.Debug("Skipping empty session (no chat or editing activity)", "sessionId", composer.SessionID)
			continue
		}

		// Mark seen only after the content check: workspace enumeration order is by
		// workspace hash, not recency, so an empty copy encountered first must not
		// claim the ID and suppress a populated copy from another workspace entry.
		seenIDs[composer.SessionID] = true
		handle(composer, state)
	}
}

// ListAgentChatSessions retrieves lightweight metadata for all sessions
func (p *Provider) ListAgentChatSessions(projectPath string) ([]spi.SessionMetadata, error) {
	slog.Debug("ListAgentChatSessions: Loading Copilot session list",
		"app", p.variant.AppName, "projectPath", projectPath)

	// Step 1: Find all workspaces for project (WSL may have multiple entries)
	workspaces, err := p.FindAllWorkspacesForProject(projectPath)
	if err != nil {
		slog.Debug("No workspace found for project", "error", err)
		return []spi.SessionMetadata{}, nil // Return empty list if no workspace
	}

	slog.Debug("Found workspaces for project", "workspaceCount", len(workspaces))

	// Step 2: Collect session files from all matching workspaces
	allSources := collectSessionSources(workspaces)
	if len(allSources) == 0 {
		slog.Debug("No session files found in any workspace")
		return []spi.SessionMetadata{}, nil
	}

	slog.Debug("Loaded session files from all workspaces", "count", len(allSources))

	// Step 3: Extract metadata for each session
	metadataList := make([]spi.SessionMetadata, 0, len(allSources))
	forEachUniqueSession(allSources, func(composer *VSCodeComposer, _ *VSCodeStateFile) {
		metadataList = append(metadataList, extractCopilotIDESessionMetadata(composer))
	})

	slog.Info("Listed Copilot sessions",
		"app", p.variant.AppName,
		"totalFiles", len(allSources),
		"sessionCount", len(metadataList))

	return metadataList, nil
}

// ExecAgentAndWatch opens the VS Code variant at the project path and then watches the
// workspace's chat store, auto-saving session updates via sessionCallback. VS Code
// Copilot is an IDE, not a CLI: there is no child process whose exit ends the session,
// so this blocks until the user interrupts (Ctrl-C) rather than until an agent exits.
//
// The resume flow (resumeSessionID != "") arrives here after ReconstructSession has
// already written the imported session into the workspace's chat store — the "session
// is ready" note only makes sense in that case, not on a plain `specstory run`.
// (Mirrors the Cursor IDE provider's behavior.)
func (p *Provider) ExecAgentAndWatch(projectPath string, customCommand string, resumeSessionID string, debugRaw bool, sessionCallback func(*spi.AgentChatSession)) error {
	if resumeSessionID != "" {
		// Reconstruction held the write until the app was quit, and the open
		// below starts it fresh — which is when the Chat panel reads the index.
		log.UserMessage("\nSession is ready — it will appear in %s's Chat panel.\n", p.variant.AppName)
	}
	if err := p.openApp(projectPath, customCommand); err != nil {
		// Opening is best-effort; a failure here should not surface as a hard error
		// since the user can open the IDE manually and watching still works.
		slog.Debug("Could not open the IDE automatically", "app", p.variant.AppName, "error", err)
		log.UserMessage("Open %s manually in: %s\n", p.variant.AppName, projectPath)
		if errors.Is(err, vscode.ErrCLIMissing) {
			log.UserMessage("To let SpecStory open the project for you, install the `%s` shell command:\n", p.variant.Command)
			log.UserMessage("open the command palette in %s (Cmd/Ctrl+Shift+P) and run \"Shell Command: Install '%s' command in PATH\".\n", p.variant.AppName, p.variant.Command)
		}
	}

	log.UserMessage("Watching %s Copilot sessions in this project — press Ctrl-C to stop.\n", p.variant.AppName)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// The project's workspace entry won't exist yet if this project has never
	// been opened in this VS Code variant — the open above creates it a moment
	// later, once the IDE actually opens the folder. WatchAgent below waits for
	// it silently; this loop exists purely for terminal feedback, so the user
	// knows why nothing is happening yet and when the connection was made.
	waited := false
	for {
		if _, err := p.findWorkspaceForProject(projectPath, false); err == nil {
			break
		}
		if !waited {
			log.UserMessage("Waiting for %s to open this project...\n", p.variant.AppName)
			waited = true
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
	if waited {
		log.UserMessage("%s opened the project — auto-saving Copilot chats.\n", p.variant.AppName)
	}

	// Retry loop for transient watcher failures (e.g. fsnotify setup errors);
	// the workspace is known to exist by now.
	for {
		err := p.WatchAgent(ctx, projectPath, debugRaw, sessionCallback)
		if ctx.Err() != nil || err == nil {
			return nil
		}
		slog.Debug("Copilot watcher failed, retrying", "app", p.variant.AppName, "error", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(5 * time.Second):
		}
	}
}

// openApp launches the VS Code variant at the given project path via the shared
// lineage launcher, using the variant's own CLI (`code`, `code-insiders`, …). A
// custom command (from --command or the matching *_cmd config entry) overrides
// the launcher binary and prepends extra arguments before the project path.
// vscode.ErrCLIMissing surfaces when the variant's own CLI is not installed so
// the caller can print installation guidance.
func (p *Provider) openApp(projectPath, customCommand string) error {
	return vscode.OpenApp(p.variant.AppName, p.variant.Command, customCommand, projectPath)
}

// ListAllAgentChatSessions enumerates every VS Code Copilot session across all
// workspaces, regardless of project. OriginCwd is resolved from each workspace's
// workspace.json (folder URI, or the .code-workspace file path for multi-root
// workspaces — findWorkspaceForProject matches both back). NativePath is the session
// file itself. Lightweight: sessions are read for metadata only, no SessionData parse.
func (p *Provider) ListAllAgentChatSessions() ([]spi.GlobalSessionRef, error) {
	slog.Debug("ListAllAgentChatSessions: enumerating all Copilot sessions", "app", p.variant.AppName)

	storagePath := p.workspaceStoragePath()
	if storagePath == "" {
		// No workspace storage means this VS Code variant was never used here — nothing to index.
		return []spi.GlobalSessionRef{}, nil
	}

	entries, err := os.ReadDir(storagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read workspace storage directory: %w", err)
	}

	// A session can exist as both <id>.json (older) and <id>.jsonl (newer) — keep one
	// ref per session ID, preferring the .jsonl file (matching LoadSessionByID).
	refByID := make(map[string]spi.GlobalSessionRef)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		workspaceDir := filepath.Join(storagePath, entry.Name())
		collectWorkspaceSessionRefs(workspaceDir, refByID)
	}

	refs := make([]spi.GlobalSessionRef, 0, len(refByID))
	for _, ref := range refByID {
		refs = append(refs, ref)
	}

	slog.Info("Listed all Copilot sessions", "app", p.variant.AppName, "count", len(refs))
	return refs, nil
}

// collectWorkspaceSessionRefs adds one GlobalSessionRef per non-empty session in the
// given workspace storage directory to refByID. Workspaces without a resolvable
// workspace.json or without chat sessions are skipped silently — both are normal
// (settings-only workspaces, projects where Copilot chat was never used).
func collectWorkspaceSessionRefs(workspaceDir string, refByID map[string]spi.GlobalSessionRef) {
	workspaceJSON, err := vscode.ReadWorkspaceJSON(GetWorkspaceMetadataPath(workspaceDir))
	if err != nil {
		slog.Debug("Skipping workspace directory (no valid workspace.json)",
			"workspaceDir", workspaceDir, "error", err)
		return
	}

	// Prefer the multi-root workspace URI over the single folder URI, matching
	// findWorkspaceForProject, so OriginCwd round-trips through the same matcher.
	workspaceURI := workspaceJSON.PrimaryURI()
	if workspaceURI == "" {
		return
	}
	originCwd, err := vscode.URIToPath(workspaceURI)
	if err != nil {
		slog.Debug("Skipping workspace directory (invalid URI)",
			"workspaceDir", workspaceDir, "uri", workspaceURI, "error", err)
		return
	}

	sessionFiles, err := LoadAllSessionFiles(workspaceDir)
	if err != nil {
		// Most commonly the chatSessions directory does not exist — not an error.
		slog.Debug("No chat sessions in workspace", "workspaceDir", workspaceDir, "error", err)
		return
	}

	for _, sessionFile := range sessionFiles {
		composer, err := LoadSessionFile(sessionFile)
		if err != nil {
			slog.Warn("Failed to load session file", "file", sessionFile, "error", err)
			continue
		}

		// Same emptiness rule as ListAgentChatSessions: skip sessions with neither
		// chat messages nor editing operations so the index only holds real sessions.
		state, err := LoadStateFile(workspaceDir, composer.SessionID)
		if err != nil {
			slog.Warn("Failed to load state file", "sessionId", composer.SessionID, "error", err)
		}
		if len(composer.Requests) == 0 && !hasEditingActivity(state) {
			slog.Debug("Skipping empty session", "sessionId", composer.SessionID)
			continue
		}

		// Prefer the .jsonl file when the same session exists in both formats.
		if existing, seen := refByID[composer.SessionID]; seen {
			if strings.HasSuffix(existing.NativePath, ".jsonl") || !strings.HasSuffix(sessionFile, ".jsonl") {
				continue
			}
		}

		meta := extractCopilotIDESessionMetadata(composer)
		refByID[composer.SessionID] = spi.GlobalSessionRef{
			SessionID:  meta.SessionID,
			CreatedAt:  meta.CreatedAt,
			Slug:       meta.Slug,
			Name:       meta.Name,
			NativePath: sessionFile,
			OriginCwd:  originCwd,
		}
	}
}

// WatchAgent watches for new/updated chat sessions
func (p *Provider) WatchAgent(ctx context.Context, projectPath string, debugRaw bool, sessionCallback func(*spi.AgentChatSession)) error {
	slog.Debug("WatchAgent", "projectPath", projectPath, "debugRaw", debugRaw)

	// The workspace lookup must not require a chatSessions directory: that
	// directory only appears with the workspace's first Copilot chat, and the
	// watcher waits for its creation. Requiring it here would keep a watch
	// started before the first chat from ever seeing it.
	//
	// The workspace entry itself may also not exist yet — a watch can start
	// before the project is ever opened in this VS Code variant. Erroring here
	// would permanently disable this provider for the multi-provider watch, so
	// wait for the entry instead. Polled rather than fsnotify-watched: a new
	// entry is a fresh hash directory under workspaceStorage whose match is
	// only knowable by re-running the lookup, so an event would trigger the
	// same scan the poll does.
	var workspace *vscode.WorkspaceEntry
	loggedWaiting := false
	for {
		ws, err := p.findWorkspaceForProject(projectPath, false)
		if err == nil {
			workspace = ws
			break
		}
		if !loggedWaiting {
			slog.Info("No workspace for project yet; waiting for it to be opened",
				"app", p.variant.AppName, "projectPath", projectPath)
			loggedWaiting = true
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}

	// Start watching the chatSessions directory. Watching targets one directory,
	// so this takes the entry the IDE itself would open rather than every match.
	return p.WatchChatSessions(ctx, workspace.Dir, projectPath, debugRaw, sessionCallback)
}

// extractCopilotIDESessionMetadata extracts lightweight session metadata from a VSCodeComposer
// without fully parsing the conversation
func extractCopilotIDESessionMetadata(composer *VSCodeComposer) spi.SessionMetadata {
	// Use session ID
	sessionID := composer.SessionID

	// Convert timestamp (milliseconds to ISO 8601)
	createdAt := FormatTimestamp(composer.CreationDate)

	// Generate slug using existing GenerateSlug function
	slug := GenerateSlug(*composer)

	// Generate human-readable name
	name := generateCopilotIDESessionName(composer)

	return spi.SessionMetadata{
		SessionID: sessionID,
		CreatedAt: createdAt,
		Slug:      slug,
		Name:      name,
	}
}

// generateCopilotIDESessionName creates a human-readable session name from composer data
func generateCopilotIDESessionName(composer *VSCodeComposer) string {
	// Prefer custom title if available (it's already human-readable)
	if composer.CustomTitle != "" {
		return spi.GenerateReadableName(composer.CustomTitle)
	}

	// Use name if available
	if composer.Name != "" {
		return spi.GenerateReadableName(composer.Name)
	}

	// Otherwise, use first request message
	if len(composer.Requests) > 0 {
		firstMsg := composer.Requests[0].Message.Text
		if firstMsg != "" {
			return spi.GenerateReadableName(firstMsg)
		}
	}

	// Fallback to empty string (shouldn't happen with non-empty conversations)
	return ""
}

// hasEditingActivity checks if a state file contains editing operations
func hasEditingActivity(state *VSCodeStateFile) bool {
	if state == nil {
		return false
	}

	// Version 2 format: check timeline.operations
	if state.Timeline != nil && len(state.Timeline.Operations) > 0 {
		return true
	}

	// Version 1 format: check recentSnapshot for entries
	if state.RecentSnapshot != nil {
		// Handle array format
		if stopsArray, ok := state.RecentSnapshot.([]any); ok {
			for _, stopData := range stopsArray {
				if stopMap, ok := stopData.(map[string]any); ok {
					if entriesData, ok := stopMap["entries"].([]any); ok && len(entriesData) > 0 {
						return true
					}
				}
			}
		}
		// Handle object format
		if stopMap, ok := state.RecentSnapshot.(map[string]any); ok {
			if entriesData, ok := stopMap["entries"].([]any); ok && len(entriesData) > 0 {
				return true
			}
		}
	}

	return false
}
