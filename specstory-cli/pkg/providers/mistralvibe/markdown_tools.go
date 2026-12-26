package mistralvibe

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// formatToolMarkdown renders a Vibe tool call's input and output as markdown.
// Native inputs are never truncated; only displayed results are capped,
// leaving the complete structured output and RawData available.
func formatToolMarkdown(tool *schema.ToolInfo) (string, string) {
	var blocks []string
	in := tool.Input
	name := toolBaseName(strings.ToLower(tool.Name))
	if failed, _ := tool.Output["is_error"].(bool); failed {
		blocks = append(blocks, "**Error:**", renderToolOutput(tool, false))
		if args := spi.RenderGenericJSON(in); args != "" {
			blocks = append(blocks, "**Input:**\n"+args)
		}
		return "", strings.Join(blocks, "\n\n")
	}
	var consumed []string
	field := func(key, label, lang string) {
		value, exists := in[key]
		if !exists {
			return
		}
		switch value.(type) {
		case string, float64, bool, int, json.Number:
			blocks = append(blocks, "**"+label+":**\n"+spi.CodeFence(lang, spi.StringValue(in, key)))
			consumed = append(consumed, key)
		}
	}
	var summary string
	switch name {
	case "bash", "shell", "powershell":
		field("command", "Command", name)
		field("timeout_seconds", "Timeout (seconds)", "text")
		if cmd, ok := in["command"].(string); ok && cmd != "" && !strings.ContainsAny(cmd, "\n\r`") {
			summary = fmt.Sprintf("Tool use: **%s** `%s`", tool.Name, cmd)
		}
	case "read_file", "read":
		field("path", "Path", "text")
		field("file_path", "Path", "text")
		field("offset", "Offset (line)", "text")
		field("limit", "Limit", "text")
	case "write_file", "write", "create_file":
		field("path", "Path", "text")
		field("file_path", "Path", "text")
		field("content", "Content", spi.LanguageFromPath(spi.StringValue(in, "path", "file_path")))
	case "edit":
		field("path", "Path", "text")
		field("file_path", "Path", "text")
		if old, ok := in["old_string"].(string); ok {
			if newText, ok := in["new_string"].(string); ok {
				blocks = append(blocks, "**Edit:**\n"+spi.FormatDiffBlock(old, newText))
				consumed = append(consumed, "old_string", "new_string")
			}
		}
		if old, ok := in["old_text"].(string); ok {
			if newText, ok := in["new_text"].(string); ok {
				blocks = append(blocks, "**Edit:**\n"+spi.FormatDiffBlock(old, newText))
				consumed = append(consumed, "old_text", "new_text")
			}
		}
	case "grep", "glob", "find", "search":
		field("path", "Path", "text")
		field("pattern", "Pattern", "text")
		field("query", "Query", "text")
		field("glob", "Glob", "text")
		field("limit", "Limit", "text")
	case "open_url", "web_search":
		field("url", "URL", "text")
		field("query", "Query", "text")
	}
	if extra := spi.RenderGenericJSON(in, consumed...); extra != "" {
		blocks = append(blocks, "**Input:**\n"+extra)
	}
	if output := renderToolOutput(tool, true); output != "" {
		blocks = append(blocks, output)
	}
	return summary, strings.Join(blocks, "\n\n")
}

// renderToolOutput renders the output side of a Vibe tool call. Vibe effect
// outputs carry a `structured_content` object with tool-specific fields (e.g.
// `content` for read_file, `stdout`/`stderr`/`exit_code` for bash) alongside a
// top-level `content` array and `outputText` fallback.
func renderToolOutput(tool *schema.ToolInfo, success bool) string {
	var blocks []string
	var consumed []string
	name := toolBaseName(strings.ToLower(tool.Name))
	out := tool.Output

	// Structured content holds the tool-specific result fields.
	if sc, ok := out["structured_content"].(map[string]any); ok {
		if content, ok := sc["content"].(string); ok && content != "" {
			lang := "text"
			if success && (name == "read_file" || name == "read") {
				lang = spi.LanguageFromPath(spi.StringValue(tool.Input, "path", "file_path"))
			}
			blocks = append(blocks, spi.CodeFence(lang, spi.CapRunes(content, 5000)))
			consumed = append(consumed, "structured_content")
		} else {
			// Bash-style results: stdout, stderr, exit_code.
			var rendered []string
			if stdout, ok := sc["stdout"].(string); ok && stdout != "" {
				blocks = append(blocks, "**stdout:**\n"+spi.CodeFence("text", spi.CapRunes(spi.SanitizeShellOutput(stdout), 5000)))
				rendered = append(rendered, "stdout")
			}
			if stderr, ok := sc["stderr"].(string); ok && stderr != "" {
				blocks = append(blocks, "**stderr:**\n"+spi.CodeFence("text", spi.CapRunes(spi.SanitizeShellOutput(stderr), 5000)))
				rendered = append(rendered, "stderr")
			}
			if code, ok := sc["exit_code"]; ok {
				blocks = append(blocks, fmt.Sprintf("**Exit code:** %v", code))
				rendered = append(rendered, "exit_code")
			}
			if len(rendered) > 0 {
				consumed = append(consumed, "structured_content")
			} else if extra := cappedToolJSON(sc); extra != "" {
				blocks = append(blocks, extra)
				consumed = append(consumed, "structured_content")
			}
		}
	}
	// Plain-text fallback carried on the output itself.
	if len(blocks) == 0 {
		if content, ok := out["content"].(string); ok && content != "" {
			if name == "bash" || name == "shell" || name == "powershell" {
				content = spi.SanitizeShellOutput(content)
			}
			blocks = append(blocks, spi.CodeFence("text", spi.CapRunes(content, 5000)))
			consumed = append(consumed, "content")
		}
	}
	if _, ok := out["is_error"].(bool); ok {
		consumed = append(consumed, "is_error")
	}
	if _, ok := out["type"].(string); ok {
		consumed = append(consumed, "type")
	}
	if extra := cappedToolJSON(out, consumed...); extra != "" {
		blocks = append(blocks, extra)
	}
	return strings.Join(blocks, "\n\n")
}

// cappedToolJSON renders leftover output fields as fenced JSON, capped before
// fencing so truncation cannot remove the closing fence.
func cappedToolJSON(values map[string]any, drop ...string) string {
	kept := make(map[string]any, len(values))
	for key, value := range values {
		kept[key] = value
	}
	for _, key := range drop {
		delete(kept, key)
	}
	if len(kept) == 0 {
		return ""
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return ""
	}
	return spi.CodeFence("json", spi.CapRunes(string(data), 5000))
}
