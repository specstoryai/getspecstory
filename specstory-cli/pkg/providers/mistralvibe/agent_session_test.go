package mistralvibe

import (
	"strings"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// TestParseFixtureSession asserts the journal parser maps the checked-in
// sample Vibe session into the unified schema.SessionData correctly.
func TestParseFixtureSession(t *testing.T) {
	dir := fixtureSessionDir(t)
	meta, err := readSessionMeta(dir)
	if err != nil {
		t.Fatalf("readSessionMeta: %v", err)
	}
	snapshot, err := readJournal(dir, meta)
	if err != nil {
		t.Fatalf("readJournal: %v", err)
	}
	data, err := snapshot.sessionData(dir, "/home/user/project")
	if err != nil {
		t.Fatalf("sessionData: %v", err)
	}
	if data == nil {
		t.Fatal("sessionData returned nil")
	}

	t.Run("header fields", func(t *testing.T) {
		if data.SchemaVersion != schema.CurrentSchemaVersion {
			t.Errorf("SchemaVersion = %q, want %q", data.SchemaVersion, schema.CurrentSchemaVersion)
		}
		if data.Provider.ID != "vibe" {
			t.Errorf("Provider.ID = %q, want %q", data.Provider.ID, "vibe")
		}
		if data.Provider.Name != "Mistral Vibe" {
			t.Errorf("Provider.Name = %q, want %q", data.Provider.Name, "Mistral Vibe")
		}
		if data.SessionID != "11111111-2222-3333-4444-555555555555" {
			t.Errorf("SessionID = %q, want the meta.json session_id", data.SessionID)
		}
		if data.CreatedAt == "" {
			t.Error("CreatedAt is empty")
		}
		if data.WorkspaceRoot != "/home/user/project" {
			t.Errorf("WorkspaceRoot = %q, want %q", data.WorkspaceRoot, "/home/user/project")
		}
	})

	t.Run("two exchanges from two user turns", func(t *testing.T) {
		if len(data.Exchanges) != 2 {
			t.Fatalf("expected 2 exchanges, got %d", len(data.Exchanges))
		}
	})

	t.Run("first exchange has user message", func(t *testing.T) {
		ex := data.Exchanges[0]
		if len(ex.Messages) == 0 {
			t.Fatal("first exchange has no messages")
		}
		first := ex.Messages[0]
		if first.Role != schema.RoleUser {
			t.Errorf("first message role = %q, want user", first.Role)
		}
		if len(first.Content) == 0 || first.Content[0].Text != "Fix the login bug in auth.go" {
			t.Errorf("first user message content = %+v, want %q", first.Content, "Fix the login bug in auth.go")
		}
	})

	t.Run("first exchange has reasoning as thinking", func(t *testing.T) {
		var foundThinking bool
		for _, msg := range data.Exchanges[0].Messages {
			for _, part := range msg.Content {
				if part.Type == schema.ContentTypeThinking && part.Text == "Let me look at the auth code first." {
					foundThinking = true
				}
			}
		}
		if !foundThinking {
			t.Error("no thinking content part with the reasoning text found")
		}
	})

	t.Run("first exchange has assistant text messages", func(t *testing.T) {
		var texts []string
		for _, msg := range data.Exchanges[0].Messages {
			if msg.Role != schema.RoleAgent {
				continue
			}
			for _, part := range msg.Content {
				if part.Type == schema.ContentTypeText {
					texts = append(texts, part.Text)
				}
			}
		}
		joined := ""
		for _, txt := range texts {
			joined += txt + "\n"
		}
		for _, want := range []string{
			"I'll start by reading the auth file.",
			"Found the bug - Login always returns false. Let me fix it.",
			"Fixed! The Login function now calls validate() instead of always returning false.",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("assistant texts missing %q\ngot:\n%s", want, joined)
			}
		}
	})

	t.Run("tool calls with inputs and outputs", func(t *testing.T) {
		var readTool, editTool *schema.ToolInfo
		for _, msg := range data.Exchanges[0].Messages {
			if msg.Tool == nil {
				continue
			}
			switch toolBaseName(msg.Tool.Name) {
			case "read_file":
				readTool = msg.Tool
			case "edit":
				editTool = msg.Tool
			}
		}
		if readTool == nil {
			t.Fatal("no read_file tool call found")
		}
		if readTool.Type != schema.ToolTypeRead {
			t.Errorf("read_file type = %q, want %q", readTool.Type, schema.ToolTypeRead)
		}
		if readTool.Input["path"] != "/home/user/project/auth.go" {
			t.Errorf("read_file input path = %v, want /home/user/project/auth.go", readTool.Input["path"])
		}
		// The replace_entry op must have merged the completed output.
		if readTool.Output == nil {
			t.Fatal("read_file tool has no output (replace_entry not applied?)")
		}
		if sc, ok := readTool.Output["structured_content"].(map[string]any); ok {
			if content, ok := sc["content"].(string); !ok || !strings.Contains(content, "func Login") {
				t.Errorf("read_file output content missing file body: %v", sc["content"])
			}
		} else {
			t.Errorf("read_file output missing structured_content: %v", readTool.Output)
		}

		if editTool == nil {
			t.Fatal("no edit tool call found")
		}
		if editTool.Type != schema.ToolTypeWrite {
			t.Errorf("edit type = %q, want %q", editTool.Type, schema.ToolTypeWrite)
		}
		if editTool.Input["old_string"] != "return false" {
			t.Errorf("edit input old_string = %v", editTool.Input["old_string"])
		}
		if editTool.Input["new_string"] != "return validate(user, pass)" {
			t.Errorf("edit input new_string = %v", editTool.Input["new_string"])
		}
	})

	t.Run("tool call ids correlate", func(t *testing.T) {
		var useIDs []string
		for _, msg := range data.Exchanges[0].Messages {
			if msg.Tool != nil {
				useIDs = append(useIDs, msg.Tool.UseID)
			}
		}
		if len(useIDs) != 2 {
			t.Fatalf("expected 2 tool calls, got %d: %v", len(useIDs), useIDs)
		}
		if useIDs[0] != "call-1" || useIDs[1] != "call-2" {
			t.Errorf("tool use IDs = %v, want [call-1 call-2]", useIDs)
		}
	})

	t.Run("second exchange from second user turn", func(t *testing.T) {
		ex := data.Exchanges[1]
		if len(ex.Messages) == 0 {
			t.Fatal("second exchange has no messages")
		}
		first := ex.Messages[0]
		if first.Role != schema.RoleUser {
			t.Errorf("second exchange first message role = %q, want user", first.Role)
		}
		if len(first.Content) == 0 || first.Content[0].Text != "Now add a test for it" {
			t.Errorf("second user message = %+v", first.Content)
		}
	})

	t.Run("token usage attached to assistant messages", func(t *testing.T) {
		var foundUsage bool
		for _, ex := range data.Exchanges {
			for _, msg := range ex.Messages {
				if msg.Usage != nil && msg.Usage.InputTokens > 0 {
					foundUsage = true
				}
			}
		}
		if !foundUsage {
			t.Error("no agent message carries token usage")
		}
	})

	t.Run("agent messages carry model", func(t *testing.T) {
		for _, ex := range data.Exchanges {
			for _, msg := range ex.Messages {
				if msg.Role == schema.RoleAgent && msg.Model != "" {
					if msg.Model != "mistral-large-latest" {
						t.Errorf("agent model = %q, want mistral-large-latest", msg.Model)
					}
					return
				}
			}
		}
		t.Error("no agent message carries a model")
	})
}

// TestParseToAgentSession tests the full parse path including slug derivation.
func TestParseToAgentSession(t *testing.T) {
	dir := fixtureSessionDir(t)
	chat, err := parseToAgentSession(dir, "/home/user/project", false)
	if err != nil {
		t.Fatalf("parseToAgentSession: %v", err)
	}
	if chat == nil {
		t.Fatal("parseToAgentSession returned nil")
	}
	if chat.SessionID != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("SessionID = %q", chat.SessionID)
	}
	if chat.Slug == "" {
		t.Error("Slug is empty")
	}
	if chat.RawData == "" {
		t.Error("RawData is empty")
	}
	if chat.SessionData == nil {
		t.Fatal("SessionData is nil")
	}
	if !chat.SessionData.Validate() {
		t.Error("SessionData failed schema validation")
	}
}

// TestScanVibeSession tests the metadata-only scan path used by list/reindex.
func TestScanVibeSession(t *testing.T) {
	dir := fixtureSessionDir(t)
	scan, err := scanVibeSession(dir)
	if err != nil {
		t.Fatalf("scanVibeSession: %v", err)
	}
	if scan == nil {
		t.Fatal("scanVibeSession returned nil")
	}
	if !scan.foundUser {
		t.Error("foundUser = false, want true")
	}
	if scan.firstUserMessage != "Fix the login bug in auth.go" {
		t.Errorf("firstUserMessage = %q", scan.firstUserMessage)
	}
	if scan.sessionID != "11111111-2222-3333-4444-555555555555" {
		t.Errorf("sessionID = %q", scan.sessionID)
	}
	if scan.cwd != "/home/user/project" {
		t.Errorf("cwd = %q", scan.cwd)
	}
	if scan.title != "Fix the login bug" {
		t.Errorf("title = %q", scan.title)
	}
	if got := scanName(scan); got != "Fix the login bug" {
		t.Errorf("scanName = %q, want the session title", got)
	}
}
