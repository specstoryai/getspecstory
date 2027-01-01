package mistralvibe

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// maxOutputRunes caps displayed results only; the structured output and
// RawData stay complete.
const maxOutputRunes = 5000

// formatToolMarkdown renders a Vibe tool call's input and output as markdown.
// It dispatches on the full recorded name, as classifyToolType does.
func formatToolMarkdown(tool *schema.ToolInfo) (string, string) {
	in := tool.Input
	if failed, _ := tool.Output["is_error"].(bool); failed {
		blocks := []string{"**Error:**\n" + spi.CodeFence("text", spi.CapRunes(errorText(tool.Output), maxOutputRunes))}
		if args := spi.RenderGenericJSON(in); args != "" {
			blocks = append(blocks, "**Input:**\n"+args)
		}
		return "", strings.Join(blocks, "\n\n")
	}

	if layout, ok := toolLayouts[tool.Name]; ok {
		return "", joinBlocks(renderLayout(tool, layout), statusLine(tool.Output))
	}

	var blocks, consumed []string
	field := func(key, label, lang string) {
		if value := spi.StringValue(in, key); value != "" {
			blocks = append(blocks, "**"+label+":**\n"+spi.CodeFence(lang, value))
			consumed = append(consumed, key)
		}
	}
	var summary string
	switch tool.Name {
	case toolBash:
		field("command", "Command", "bash")
		field("description", "Description", "text")
		field("timeout_seconds", "Timeout (seconds)", "text")
		if cmd := spi.StringValue(in, "command"); cmd != "" && !strings.ContainsAny(cmd, "\n\r`") {
			summary = fmt.Sprintf("Tool use: **%s** `%s`", tool.Name, cmd)
		}
	case toolReadFile:
		field("path", "Path", "text")
		field("offset", "Offset (line)", "text")
		field("limit", "Limit", "text")
	case toolWriteFile:
		field("path", "Path", "text")
		field("content", "Content", spi.LanguageFromPath(spi.StringValue(in, "path")))
	case toolEdit:
		field("file_path", "Path", "text")
		oldText, hasOld := in["old_string"].(string)
		newText, hasNew := in["new_string"].(string)
		if hasOld && hasNew {
			blocks = append(blocks, "**Edit:**\n"+spi.FormatDiffBlock(oldText, newText))
			consumed = append(consumed, "old_string", "new_string")
		}
	case toolTodo:
		if list := renderTodos(tool); list != "" {
			blocks = append(blocks, list)
			consumed = append(consumed, "action", "todos")
		}
	case toolWebSearch:
		field("query", "Query", "text")
	case toolAskUser:
		if questions := renderQuestions(in); questions != "" {
			blocks = append(blocks, questions)
			consumed = append(consumed, "questions")
		}
	}
	if extra := spi.RenderGenericJSON(in, consumed...); extra != "" {
		blocks = append(blocks, "**Input:**\n"+extra)
	}
	if output := renderToolOutput(tool); output != "" {
		blocks = append(blocks, output)
	}
	return summary, joinBlocks(strings.Join(blocks, "\n\n"), statusLine(tool.Output))
}

// statusLine describes a call that did not complete, such as a cancelled one.
func statusLine(out map[string]any) string {
	status := spi.StringValue(out, "status")
	if status == "" {
		return ""
	}
	if reason := spi.StringValue(out, "reason"); reason != "" {
		return "**Status:** " + status + " (" + reason + ")"
	}
	return "**Status:** " + status
}

// joinBlocks separates the non-empty blocks with a blank line.
func joinBlocks(blocks ...string) string {
	return strings.Join(slices.DeleteFunc(blocks, func(b string) bool { return b == "" }), "\n\n")
}

// errorText returns what a failed call reported, as plain text.
func errorText(out map[string]any) string {
	if failure, ok := out["error"].(map[string]any); ok {
		if message := spi.StringValue(failure, "message"); message != "" {
			return message
		}
	}
	if text := contentText(out["content"]); text != "" {
		return text
	}
	return "The tool call failed without a message."
}

// contentText joins a result's text, which Vibe records either as a string or
// as an array of content blocks. A block of another type leaves a marker.
func contentText(content any) string {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		var texts []string
		for _, item := range v {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if text := spi.StringValue(block, "text"); text != "" {
				texts = append(texts, text)
			} else if kind := spi.StringValue(block, "type"); kind != "" && kind != "text" {
				texts = append(texts, "["+kind+" content]")
			}
		}
		return strings.Join(texts, "\n\n")
	}
	return ""
}

// renderToolOutput renders the result of a call that did not fail. Vibe puts
// tool-specific fields in `structured_content` and, for some tools, repeats
// them as text in `content`; the structured form wins so nothing shows twice.
func renderToolOutput(tool *schema.ToolInfo) string {
	fields, structured := tool.Output["structured_content"].(map[string]any)
	if structured {
		switch tool.Name {
		case toolBash:
			if text := renderShellOutput(fields); text != "" {
				return text
			}
		case toolReadFile:
			if content, ok := fields["content"].(string); ok {
				if content == "" {
					return ""
				}
				return spi.CodeFence(spi.LanguageFromPath(spi.StringValue(tool.Input, "path")), spi.CapRunes(content, maxOutputRunes))
			}
		case toolWriteFile:
			return "" // only a byte count; the input already shows the content
		case toolEdit:
			if warnings, ok := fields["warnings"].([]any); ok && len(warnings) > 0 {
				return "**Warnings:**\n" + cappedJSON(warnings)
			}
			return "" // only a line count; the input already shows the change
		case toolTodo:
			if _, ok := fields["todos"].([]any); ok {
				return "" // the checklist above is this result
			}
		case toolWebSearch:
			if text := renderSearchResult(fields); text != "" {
				return text
			}
		case toolAskUser:
			if text := renderAnswers(fields); text != "" {
				return text
			}
		}
		if len(fields) > 0 {
			return "**Output:**\n" + cappedJSON(fields)
		}
	}
	if text := contentText(tool.Output["content"]); text != "" {
		return spi.CodeFence("text", spi.CapRunes(spi.SanitizeShellOutput(text), maxOutputRunes))
	}
	return ""
}

// renderShellOutput shows both streams and anything unusual about how the
// command ended.
func renderShellOutput(fields map[string]any) string {
	var blocks []string
	for _, stream := range []string{"stdout", "stderr"} {
		if text := strings.TrimRight(spi.StringValue(fields, stream), "\r\n"); text != "" {
			blocks = append(blocks, "**"+stream+":**\n"+spi.CodeFence("text", spi.CapRunes(spi.SanitizeShellOutput(text), maxOutputRunes)))
		}
	}
	// `returncode` is what 3.2.8 records; Vibe's source calls it a deprecated
	// alias of `exit_code`. Zero is worth showing only when nothing else is.
	if code := spi.StringValue(fields, "exit_code", "returncode"); code != "" && (code != "0" || len(blocks) == 0) {
		blocks = append(blocks, "**Exit code:** "+code)
	}
	if timedOut, _ := fields["timed_out"].(bool); timedOut {
		blocks = append(blocks, "**Timed out**")
	}
	if truncated, _ := fields["was_truncated"].(bool); truncated {
		blocks = append(blocks, "**Output truncated by Vibe**")
	}
	return strings.Join(blocks, "\n\n")
}

// renderTodos renders the todo list as a checklist: the stored result when
// there is one, else the list the call asked for.
func renderTodos(tool *schema.ToolInfo) string {
	fields, _ := tool.Output["structured_content"].(map[string]any)
	todos, ok := fields["todos"].([]any)
	if !ok {
		todos, _ = tool.Input["todos"].([]any)
	}
	var lines []string
	for _, item := range todos {
		todo, ok := item.(map[string]any)
		if !ok {
			continue
		}
		status := spi.StringValue(todo, "status")
		line := fmt.Sprintf("- [%s] %s", spi.TodoSymbol(status), oneLine(spi.StringValue(todo, "content")))
		if status == "cancelled" {
			line += " (cancelled)"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// renderSearchResult renders a web search's answer and its sources as links.
func renderSearchResult(fields map[string]any) string {
	var blocks []string
	if answer := spi.StringValue(fields, "answer"); answer != "" {
		blocks = append(blocks, "**Answer:**\n"+spi.CodeFence("markdown", spi.CapRunes(answer, maxOutputRunes)))
	}
	sources, _ := fields["sources"].([]any)
	var links []string
	for _, item := range sources {
		source, ok := item.(map[string]any)
		if !ok {
			continue
		}
		url, title := spi.StringValue(source, "url"), oneLine(spi.StringValue(source, "title"))
		if url == "" {
			continue
		}
		if title == "" {
			title = url
		}
		title = strings.NewReplacer("[", "\\[", "]", "\\]").Replace(title)
		links = append(links, fmt.Sprintf("- [%s](<%s>)", title, url))
	}
	if len(links) > 0 {
		blocks = append(blocks, "**Sources:**\n"+strings.Join(links, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

// renderQuestions renders the questions put to the user with their options.
func renderQuestions(in map[string]any) string {
	questions, _ := in["questions"].([]any)
	var blocks []string
	for _, item := range questions {
		question, ok := item.(map[string]any)
		if !ok {
			continue
		}
		lines := []string{"**Question:** " + oneLine(spi.StringValue(question, "question"))}
		options, _ := question["options"].([]any)
		if len(options) > 0 {
			lines = append(lines, "") // a list needs a blank line before it
		}
		for _, choice := range options {
			option, ok := choice.(map[string]any)
			if !ok {
				continue
			}
			line := "- " + oneLine(spi.StringValue(option, "label"))
			if description := oneLine(spi.StringValue(option, "description")); description != "" {
				line += ": " + description
			}
			lines = append(lines, line)
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

// renderAnswers renders what the user replied, in question order.
func renderAnswers(fields map[string]any) string {
	if cancelled, _ := fields["cancelled"].(bool); cancelled {
		return "**Answer:** cancelled by the user"
	}
	answers, _ := fields["answers"].([]any)
	var lines []string
	for _, item := range answers {
		if answer, ok := item.(map[string]any); ok {
			lines = append(lines, "**Answer:** "+oneLine(spi.StringValue(answer, "answer")))
		}
	}
	return strings.Join(lines, "\n\n")
}

// oneLine collapses whitespace so a value cannot break out of a list item.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// cappedJSON renders a value as fenced JSON, capped before fencing so
// truncation cannot remove the closing fence.
func cappedJSON(value any) string {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return ""
	}
	return spi.CodeFence("json", spi.CapRunes(string(data), maxOutputRunes))
}
