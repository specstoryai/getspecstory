package mistralvibe

import (
	"fmt"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// toolField is one labelled value of a tool call. With a lang the value goes in a
// fence of its own; without one it stays on the label's line.
type toolField struct{ key, label, lang string }

// toolLayout says how to show a tool whose input and result are mostly plain
// values. Anything a layout does not mention is still shown, as JSON, so a field
// added by a later Vibe version is never lost.
type toolLayout struct {
	input  []toolField
	output []toolField
	hidden []string // result fields that repeat the input or only serve paging
	// list renders a result's array of objects as bullets, keyed by its field.
	list     string
	listItem func(map[string]any) string
}

// processHidden are the byte counts and cursors every process.* result carries.
var processHidden = []string{"processId", "bytesAvailable", "bytesWritten", "nextCursor", "outputStartCursor", "outputPath"}

var (
	processStatus = []toolField{{"output", "Output", "text"}, {"status", "Process status", ""}, {"exitCode", "Exit code", ""},
		{"hasMore", "More output available", ""}, {"truncatedBefore", "Earlier output dropped", ""}}
	goalResult = []toolField{{"objective", "Objective", ""}, {"status", "Goal status", ""}, {"status_reason", "Reason", ""},
		{"token_budget", "Token budget", ""}, {"tokens_used", "Tokens used", ""}, {"time_used_seconds", "Time used (seconds)", ""}}
	goalHidden = []string{"goal_id", "created_at", "updated_at", "revision", "objective_revision", "instructions"}
)

// toolLayouts covers the tools seen in recorded sessions that need no rendering
// of their own in formatToolMarkdown.
var toolLayouts = map[string]toolLayout{
	"process.start": {
		input:  []toolField{{"command", "Command", "bash"}, {"description", "Description", ""}},
		output: append([]toolField{{"processId", "Process", ""}}, processStatus...),
		hidden: processHidden,
	},
	"process.output": {
		input:  []toolField{{"processId", "Process", ""}, {"from", "From", ""}, {"cursor", "From byte", ""}, {"waitMs", "Wait (ms)", ""}},
		output: processStatus, hidden: processHidden,
	},
	"process.write": {
		input:  []toolField{{"processId", "Process", ""}, {"text", "Text", "text"}},
		output: processStatus, hidden: processHidden,
	},
	"process.stop": {
		input:  []toolField{{"processId", "Process", ""}},
		output: processStatus, hidden: processHidden,
	},
	"process.list": {list: "processes", listItem: func(p map[string]any) string {
		item := fmt.Sprintf("%s (%s", spi.StringValue(p, "processId"), spi.StringValue(p, "status"))
		if code := spi.StringValue(p, "exitCode"); code != "" {
			item += ", exit code " + code
		}
		return item + "): " + spi.InlineCode(spi.StringValue(p, "command"))
	}},
	"agents.list_configs": {list: "configs", listItem: func(c map[string]any) string {
		return spi.StringValue(c, "name") + ": " + spi.StringValue(c, "description")
	}},
	"agents.list": {list: "agents", listItem: func(a map[string]any) string {
		item := spi.StringValue(a, "name") + ": " + spi.StringValue(a, "status")
		if config := spi.StringValue(a, "config_name"); config != "" {
			item += " (" + config + ")"
		}
		return item
	}},
	"agents.spawn": {
		input:  []toolField{{"name", "Name", ""}, {"agent", "Type", ""}, {"task", "Task", "text"}},
		output: []toolField{{agentNameKey, "Started", ""}}, hidden: []string{"type"},
	},
	"agents.send_message": {
		input:  []toolField{{"agent_path", "Agent", ""}, {"message", "Message", "text"}},
		hidden: []string{"type"},
	},
	"agents.interrupt": {
		input:  []toolField{{"agent_path", "Agent", ""}, {"reason", "Reason", ""}},
		hidden: []string{"type"},
	},
	"self.sleep": {input: []toolField{{"seconds", "Seconds", ""}}, hidden: []string{"seconds"}},
	"connector_web_search.open_url": {
		input:  []toolField{{"url", "URL", ""}},
		output: []toolField{{"title", "Title", ""}, {"description", "Description", ""}, {"content", "Content", "text"}},
		hidden: []string{"url", "date", "can_open"},
	},
	"vibe.unified_harness_scratchpad": {
		input:  []toolField{{"action", "Action", ""}, {"path", "Path", ""}, {"content", "Content", "text"}},
		output: []toolField{{"message", "Result", ""}, {"content", "Content", "text"}},
		hidden: []string{"path", "verb"},
	},
	"vibe.create_goal": {input: []toolField{{"objective", "Objective", ""}}, output: goalResult[1:], hidden: append([]string{"objective"}, goalHidden...)},
	"vibe.get_goal":    {output: goalResult, hidden: goalHidden},
	"vibe.update_goal": {input: []toolField{{"status", "New status", ""}}, output: goalResult, hidden: goalHidden},
	"vibe.cron": {
		input: []toolField{{"action", "Action", ""}, {"id", "Schedule", ""}, {"interval_seconds", "Every (seconds)", ""},
			{"cron", "Cron expression", ""}, {"prompt", "Prompt", "text"}},
		output: []toolField{{"message", "Result", ""}},
		hidden: []string{"verb"},
		list:   "loops", listItem: func(l map[string]any) string {
			when := "cron " + spi.StringValue(l, "cron")
			if seconds := spi.StringValue(l, "interval_seconds"); seconds != "" {
				when = "every " + seconds + " seconds"
			}
			if paused, _ := l["paused"].(bool); paused {
				when += ", paused"
			}
			return fmt.Sprintf("%s (%s): %s", spi.StringValue(l, "id"), when, spi.StringValue(l, "prompt"))
		},
	},
	"vibe.compact_context": {
		input:  []toolField{{"extra_instructions", "Instructions", "text"}},
		output: []toolField{{"message", "Result", ""}},
	},
	toolDiscovery: {
		input:  []toolField{{"mode", "Mode", ""}},
		output: []toolField{{"toolCount", "Tools found", ""}},
		hidden: []string{"mode", "connectorNoticeCount"},
	},
}

// renderLayout renders a tool that has a layout.
func renderLayout(tool *schema.ToolInfo, layout toolLayout) string {
	blocks := renderFields(tool.Input, layout.input, nil, "Input", false)

	result, structured := tool.Output["structured_content"].(map[string]any)
	if text := contentText(tool.Output["content"]); !structured && text != "" {
		blocks = append(blocks, spi.CodeFence("text", spi.CapRunes(spi.SanitizeShellOutput(text), maxOutputRunes)))
	}
	fields := make(map[string]any, len(result)+1)
	for key, value := range result {
		if goal, ok := value.(map[string]any); ok && key == "goal" {
			for goalKey, goalValue := range goal {
				fields[goalKey] = goalValue
			}
			continue
		}
		fields[key] = value
	}
	if name, ok := tool.Output[agentNameKey]; ok {
		fields[agentNameKey] = name
	}
	hidden := layout.hidden
	var bullets []string
	if items, ok := fields[layout.list].([]any); ok && layout.listItem != nil {
		for _, entry := range items {
			if item, ok := entry.(map[string]any); ok {
				bullets = append(bullets, "- "+oneLine(layout.listItem(item)))
			}
		}
		if len(bullets) == 0 {
			bullets = []string{"None"}
		}
		hidden = append([]string{layout.list}, hidden...)
	}
	blocks = append(blocks, renderFields(fields, layout.output, hidden, "Output", true)...)
	if len(bullets) > 0 {
		blocks = append(blocks, strings.Join(bullets, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

// renderFields renders the listed fields in order, then whatever is left as JSON.
// Empty values, and false flags in a result, say nothing and are skipped.
func renderFields(values map[string]any, fields []toolField, hidden []string, rest string, isResult bool) []string {
	var blocks []string
	consumed := append([]string{}, hidden...)
	for _, field := range fields {
		consumed = append(consumed, field.key)
		value := spi.StringValue(values, field.key)
		switch nested := values[field.key].(type) {
		case map[string]any, []any: // not the plain value this layout expects
			blocks = append(blocks, "**"+field.label+":**\n"+cappedJSON(nested))
			continue
		}
		if isResult {
			value = spi.CapRunes(strings.TrimRight(spi.SanitizeShellOutput(value), "\n"), maxOutputRunes)
		}
		switch {
		case strings.TrimSpace(value) == "" || isResult && value == "false":
		case field.lang == "":
			blocks = append(blocks, "**"+field.label+":** "+oneLine(value))
		default:
			blocks = append(blocks, "**"+field.label+":**\n"+spi.CodeFence(field.lang, value))
		}
	}
	left := make(map[string]any)
	for key, value := range values {
		if items, isList := value.([]any); value != nil && (!isList || len(items) > 0) {
			left[key] = value
		}
	}
	if extra := spi.RenderGenericJSON(left, consumed...); extra != "" {
		blocks = append(blocks, "**"+rest+":**\n"+extra)
	}
	return blocks
}
