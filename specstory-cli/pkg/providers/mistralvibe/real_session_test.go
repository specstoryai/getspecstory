package mistralvibe

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// Both fixtures are cut down from sessions recorded by vibe 3.2.8: keys and
// record structure are native, message and file contents are replaced, and
// harness prompts are scrubbed (so the hash chain no longer verifies).
const (
	checkpointedID = "a5e7fe54-2773-18c7-3f98-c9c76d8952d0" // tools, failures, compaction; empty journal tail
	liveID         = "44d78d4f-9c96-8826-d976-08784ba800f0" // one turn, before any checkpoint
)

// copyRealSession copies a fixture into a temp dir so a test may alter it.
func copyRealSession(t *testing.T, group, id string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id)
	if err := copyDir(filepath.Join("testdata", group, id), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustParse(t *testing.T, dir string) *spi.AgentChatSession {
	t.Helper()
	chat, err := parseToAgentSession(dir, "/home/user/project", false)
	if err != nil {
		t.Fatal(err)
	}
	if chat == nil {
		t.Fatal("no session returned")
	}
	return chat
}

func allMessages(chat *spi.AgentChatSession) []schema.Message {
	var messages []schema.Message
	for _, exchange := range chat.SessionData.Exchanges {
		messages = append(messages, exchange.Messages...)
	}
	return messages
}

func appendJournal(t *testing.T, dir string, records ...string) {
	t.Helper()
	files, err := journalFiles(dir)
	if err != nil || len(files) == 0 {
		t.Fatalf("journal files: %v, %v", files, err)
	}
	f, err := os.OpenFile(files[len(files)-1], os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for _, record := range records {
		if _, err := f.WriteString(record + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

// A finished session has an empty journal; its raw data comes from the checkpoint.
func TestCheckpointedSessionKeepsRawData(t *testing.T) {
	chat := mustParse(t, copyRealSession(t, "checkpointed-3.2.8", checkpointedID))
	if got := len(allMessages(chat)); got != 14 {
		t.Errorf("got %d messages, want 14", got)
	}
	lines := strings.Split(strings.TrimSpace(chat.RawData), "\n")
	var records int
	decoder := json.NewDecoder(strings.NewReader(chat.RawData))
	for decoder.More() {
		var record map[string]any
		if err := decoder.Decode(&record); err != nil {
			t.Fatal(err)
		}
		records++
	}
	if records != 15 {
		t.Errorf("RawData holds %d records over %d lines, want all 15 entries", records, len(lines))
	}
	// Fields the parser does not model must survive.
	for _, want := range []string{"approvalSource", "PREVIOUS FILE CONTENT", "Context compacted"} {
		if !strings.Contains(chat.RawData, want) {
			t.Errorf("RawData lost %q", want)
		}
	}
	if strings.Contains(chat.RawData, `"username"`) {
		t.Error("RawData must not carry meta.json, which names the local user")
	}
}

func TestCheckpointedSessionRendering(t *testing.T) {
	chat := mustParse(t, copyRealSession(t, "checkpointed-3.2.8", checkpointedID))
	var rendered []string
	for _, message := range allMessages(chat) {
		if message.Tool == nil || message.Tool.FormattedMarkdown == nil {
			continue
		}
		md := *message.Tool.FormattedMarkdown
		rendered = append(rendered, md)
		if strings.Contains(md, "approvalSource") || strings.Contains(md, "PREVIOUS FILE CONTENT") {
			t.Errorf("%s renders Vibe's internal metadata:\n%s", message.Tool.Name, md)
		}
	}
	all := strings.Join(rendered, "\n")
	for name, want := range map[string]string{
		"exit code with output":    "FAIL: TestLogin\n```\n\n**Exit code:** 1",
		"exit code without output": "grep -n TODO auth.go\n```\n\n**Timeout (seconds):**\n```text\n120\n```\n\n**Exit code:** 1",
		"todo checklist":           "- [x] Run the tests\n- [⚡] Fix login\n- [ ] Update notes",
		"question":                 "**Question:** Which hash should I use?\n\n- argon2: Modern default",
		"answer":                   "**Answer:** argon2",
		"search answer":            "Use argon2id.",
		"search source":            `- [Password \[storage\]](<https://example.com/a>)`,
		"error text":               "**Error:**\n```text\noffset 45 is past the end of the listing\n```",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("%s: missing %q in:\n%s", name, want, all)
		}
	}
	if strings.Contains(all, "untrusted_web_content") {
		t.Error("search results are rendered twice")
	}
	if got := strings.Count(all, "**Error:**"); got != 2 {
		t.Errorf("%d calls rendered as failed, want 2", got)
	}
}

func TestUsageCountedOncePerAction(t *testing.T) {
	total := func(chat *spi.AgentChatSession) (input int) {
		for _, message := range allMessages(chat) {
			if message.Usage != nil {
				input += message.Usage.InputTokens
			}
		}
		return input
	}
	dir := copyRealSession(t, "live-3.2.8", liveID)
	if got := total(mustParse(t, dir)); got != 8702 {
		t.Errorf("input tokens = %d, want the call's 8702", got)
	}

	// A call that produces only tool calls carries its usage on the first one.
	appendJournal(t, dir,
		`{"type":"action_result","sequence":9,"payload":{"action_id":"act","result":{"result":{"parts":[{"type":"tool_call","id":"c1"},{"type":"tool_call","id":"c2"}],"usage":{"input_tokens":100}}}}}`,
		`{"type":"projection_delta","sequence":10,"payload":{"delta":[`+
			`{"op":"append_entry","entry":{"id":"e1","type":"effect","toolCallId":"c1","detail":{"toolName":"self.wait"}}},`+
			`{"op":"append_entry","entry":{"id":"e2","type":"effect","toolCallId":"c2","detail":{"toolName":"self.wait"}}}]}}`)
	if got := total(mustParse(t, dir)); got != 8802 {
		t.Errorf("input tokens = %d, want 8802", got)
	}
}

func TestHistoryOperations(t *testing.T) {
	const assistantID = "assistant-88eda2b9-80d6-51eb-b554-d4e4224de411"
	message := func(id, text string) string {
		return `{"id":"` + id + `","type":"message","role":"user","content":[{"type":"text","text":"` + text + `"}]}`
	}
	tests := []struct {
		name, record string
		want, absent string
	}{
		{"remove_entry", `{"type":"projection_delta","sequence":9,"payload":{"delta":[{"op":"remove_entry","id":"` + assistantID + `"}]}}`,
			"Reply with exactly OK", assistantID},
		{"set_history_entries", `{"type":"projection_delta","sequence":9,"payload":{"delta":[{"op":"set_history_entries","entries":[` + message("new", "replacement") + `]}]}}`,
			"replacement", "Reply with exactly OK"},
		{"session_relocated", `{"type":"session_relocated","sequence":9,"payload":{"delta":[{"op":"append_entry","entry":` + message("moved", "after the move") + `}]}}`,
			"after the move", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := copyRealSession(t, "live-3.2.8", liveID)
			appendJournal(t, dir, tt.record)
			data, err := json.Marshal(mustParse(t, dir).SessionData)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), tt.want) {
				t.Errorf("missing %q", tt.want)
			}
			if tt.absent != "" && strings.Contains(string(data), tt.absent) {
				t.Errorf("%q should be gone", tt.absent)
			}
		})
	}
}

// A shortened conversation would overwrite good markdown, so damage is an error.
func TestIncompleteCheckpointIsAnError(t *testing.T) {
	remove := func(pattern string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			matches, err := filepath.Glob(filepath.Join(dir, pattern))
			if err != nil || len(matches) == 0 {
				t.Fatalf("no %s: %v", pattern, err)
			}
			if err := os.Remove(matches[0]); err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := map[string]func(*testing.T, string){
		"missing chunk":    remove("chunks/*.json"),
		"missing manifest": remove("generations/*/manifest.json"),
		"unsupported layout": func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "CURRENT"), []byte(`{"layout":"log","store_format_minor":12}`), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, damage := range tests {
		t.Run(name, func(t *testing.T) {
			dir := copyRealSession(t, "checkpointed-3.2.8", checkpointedID)
			damage(t, dir)
			if chat, err := parseToAgentSession(dir, "", false); err == nil {
				t.Errorf("got a session (%v) and no error", chat != nil)
			}
		})
	}
}

// The files named by these values exist outside their usual folder, so only the name
// check can reject them.
func TestCheckpointNamesCannotLeaveTheirFolder(t *testing.T) {
	// moveUp moves the first match of pattern into the session root and points the
	// reference to it, in the file matching refPattern, one level up.
	moveUp := func(pattern, refPattern string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			targets, _ := filepath.Glob(filepath.Join(dir, pattern))
			refs, _ := filepath.Glob(filepath.Join(dir, refPattern))
			if len(targets) == 0 || len(refs) == 0 {
				t.Fatalf("no %s or %s", pattern, refPattern)
			}
			base := filepath.Base(targets[0])
			name := strings.TrimSuffix(base, ".json")
			data, err := os.ReadFile(refs[0])
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(data), `"`+name+`"`, `"../`+name+`"`, 1)
			if changed == string(data) {
				t.Fatalf("%s does not name %s", refs[0], name)
			}
			if err := os.WriteFile(refs[0], []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(targets[0], filepath.Join(dir, base)); err != nil {
				t.Fatal(err)
			}
		}
	}
	tests := []struct {
		name   string
		damage func(*testing.T, string)
		want   string
	}{
		{"chunk", moveUp("chunks/*.json", "generations/*/manifest.json"), "invalid chunk name"},
		{"generation", moveUp("generations/*", "CURRENT"), "invalid generation name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := copyRealSession(t, "checkpointed-3.2.8", checkpointedID)
			tt.damage(t, dir)
			_, err := parseToAgentSession(dir, "", false)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestBuildToolOutput(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  string // in the rendered markdown
	}{
		{"cancelled", `{"status":"cancelled","reason":"user interrupt"}`, "**Status:** cancelled (user interrupt)"},
		{"still running", `{"status":"running"}`, "**Status:** running"},
		{"output that is not an object", `{"status":"completed","output":"plain result"}`, "plain result"},
		{"failed without output", `{"status":"failed","error":{"message":"boom"}}`, "**Error:**\n```text\nboom\n```"},
		{"timed out", `{"status":"completed","output":{"type":"success","structured_content":{"stdout":"","returncode":-1,"timed_out":true}}}`, "**Exit code:** -1\n\n**Timed out**"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var state effectState
			if err := json.Unmarshal([]byte(tt.state), &state); err != nil {
				t.Fatal(err)
			}
			_, md := formatToolMarkdown(&schema.ToolInfo{Name: toolBash, Output: buildToolOutput(&state)})
			if !strings.Contains(md, tt.want) {
				t.Errorf("missing %q in:\n%s", tt.want, md)
			}
		})
	}
}

// Every tool in the inventory has a deliberate type.
func TestToolInventorySweep(t *testing.T) {
	special := map[string]string{
		"connector_web_search.open_url": schema.ToolTypeRead, "file_system.read_file": schema.ToolTypeRead, "vibe.web_fetch": schema.ToolTypeRead,
		"file_system.edit": schema.ToolTypeWrite, "file_system.write_file": schema.ToolTypeWrite,
		"file_system.bash": schema.ToolTypeShell, "process.start": schema.ToolTypeShell,
		"connector_web_search.web_search": schema.ToolTypeSearch, "vibe.web_search": schema.ToolTypeSearch,
		"connector_web_search.news_search": schema.ToolTypeSearch, "connector_web_search.finance_search": schema.ToolTypeSearch,
		"connector_web_search.weather_search": schema.ToolTypeSearch,
		"vibe.todo":                           schema.ToolTypeTask,
	}
	file, err := os.Open(filepath.Join("testdata", "tools.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	seen := 0
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		name := strings.TrimSpace(scanner.Text())
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		seen++
		want := special[name]
		if want == "" {
			want = schema.ToolTypeGeneric
		}
		if got := classifyToolType(name); got != want {
			t.Errorf("classifyToolType(%q) = %q, want %q", name, got, want)
		}
	}
	if seen != 51 {
		t.Errorf("inventory lists %d tools, want 51", seen)
	}
	// MCP tools share the group.tool form and must not be taken for Vibe's own.
	for _, name := range []string{"notion.search", "github.edit", "bash", ""} {
		if got := classifyToolType(name); got != schema.ToolTypeUnknown {
			t.Errorf("classifyToolType(%q) = %q, want unknown", name, got)
		}
	}
}

// effects-3.2.10.jsonl holds native tool-call entries from live 3.2.10 sessions, one per
// tool and action. Each must read as fields, with no raw JSON left over.
func TestObservedToolsRenderAsFields(t *testing.T) {
	want := map[string][]string{
		"search_tool_functions":                 {"**Mode:** best_match", "**Tools found:** 6"},
		"process.start":                         {"**Command:**\n```bash\nsh -c 'echo ready;", "**Process:** process-", "**Process status:** running"},
		"process.output start":                  {"**From:** start", "**Output:**\n```text\nready\n```"},
		"process.output":                        {"**From byte:** 7", "hello\ngot hello"},
		"process.write":                         {"**Text:**\n```text\nhello\n"},
		"process.list":                          {"(running): `sh -c 'echo ready;"},
		"process.stop":                          {"**Process status:** stopped"},
		"agents.list_configs":                   {"- explore: Read-only subagent"},
		"agents.spawn":                          {"**Type:** generic", "Reply with exactly PONG", "**Started:** pong-test"},
		"agents.list":                           {"- pong-test: idle"},
		"agents.send_message":                   {"**Agent:** /root/pong-test", "Count slowly"},
		"agents.interrupt":                      {"**Reason:** Tool test requested"},
		"self.sleep":                            {"**Seconds:** 2"},
		"connector_web_search.open_url":         {"**URL:** https://example.com", "**Title:** Example Domain", "documentation examples"},
		"vibe.unified_harness_scratchpad write": {"**Path:** tool-test-note.txt", "**Result:** Wrote"},
		"vibe.unified_harness_scratchpad read":  {"**Action:** read", "scratchpad write and read"},
		"vibe.create_goal":                      {"**Objective:** finish the tool test", "**Goal status:** active"},
		"vibe.get_goal":                         {"**Objective:** finish the tool test", "**Tokens used:** 34989"},
		"vibe.update_goal":                      {"**New status:** complete", "**Goal status:** complete"},
		"vibe.cron schedule":                    {"**Every (seconds):** 3600", "**Result:** Scheduled loop", "(every 3600 seconds): Tool test reminder"},
		"vibe.cron list":                        {"**Result:** Listed 1"},
		"vibe.cron cancel":                      {"**Schedule:** 73b40b04", "**Result:** Cancelled"},
		"vibe.compact_context":                  {"Preserve the remembered word", "**Result:** The context will be compacted"},
		"file_system.bash":                      {"**Description:**\n```text\nRun requested echo", "before-compaction"},
	}
	file, err := os.Open(filepath.Join("testdata", "effects-3.2.10.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var entry projectionEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatal(err)
		}
		key := entry.Detail.ToolName
		for _, field := range []string{"action", "from"} {
			if value := spi.StringValue(entry.Detail.Input, field); value != "" {
				key += " " + value
			}
		}
		exchange := appendEffect(nil, &entry, "", &usageAssigner{snapshot: &sessionSnapshot{}, assigned: map[string]bool{}})
		_, md := formatToolMarkdown(exchange.Messages[0].Tool)
		if strings.Contains(md, "```json") {
			t.Errorf("%s: raw JSON left in:\n%s", key, md)
		}
		for _, text := range want[key] {
			if !strings.Contains(md, text) {
				t.Errorf("%s: missing %q in:\n%s", key, text, md)
			}
		}
		if want[key] == nil {
			t.Errorf("no expectation for %s", key)
		}
		delete(want, key)
	}
	for key := range want {
		t.Errorf("no recorded call for %s", key)
	}
}

// A layout must not swallow what it does not know, a failure, or an interrupted call.
func TestLayoutKeepsTheUnexpected(t *testing.T) {
	tests := []struct {
		name string
		tool schema.ToolInfo
		want []string
	}{
		{"new fields", schema.ToolInfo{Name: "process.stop", Input: map[string]any{"force": true},
			Output: map[string]any{"structured_content": map[string]any{"signal": "SIGKILL"}}}, []string{`"force": true`, `"signal": "SIGKILL"`}},
		{"nested value in a plain field", schema.ToolInfo{Name: "self.sleep", Input: map[string]any{"seconds": map[string]any{"min": 1}}}, []string{`"min": 1`}},
		{"cancelled", schema.ToolInfo{Name: "self.sleep", Output: map[string]any{"status": "cancelled", "reason": "user"}}, []string{"**Status:** cancelled (user)"}},
		{"failed", schema.ToolInfo{Name: "process.stop", Output: map[string]any{"is_error": true, "content": "no such process"}}, []string{"**Error:**", "no such process"}},
		{"text only", schema.ToolInfo{Name: "process.stop", Output: map[string]any{"content": "plain text"}}, []string{"plain text"}},
		{"empty list", schema.ToolInfo{Name: "process.list", Output: map[string]any{"structured_content": map[string]any{"processes": []any{}}}}, []string{"None"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, md := formatToolMarkdown(&tt.tool)
			for _, text := range tt.want {
				if !strings.Contains(md, text) {
					t.Errorf("missing %q in:\n%s", text, md)
				}
			}
		})
	}
}
