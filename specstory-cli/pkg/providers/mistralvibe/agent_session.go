package mistralvibe

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// sessionData maps the replayed journal snapshot into the unified
// schema.SessionData. Entries are grouped into exchanges by turnId (a new user
// message starts a new turn); within a turn, entries are ordered by createdAt.
func (snapshot *sessionSnapshot) sessionData(sessionDir, projectPath string) (*schema.SessionData, error) {
	meta := snapshot.meta
	if meta == nil {
		return nil, fmt.Errorf("vibe: no session metadata for %s", sessionDir)
	}
	if meta.SessionID == "" {
		return nil, fmt.Errorf("vibe: session metadata in %s has no session_id", sessionDir)
	}

	workspaceRoot := metaCwd(meta)
	if workspaceRoot == "" {
		workspaceRoot = projectPath
	}
	if workspaceRoot == "" {
		var err error
		workspaceRoot, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("vibe: resolving workspace fallback: %w", err)
		}
		workspaceRoot, err = spi.GetCanonicalPath(workspaceRoot)
		if err != nil {
			return nil, fmt.Errorf("vibe: canonicalizing workspace fallback: %w", err)
		}
	}

	model := metaModel(meta)
	createdAt := meta.StartTime
	if createdAt == "" {
		createdAt = isoFromMillis(firstEntryCreatedAt(snapshot.entries))
	}

	exchanges := snapshot.buildExchanges(model)
	enrichToolMessages(exchanges, workspaceRoot)

	return &schema.SessionData{
		SchemaVersion: schema.CurrentSchemaVersion,
		Provider: schema.ProviderInfo{
			ID:      providerID,
			Name:    providerName,
			Version: "unknown", // Vibe does not record its release inside the session store.
		},
		SessionID:     meta.SessionID,
		CreatedAt:     createdAt,
		WorkspaceRoot: workspaceRoot,
		Exchanges:     exchanges,
	}, nil
}

// firstEntryCreatedAt returns the earliest createdAt across entries, or 0.
func firstEntryCreatedAt(entries []*projectionEntry) int64 {
	var earliest int64
	for _, e := range entries {
		if e.CreatedAt > 0 && (earliest == 0 || e.CreatedAt < earliest) {
			earliest = e.CreatedAt
		}
	}
	return earliest
}

// isoFromMillis converts a Unix millisecond timestamp to an RFC 3339 string.
// Returns "" for a zero timestamp.
func isoFromMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

// buildExchanges groups the ordered projection entries into schema exchanges.
// A user message starts a new exchange; assistant messages, reasoning, and
// tool-call effects append to the current exchange.
func (snapshot *sessionSnapshot) buildExchanges(model string) []schema.Exchange {
	entries := snapshot.orderedEntries()
	var exchanges []schema.Exchange
	var current *schema.Exchange
	commit := func() {
		if current != nil && len(current.Messages) > 0 {
			exchanges = append(exchanges, *current)
		}
	}
	for _, e := range entries {
		switch e.Type {
		case entryMessage:
			switch e.Role {
			case roleUser:
				msg := buildUserMessage(e)
				if msg == nil {
					continue
				}
				commit()
				current = &schema.Exchange{
					ExchangeID: e.TurnID,
					StartTime:  isoFromMillis(e.CreatedAt),
					EndTime:    isoFromMillis(e.CreatedAt),
					Messages:   []schema.Message{*msg},
				}
				if current.ExchangeID == "" {
					current.ExchangeID = e.ID
				}
			case roleAssistant:
				current = snapshot.appendAssistant(current, e, model)
			}
		case entryReasoning:
			current = snapshot.appendReasoning(current, e, model)
		case entryEffect:
			current = snapshot.appendEffect(current, e, model)
		}
	}
	commit()
	return exchanges
}

// ensureExchange returns the current exchange, creating one if none exists yet
// (e.g. a session whose first entry is an assistant message).
func ensureExchange(current *schema.Exchange, e *projectionEntry) *schema.Exchange {
	if current == nil {
		current = &schema.Exchange{
			ExchangeID: e.TurnID,
			StartTime:  isoFromMillis(e.CreatedAt),
		}
		if current.ExchangeID == "" {
			current.ExchangeID = e.ID
		}
	}
	return current
}

// appendAssistant appends an assistant message entry to the current exchange.
func (snapshot *sessionSnapshot) appendAssistant(current *schema.Exchange, e *projectionEntry, model string) *schema.Exchange {
	parts := textContentParts(e.Content)
	if len(parts) == 0 {
		return current
	}
	current = ensureExchange(current, e)
	msg := schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleAgent,
		Model:     model,
		Content:   parts,
		Usage:     snapshot.usageForEntry(e),
	}
	current.Messages = append(current.Messages, msg)
	current.EndTime = isoFromMillis(e.UpdatedAt)
	return current
}

// appendReasoning appends a reasoning entry to the current exchange as a
// thinking content part on an agent message.
func (snapshot *sessionSnapshot) appendReasoning(current *schema.Exchange, e *projectionEntry, model string) *schema.Exchange {
	if strings.TrimSpace(e.Text) == "" {
		return current
	}
	current = ensureExchange(current, e)
	msg := schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleAgent,
		Model:     model,
		Content: []schema.ContentPart{{
			Type: schema.ContentTypeThinking,
			Text: e.Text,
		}},
		Usage: snapshot.usageForEntry(e),
	}
	current.Messages = append(current.Messages, msg)
	current.EndTime = isoFromMillis(e.UpdatedAt)
	return current
}

// appendEffect appends a tool-call (effect) entry to the current exchange as an
// agent message carrying a ToolInfo.
func (snapshot *sessionSnapshot) appendEffect(current *schema.Exchange, e *projectionEntry, model string) *schema.Exchange {
	if e.Detail == nil || e.Detail.ToolName == "" {
		return current
	}
	current = ensureExchange(current, e)
	tool := &schema.ToolInfo{
		Name:  e.Detail.ToolName,
		Type:  classifyToolType(e.Detail.ToolName),
		UseID: e.ToolCallID,
		Input: e.Detail.Input,
	}
	if e.State != nil {
		tool.Output = buildToolOutput(e.State)
	}
	if e.ToolCallID == "" {
		tool.UseID = e.ID
	}
	msg := schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleAgent,
		Model:     model,
		Tool:      tool,
	}
	current.Messages = append(current.Messages, msg)
	current.EndTime = isoFromMillis(e.UpdatedAt)
	return current
}

// usageForEntry finds the token usage recorded for the action that produced
// this entry. Assistant message ids embed the action id
// ("assistant-<action_id>") and reasoning ids embed it too
// ("reasoning-<action_id>-<n>").
func (snapshot *sessionSnapshot) usageForEntry(e *projectionEntry) *schema.Usage {
	if len(snapshot.usage) == 0 {
		return nil
	}
	actionID := extractActionID(e.ID)
	if actionID == "" {
		return nil
	}
	u, ok := snapshot.usage[actionID]
	if !ok {
		return nil
	}
	return mapUsage(u)
}

// extractActionID recovers the action UUID embedded in an entry id of the form
// "assistant-<uuid>" or "reasoning-<uuid>-<n>".
func extractActionID(entryID string) string {
	for _, prefix := range []string{"assistant-", "reasoning-"} {
		if rest, ok := strings.CutPrefix(entryID, prefix); ok {
			// Reasoning ids carry a trailing "-<n>" segment; the action id is
			// the UUID, which itself contains dashes. A UUID has 5 dash-separated
			// groups (8-4-4-4-12); strip a trailing numeric segment if present.
			parts := strings.Split(rest, "-")
			if len(parts) >= 5 {
				return strings.Join(parts[:5], "-")
			}
			return rest
		}
	}
	return ""
}

// mapUsage converts a Vibe action usage object to the schema Usage.
func mapUsage(u *actionUsage) *schema.Usage {
	if u == nil {
		return nil
	}
	return &schema.Usage{
		InputTokens:              int(u.InputTokens),
		OutputTokens:             int(u.OutputTokens),
		CachedInputTokens:        int(u.CachedInputTokens),
		CacheCreationInputTokens: int(u.CacheWriteTokens),
		ReasoningOutputTokens:    int(u.ReasoningTokens),
	}
}

// buildUserMessage maps a user message entry to a schema user Message.
func buildUserMessage(e *projectionEntry) *schema.Message {
	parts := textContentParts(e.Content)
	if len(parts) == 0 {
		return nil
	}
	return &schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleUser,
		Content:   parts,
	}
}

// textContentParts converts entry content blocks to schema ContentParts,
// keeping only non-empty text blocks.
func textContentParts(blocks []contentPart) []schema.ContentPart {
	var parts []schema.ContentPart
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, schema.ContentPart{Type: schema.ContentTypeText, Text: b.Text})
		}
	}
	return parts
}

// buildToolOutput constructs the ToolInfo.Output map from an effect entry's
// final state.
func buildToolOutput(state *effectState) map[string]any {
	out := map[string]any{}
	if state.Output != nil {
		for k, v := range state.Output {
			out[k] = v
		}
	}
	if state.OutputText != "" {
		out["content"] = state.OutputText
	}
	if status, ok := out["type"].(string); ok {
		out["is_error"] = status == "error"
	}
	if len(out) == 0 && state.Status != "" {
		out["status"] = state.Status
	}
	return out
}

// enrichToolMessages populates PathHints and Summary/FormattedMarkdown on tool
// messages after tool results are merged.
func enrichToolMessages(exchanges []schema.Exchange, workspaceRoot string) {
	for i := range exchanges {
		for j := range exchanges[i].Messages {
			msg := &exchanges[i].Messages[j]
			if msg.Tool == nil {
				continue
			}
			msg.PathHints = extractPathHints(msg.Tool.Name, msg.Tool.Input, workspaceRoot)
			summary, markdown := formatToolMarkdown(msg.Tool)
			if summary != "" {
				msg.Tool.Summary = &summary
			}
			if markdown != "" {
				msg.Tool.FormattedMarkdown = &markdown
			}
		}
	}
}

// extractPathHints derives file-path hints from the argument shapes of Vibe's
// built-in tools. Unknown tools remain generic until their path semantics are
// known.
func extractPathHints(name string, input map[string]any, workspaceRoot string) []string {
	switch toolBaseName(name) {
	case "read_file", "write_file", "edit", "grep", "glob", "ls", "find":
		if path, ok := input["path"].(string); ok && path != "" {
			return []string{spi.NormalizePath(path, workspaceRoot)}
		}
		if path, ok := input["file_path"].(string); ok && path != "" {
			return []string{spi.NormalizePath(path, workspaceRoot)}
		}
	case "bash":
		if command, ok := input["command"].(string); ok {
			return spi.ExtractShellPathHints(command, workspaceRoot, workspaceRoot)
		}
	}
	return nil
}

// toolBaseName strips the dot-qualified group prefix from a Vibe tool name:
// "file_system.read_file" -> "read_file", "bash" -> "bash".
func toolBaseName(name string) string {
	if idx := strings.LastIndex(name, "."); idx >= 0 {
		return name[idx+1:]
	}
	return name
}

// classifyToolType maps Vibe tool names to the schema tool-type taxonomy.
func classifyToolType(name string) string {
	switch toolBaseName(strings.ToLower(name)) {
	case "read_file", "read", "ls", "open_url":
		return schema.ToolTypeRead
	case "write_file", "write", "edit", "create_file":
		return schema.ToolTypeWrite
	case "bash", "shell", "powershell":
		return schema.ToolTypeShell
	case "grep", "glob", "find", "search", "web_search":
		return schema.ToolTypeSearch
	case "todo", "todo_write", "todo_read", "tasklist", "task_manager":
		return schema.ToolTypeTask
	default:
		return schema.ToolTypeUnknown
	}
}

// deriveSlug returns a filename-safe slug from the first user message text.
func deriveSlug(data *schema.SessionData) string {
	for _, ex := range data.Exchanges {
		for _, msg := range ex.Messages {
			if msg.Role != schema.RoleUser {
				continue
			}
			for _, part := range msg.Content {
				if t := strings.TrimSpace(part.Text); t != "" {
					return spi.GenerateFilenameFromUserMessage(t)
				}
			}
		}
	}
	return ""
}

// scanVibeSession reads a session directory's metadata for listing/reindex:
// identity, first user message text, originating cwd, and title. Returns
// (nil, nil) for a session with no user message.
func scanVibeSession(dir string) (*vibeSessionScan, error) {
	meta, err := readSessionMeta(dir)
	if err != nil {
		return nil, err
	}
	if meta.SessionID == "" {
		return nil, nil
	}
	scan := &vibeSessionScan{
		sessionID: meta.SessionID,
		timestamp: meta.StartTime,
		cwd:       metaCwd(meta),
		title:     meta.Title,
	}
	// Replay the full session state (checkpoint chunks + journal) and find the
	// first user message text.
	snapshot, err := readJournal(dir, meta)
	if err != nil {
		return nil, err
	}
	for _, e := range snapshot.orderedEntries() {
		if e.Type != entryMessage || e.Role != roleUser {
			continue
		}
		for _, part := range e.Content {
			if t := strings.TrimSpace(part.Text); t != "" {
				scan.firstUserMessage = t
				scan.foundUser = true
				break
			}
		}
		if scan.foundUser {
			break
		}
	}
	if !scan.foundUser {
		return nil, nil
	}
	return scan, nil
}

// vibeSessionScan holds the metadata fields read from a session directory for
// listing/reindex.
type vibeSessionScan struct {
	sessionID        string
	timestamp        string
	firstUserMessage string
	title            string
	cwd              string
	foundUser        bool
}

// scanName returns the display name for a scanned session: the session title
// when Vibe recorded one, otherwise a readable name derived from the first
// user message.
func scanName(scan *vibeSessionScan) string {
	if scan.title != "" {
		return scan.title
	}
	return spi.GenerateReadableName(scan.firstUserMessage)
}

// scanToGlobalRef builds a GlobalSessionRef from a scan.
func scanToGlobalRef(scan *vibeSessionScan, dir string) *spi.GlobalSessionRef {
	if !scan.foundUser {
		return nil
	}
	return &spi.GlobalSessionRef{
		SessionID:  scan.sessionID,
		CreatedAt:  scan.timestamp,
		Slug:       spi.GenerateFilenameFromUserMessage(scan.firstUserMessage),
		Name:       scanName(scan),
		NativePath: dir,
		OriginCwd:  scan.cwd,
	}
}
