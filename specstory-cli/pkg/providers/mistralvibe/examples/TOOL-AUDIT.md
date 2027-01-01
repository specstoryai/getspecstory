# Mistral Vibe Tool Audit

## Live session, Vibe 3.2.10

Environment: Linux x86_64, default configuration, no MCP servers or plugins, model `mistral-5-0-flash`.

`session-3.2.10/session.md` was written by `specstory run vibe`, and `session-3.2.10/session-data.json` by `specstory sync vibe --debug-raw`. The session asked for each step by name rather than asking Vibe to enumerate its tools, so it is not the full enumeration session the provider guide describes. All 12 tool calls appear once, in order, each with its own result.

| Tool | Markdown line | Grade | Data line | Comment |
| --- | --- | --- | --- | --- |
| `vibe.todo` | 44 | formatted | 59 | checklist, one item in progress |
| `file_system.write_file` | 59 | formatted | 141 | path and content in a language fence |
| `file_system.read_file` | 81 | formatted | 182 | path and file content in a language fence |
| `file_system.edit` | 102 | formatted | 228 | path and diff |
| `file_system.bash` | 124 | formatted | 270 | command, timeout and stdout |
| `vibe.todo` | 154 | formatted | 324 | checklist |
| `file_system.bash` | 169 | formatted | 406 | command, timeout, stderr and `Exit code: 3` |
| `file_system.read_file` | 197 | formatted | 448 | failed call: error text and input |
| `vibe.todo` | 224 | formatted | 501 | checklist |
| `vibe.web_search` | 233 | formatted | 571 | query, answer and source links |
| `ui.ask_user_question` | 277 | formatted | 646 | question, options and the chosen answer |
| `vibe.todo` | 296 | formatted | 714 | checklist, all done |

The last two questions in the file were asked after resuming the session.

## Captured session, Vibe 3.2.8

The records are in `../testdata/checkpointed-3.2.8`. They come from a real session and keep Vibe's record structure, but they are a selection and their contents were replaced. `checkpointed-3.2.8.md` is that fixture rendered by `specstory sync`.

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

## Not exercised

`../testdata/tools.txt` lists every tool Vibe 3.2.10 can name. The tools below were not called in either session. They use generic JSON rendering, and their success and failure output has not been checked.

Offered to the live session as provided tools, but not called:

- `connector_web_search.open_url`
- `vibe.attach_pull_request`
- `vibe.compact_context`
- `vibe.create_goal`
- `vibe.cron`
- `vibe.detach_pull_request`
- `vibe.get_goal`
- `vibe.unified_harness_scratchpad`
- `vibe.update_goal`

Built in to the runtime. They need a session that uses skills, background processes, or subagents:

- `agents.interrupt`
- `agents.list`
- `agents.list_configs`
- `agents.send_message`
- `agents.spawn`
- `process.list`
- `process.output`
- `process.start`
- `process.stop`
- `process.write`
- `self.sleep`
- `self.wait`
- `skill.read`

Known to Vibe but not among the live session's provided tools. They depend on other Vibe features or settings, or on a signed-in account:

- `connector_web_search.finance_search`
- `connector_web_search.news_search`
- `connector_web_search.weather_search`
- `connector_web_search.web_search`
- `vibe.archive_sessions`
- `vibe.enter_worktree`
- `vibe.list_projects`
- `vibe.list_sessions`
- `vibe.mark_sessions_seen`
- `vibe.move_to_project`
- `vibe.pin_sessions`
- `vibe.read_session`
- `vibe.rename_session`
- `vibe.request_answer`
- `vibe.restore_sessions`
- `vibe.send_to_session`
- `vibe.set_pr_archive_on_merge`
- `vibe.set_pr_auto_fix`
- `vibe.set_pr_auto_merge`
- `vibe.start_session`
- `vibe.web_fetch`
