package mistralvibe

import (
	"fmt"
	"log/slog"
	"maps"
	"os"
	"strings"
	"time"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// sessionData maps the replayed journal snapshot into the unified
// schema.SessionData. Entries are grouped into exchanges by turnId (a new user
// message starts a new turn), in the order Vibe's own history holds them.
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
	usage := newUsageAssigner(snapshot)
	var exchanges []schema.Exchange
	var current *schema.Exchange
	commit := func() {
		if current != nil && len(current.Messages) > 0 {
			exchanges = append(exchanges, *current)
		}
	}
	for _, e := range snapshot.entries {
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
				current = appendAgentMessage(current, e, model, textContentParts(e.Content), usage)
			default:
				slog.Warn("vibe: skipping message with an unknown role", "role", e.Role, "entryId", e.ID)
			}
		case entryReasoning:
			if strings.TrimSpace(e.Text) != "" {
				parts := []schema.ContentPart{{Type: schema.ContentTypeThinking, Text: e.Text}}
				current = appendAgentMessage(current, e, model, parts, usage)
			}
		case entryEffect:
			current = appendEffect(current, e, model, usage)
		case entryAgentResult:
			// A subagent's final answer, as its parent received it. It is not
			// this session's model output, so it carries no model.
			parts := []schema.ContentPart{{Type: schema.ContentTypeText, Text: agentResultText(e)}}
			current = appendAgentMessage(current, e, "", parts, usage)
		case entryCheckpoint, entryNotice, entryCallback:
			// Status lines (compaction, rewind, hooks, approvals), not
			// conversation. A question's answer is on its tool call.
		default:
			slog.Warn("vibe: skipping unknown history entry type", "type", e.Type, "entryId", e.ID)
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

// appendAgentMessage appends a text or thinking message to the current exchange.
func appendAgentMessage(current *schema.Exchange, e *projectionEntry, model string, parts []schema.ContentPart, usage *usageAssigner) *schema.Exchange {
	if len(parts) == 0 {
		return current
	}
	current = ensureExchange(current, e)
	current.Messages = append(current.Messages, schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleAgent,
		Model:     model,
		Content:   parts,
		Usage:     usage.take(e),
	})
	current.EndTime = isoFromMillis(e.UpdatedAt)
	return current
}

// agentResultText renders how a subagent's turn ended.
func agentResultText(e *projectionEntry) string {
	outcome, _ := e.Outcome.(string)
	text := fmt.Sprintf("Subagent `%s` %s", e.AgentPath, outcome)
	for _, detail := range []string{e.Message, e.Output} {
		if strings.TrimSpace(detail) != "" {
			text += "\n\n" + detail
		}
	}
	return text
}

// appendEffect appends a tool-call (effect) entry to the current exchange as an
// agent message carrying a ToolInfo.
func appendEffect(current *schema.Exchange, e *projectionEntry, model string, usage *usageAssigner) *schema.Exchange {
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
		// Vibe names a new subagent beside the call, not in its result.
		if e.Detail.AgentName != "" {
			tool.Output[agentNameKey] = e.Detail.AgentName
		}
	}
	if e.ToolCallID == "" {
		tool.UseID = e.ID
	}
	current.Messages = append(current.Messages, schema.Message{
		ID:        e.ID,
		Timestamp: isoFromMillis(e.CreatedAt),
		Role:      schema.RoleAgent,
		Model:     model,
		Tool:      tool,
		Usage:     usage.take(e),
	})
	current.EndTime = isoFromMillis(e.UpdatedAt)
	return current
}

// usageAssigner hands out each action's token usage once. One LLM call can
// produce reasoning, text, and several tool calls, and statistics sum usage
// across messages, so repeating it would count the same call several times.
type usageAssigner struct {
	snapshot *sessionSnapshot
	assigned map[string]bool
}

func newUsageAssigner(snapshot *sessionSnapshot) *usageAssigner {
	return &usageAssigner{snapshot: snapshot, assigned: make(map[string]bool)}
}

// take returns the usage of the action behind this entry the first time that
// action is seen, and nil afterwards. It is also nil when Vibe has deleted the
// journal record: checkpoints do not keep per-call usage, and the session total
// in meta.json cannot be attributed to individual messages.
func (a *usageAssigner) take(e *projectionEntry) *schema.Usage {
	actionID := extractActionID(e.ID)
	if actionID == "" {
		actionID = a.snapshot.callAction[e.ToolCallID]
	}
	if actionID == "" || a.assigned[actionID] {
		return nil
	}
	a.assigned[actionID] = true
	return mapUsage(a.snapshot.usage[actionID])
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

// textContentParts converts entry content blocks to schema ContentParts. The
// schema holds text only, so an attachment leaves a marker: dropping it could
// drop a whole user turn. The attachment itself stays in RawData.
func textContentParts(blocks []contentPart) []schema.ContentPart {
	var parts []schema.ContentPart
	for _, b := range blocks {
		text := b.Text
		if b.Type != "text" && text == "" {
			text = "[" + b.Type + " attachment]"
		}
		if text != "" {
			parts = append(parts, schema.ContentPart{Type: schema.ContentTypeText, Text: text})
		}
	}
	return parts
}

// buildToolOutput constructs the ToolInfo.Output map from an effect entry's
// final state. A call without a finished result keeps its status, so it cannot
// be mistaken for a success.
func buildToolOutput(state *effectState) map[string]any {
	fields, isObject := state.Output.(map[string]any)
	out := make(map[string]any, len(fields)+2)
	if !isObject && state.Output != nil {
		out["structured_content"] = map[string]any{"result": state.Output}
	}
	for k, v := range fields {
		// _meta is Vibe's approval bookkeeping plus, on edits, a full copy of
		// the file before the change. RawData keeps it.
		if k != "_meta" {
			out[k] = v
		}
	}
	// Tool discovery records its result without the envelope every other tool uses.
	if state.Status == "completed" && len(fields) > 0 && fields["type"] == nil &&
		fields["content"] == nil && fields["structured_content"] == nil {
		out = map[string]any{"structured_content": maps.Clone(out)}
	}
	if state.OutputText != "" {
		out["content"] = state.OutputText
	}
	outputType, _ := out["type"].(string)
	failed := state.Status == "failed" || outputType == "failure"
	if failed || outputType != "" {
		out["is_error"] = failed
	}
	if state.Error != nil && out["error"] == nil {
		out["error"] = map[string]any{"message": state.Error.Message}
	}
	if state.Status != "" && state.Status != "completed" {
		out["status"] = state.Status
	}
	if state.Reason != "" {
		out["reason"] = state.Reason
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
	switch name {
	case toolReadFile, toolWriteFile, toolEdit:
		// Reads and writes record `path`, edits record `file_path`.
		if path := spi.StringValue(input, "path", "file_path"); path != "" {
			return []string{spi.NormalizePath(path, workspaceRoot)}
		}
	case toolBash:
		if command, ok := input["command"].(string); ok {
			return spi.ExtractShellPathHints(command, workspaceRoot, workspaceRoot)
		}
	}
	return nil
}

// Tools with their own rendering, spelled as sessions record them.
const (
	toolReadFile  = "file_system.read_file"
	toolWriteFile = "file_system.write_file"
	toolEdit      = "file_system.edit"
	toolBash      = "file_system.bash"
	toolTodo      = "vibe.todo"
	toolWebSearch = "vibe.web_search"
	toolAskUser   = "ui.ask_user_question"
	toolDiscovery = "search_tool_functions" // the runtime's own; the one name without a group
)

// agentNameKey is where a tool's normalized output carries the subagent it started.
const agentNameKey = "agent_name"

// classifyToolType maps Vibe tool names to the schema tool-type taxonomy. The
// names are the inventory in testdata/tools.txt. Matching the full recorded
// name matters: MCP tools use the same "group.tool" form, so `notion.search`
// must not be taken for one of Vibe's own tools.
func classifyToolType(name string) string {
	switch name {
	case toolReadFile, "vibe.web_fetch", "connector_web_search.open_url":
		return schema.ToolTypeRead
	case toolWriteFile, toolEdit:
		return schema.ToolTypeWrite
	case toolBash, "process.start":
		return schema.ToolTypeShell
	case toolWebSearch, "connector_web_search.web_search", "connector_web_search.news_search",
		"connector_web_search.finance_search", "connector_web_search.weather_search":
		return schema.ToolTypeSearch
	case toolTodo:
		return schema.ToolTypeTask
	case toolAskUser, toolDiscovery, "skill.read", "self.wait", "self.sleep",
		"process.output", "process.write", "process.list", "process.stop",
		"agents.list_configs", "agents.list", "agents.spawn", "agents.send_message", "agents.interrupt",
		"vibe.cron", "vibe.unified_harness_scratchpad", "vibe.compact_context", "vibe.enter_worktree",
		"vibe.start_session", "vibe.list_sessions", "vibe.read_session", "vibe.rename_session",
		"vibe.send_to_session", "vibe.request_answer", "vibe.archive_sessions", "vibe.restore_sessions",
		"vibe.mark_sessions_seen", "vibe.pin_sessions", "vibe.list_projects", "vibe.move_to_project",
		"vibe.get_goal", "vibe.create_goal", "vibe.update_goal",
		"vibe.attach_pull_request", "vibe.detach_pull_request",
		"vibe.set_pr_auto_fix", "vibe.set_pr_archive_on_merge", "vibe.set_pr_auto_merge":
		return schema.ToolTypeGeneric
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
	for _, e := range snapshot.entries {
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
