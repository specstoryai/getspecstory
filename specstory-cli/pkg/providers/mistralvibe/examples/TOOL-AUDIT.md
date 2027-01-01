# Mistral Vibe Tool Audit

Tested with Vibe 3.2.10 and 3.2.8 on Linux x86_64, default configuration, no MCP servers or plugins, model `mistral-5-0-flash`. `versions.txt` has the version banners.

## Live sessions, Vibe 3.2.10

The files are in `session-3.2.10/`. The Markdown is what SpecStory writes for each session, and the JSON comes from `specstory sync vibe --debug-raw`. In each session every tool call appears once, in order, with its own result.

### Basic tools

`session.md` and `session-data.json`.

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

### Tool test

`tool-test.md` and `tool-test-data.json`. The prompt asked for each tool by name.

| Tool | Markdown line | Grade | Data line | Comment |
| --- | --- | --- | --- | --- |
| `search_tool_functions` | 40 | formatted | 59 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 55 | formatted | 93 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 70 | formatted | 127 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 91 | formatted | 173 | mode and number of tools found; Vibe does not record the search text |
| `process.start` | 106 | formatted | 207 | command, process ID and status |
| `process.output` | 128 | formatted | 244 | terminal output and process status |
| `process.write` | 152 | formatted | 289 | text sent |
| `process.output` | 173 | formatted | 327 | terminal output and process status |
| `process.list` | 198 | formatted | 372 | bullet per process |
| `process.stop` | 211 | formatted | 412 | process and final status |
| `process.output` | 228 | formatted | 449 | terminal output and process status |
| `search_tool_functions` | 251 | formatted | 506 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 266 | formatted | 540 | mode and number of tools found; Vibe does not record the search text |
| `agents.list_configs` | 281 | formatted | 574 | bullet per agent type |
| `agents.spawn` | 294 | formatted | 611 | type, task and the name of the started subagent |
| `search_tool_functions` | 320 | formatted | 659 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 335 | formatted | 693 | mode and number of tools found; Vibe does not record the search text |
| `agents.list` | 356 | formatted | 739 | bullet per agent |
| `agents.send_message` | 369 | formatted | 778 | agent and message |
| `agents.interrupt` | 387 | formatted | 814 | agent and reason |
| `search_tool_functions` | 408 | formatted | 867 | mode and number of tools found; Vibe does not record the search text |
| `self.sleep` | 423 | formatted | 907 | duration |
| `search_tool_functions` | 440 | formatted | 960 | mode and number of tools found; Vibe does not record the search text |
| `search_tool_functions` | 455 | formatted | 1000 | mode and number of tools found; Vibe does not record the search text |
| `connector_web_search.open_url` | 470 | formatted | 1040 | URL, title and page text |
| `vibe.unified_harness_scratchpad` | 502 | formatted | 1091 | action, path and content |
| `vibe.unified_harness_scratchpad` | 525 | formatted | 1143 | action, path and content |
| `vibe.create_goal` | 557 | formatted | 1206 | objective and status |
| `vibe.get_goal` | 576 | formatted | 1266 | objective, status and usage |
| `vibe.cron` | 601 | formatted | 1341 | action, schedule and result |
| `vibe.cron` | 626 | formatted | 1401 | action, schedule and result |
| `vibe.cron` | 643 | formatted | 1459 | action, schedule and result |
| `vibe.update_goal` | 692 | formatted | 1530 | new status and usage |

The subagent's two turns are shown as text after the calls. Its own conversation is a separate session that is not exported.

### Compaction

`compaction.md` and `compaction-data.json`. The conversation from before the compaction is kept.

| Tool | Markdown line | Grade | Data line | Comment |
| --- | --- | --- | --- | --- |
| `file_system.bash` | 21 | formatted | 47 | command, description and stdout |
| `vibe.unified_harness_scratchpad` | 46 | formatted | 78 | action, path and content |
| `vibe.compact_context` | 95 | formatted | 178 | instructions and result |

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

`../testdata/tools.txt` lists every tool Vibe 3.2.10 can name. These were not called in any session, so they use generic JSON rendering and their output has not been checked:

| Tool | Reason |
| --- | --- |
| `connector_web_search.finance_search` | not offered; another connector capability |
| `connector_web_search.news_search` | not offered; another connector capability |
| `connector_web_search.weather_search` | not offered; another connector capability |
| `connector_web_search.web_search` | not offered; another connector capability |
| `self.wait` | asked for, but not offered to the session |
| `skill.read` | asked for, but not offered to the session |
| `vibe.archive_sessions` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.attach_pull_request` | changes pull requests |
| `vibe.detach_pull_request` | changes pull requests |
| `vibe.enter_worktree` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.list_projects` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.list_sessions` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.mark_sessions_seen` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.move_to_project` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.pin_sessions` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.read_session` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.rename_session` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.request_answer` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.restore_sessions` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.send_to_session` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.set_pr_archive_on_merge` | changes pull requests |
| `vibe.set_pr_auto_fix` | changes pull requests |
| `vibe.set_pr_auto_merge` | changes pull requests |
| `vibe.start_session` | not offered; needs Vibe's multi-session, project, or worktree features |
| `vibe.web_fetch` | not offered; `connector_web_search.open_url` was offered instead |
