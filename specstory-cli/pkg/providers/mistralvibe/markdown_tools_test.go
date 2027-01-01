package mistralvibe

import (
	"strings"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// formatToolMarkdown is exercised through its real dispatch key — the recorded,
// dot-qualified tool name — so a renderer that no recorded name can reach is
// caught here rather than only by calling the renderer directly.
func TestFormatToolMarkdown_Dispatch(t *testing.T) {
	tests := []struct {
		name    string
		tool    *schema.ToolInfo
		wantKey string
	}{
		{
			name: "bash command renders as a labeled command fence",
			tool: &schema.ToolInfo{Name: "file_system.bash", Type: schema.ToolTypeShell,
				Input: map[string]any{"command": "go build ./..."}},
			wantKey: "Command:",
		},
		{
			name: "read_file path renders as a labeled path",
			tool: &schema.ToolInfo{Name: "file_system.read_file", Type: schema.ToolTypeRead,
				Input: map[string]any{"path": "/home/user/project/auth.go"}},
			wantKey: "Path:",
		},
		{
			name: "edit renders a diff block",
			tool: &schema.ToolInfo{Name: "file_system.edit", Type: schema.ToolTypeWrite,
				Input: map[string]any{"file_path": "auth.go", "old_string": "return false", "new_string": "return validate()"}},
			wantKey: "Edit:",
		},
		{
			name: "unrecognized tool degrades to generic JSON rather than being dropped",
			tool: &schema.ToolInfo{Name: "file_system.some_new_tool", Type: schema.ToolTypeUnknown,
				Input: map[string]any{"alpha": "beta"}},
			wantKey: "alpha",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, md := formatToolMarkdown(tt.tool)
			if md == "" {
				t.Fatal("formatToolMarkdown returned empty markdown")
			}
			if !strings.Contains(md, tt.wantKey) {
				t.Errorf("markdown missing %q\ngot:\n%s", tt.wantKey, md)
			}
		})
	}
}

// A failed call renders the agent's error text, and the error branch takes
// priority over the success formatter for every tool.
func TestFormatToolMarkdown_FailureTakesPriority(t *testing.T) {
	tool := &schema.ToolInfo{
		Name: "file_system.bash", Type: schema.ToolTypeShell,
		Input:  map[string]any{"command": "exit 1"},
		Output: map[string]any{"is_error": true, "content": "boom: command failed"},
	}
	_, md := formatToolMarkdown(tool)
	if !strings.Contains(md, "Error:") {
		t.Errorf("failed call did not render the error branch\ngot:\n%s", md)
	}
	if !strings.Contains(md, "boom") {
		t.Errorf("failed call did not render the error text\ngot:\n%s", md)
	}
}

// The bash summary carries the command for a single-line invocation.
func TestFormatToolMarkdown_BashSummary(t *testing.T) {
	tool := &schema.ToolInfo{Name: "file_system.bash", Type: schema.ToolTypeShell,
		Input: map[string]any{"command": "go test ./..."}}
	summary, _ := formatToolMarkdown(tool)
	if !strings.Contains(summary, "go test ./...") {
		t.Errorf("summary = %q, want it to contain the command", summary)
	}
}
