# Mistral Vibe Tool Audit

Environment: Vibe 3.2.8, Linux x86_64, default configuration, no MCP servers or plugins, model `mistral-5-0-flash`.

The records are in `../testdata/checkpointed-3.2.8`. They come from a real session and keep Vibe's record structure, but they are a selection and their contents were replaced. `checkpointed-3.2.8.md` is that fixture rendered by `specstory sync`. This is not yet the dedicated tool enumeration session the provider guide describes.

## Graded tool calls

| Tool | Markdown line | Grade | Data | Comment |
| --- | --- | --- | --- | --- |
| `file_system.bash` | 25 | formatted | chunk 1, entry 4 | command and stdout |
| `file_system.bash` | 46 | formatted | chunk 1, entry 5 | non-zero exit code and stderr |
| `file_system.bash` | 68 | formatted | chunk 1, entry 6 | non-zero exit code with no output |
| `file_system.read_file` | 85 | formatted | chunk 1, entry 7 | path, limit, file content in a language fence |
| `file_system.write_file` | 105 | formatted | chunk 1, entry 8 | path and content in a language fence |
| `file_system.edit` | 121 | formatted | chunk 2, entry 1 | path and diff |
| `vibe.todo` | 137 | formatted | chunk 2, entry 2 | checklist |
| `ui.ask_user_question` | 146 | formatted | chunk 2, entry 3 | question, options, and answer |
| `vibe.web_search` | 158 | formatted | chunk 2, entry 4 | query, answer, and source links |
| `file_system.read_file` | 176 | formatted | chunk 2, entry 5 | failed call: error text and input |
| `read_file_path…` | 195 | formatted | chunk 2, entry 6 | failed call to a tool name the model made up; typed `unknown` |

## Declared but not exercised

`../testdata/tools.txt` lists every tool Vibe can name. These did not appear in the captured session, so they use generic JSON rendering:

- `agents.interrupt`
- `agents.list`
- `agents.list_configs`
- `agents.send_message`
- `agents.spawn`
- `connector_web_search.open_url`
- `connector_web_search.web_search`
- `process.list`
- `process.output`
- `process.start`
- `process.stop`
- `process.write`
- `self.sleep`
- `self.wait`
- `skill.read`
- `vibe.attach_pull_request`
- `vibe.create_goal`
- `vibe.cron`
- `vibe.detach_pull_request`
- `vibe.get_goal`
- `vibe.set_pr_archive_on_merge`
- `vibe.set_pr_auto_fix`
- `vibe.set_pr_auto_merge`
- `vibe.unified_harness_scratchpad`
- `vibe.update_goal`
- `vibe.web_fetch`

`skill.read`, `process.*`, `agents.*`, and `self.*` need a session that uses skills, background processes, or subagents. The pull request tools, goals, and `vibe.cron` need the matching Vibe features. The `connector_web_search` tools need a signed-in account.
