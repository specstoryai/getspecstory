# Specstory CLI Changelog

## Unreleased

### 📢 Announcements

- The SpecStory CLI now supports [Mistral Vibe](https://docs.mistral.ai/mistral-vibe) (i.e. `vibe`), Mistral's terminal coding agent, for sessions created from Mistral Vibe version `3.2.8` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), [Copilot CLI](https://github.com/features/copilot/cli), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [VS Code Copilot](https://code.visualstudio.com/docs/setup/copilot), [Muse Code](https://developer.meta.com/ai/products/muse-code/), [Pi](https://pi.dev), [Qwen Code](https://github.com/QwenLM/qwen-code), [Grok Build](https://x.ai/cli), [OpenCode](https://opencode.ai/) and [Cursor Cloud Agents](https://cursor.com/docs/cloud-agent).
- Mistral Vibe sessions can be resumed into another agent with `specstory resume`. Resuming another agent's session into Mistral Vibe is not supported yet.

### 🐛 Bug Fixes

- `specstory resume <agent> --session <id>` now works for an agent that can only resume its own sessions, such as Antigravity CLI, when the session is that agent's own. Previously it was refused before the session was looked at.

## v2.17.1 2026-12-28

### 🐛 Bug Fixes

- The `--no-cloud-sync` flag is now honored by `specstory watch`, `specstory resume` and `specstory search`, not just by `run` and `sync`. Previously these three commands accepted the flag but, if you were logged in to SpecStory Cloud, still uploaded the sessions they saved. They also now report an error when `--no-cloud-sync` and `--only-cloud-sync` are used together, as `run` and `sync` already did. Thanks to Mohammed Omer A. Bin Afif for the bug report.
- Turning off local markdown files with `enabled = false` under `[local_sync]` in `config.toml` is now honored by `specstory watch`, `specstory resume` and `specstory search`, not just by `run` and `sync`. Previously these three commands still wrote markdown files locally unless you also passed `--only-cloud-sync`.
- If a `config.toml` section header had a comment after it, such as `[providers] # local commands`, then `specstory resume`, `specstory search` and `specstory skills` could damage the config file when they save your preferences. Saving could either delete that section, or add a second `[resume]` or `[skills]` section. A duplicate section makes the file invalid, so SpecStory ignored all of your settings in it. If your settings are being ignored, check the file for a duplicate section and delete the extra one. Thanks again to Mohammed Omer A. Bin Afif for the bug report.
- On Windows, SpecStory no longer occasionally hangs when it should be exiting: after you quit the agent in `specstory run` or `specstory resume`, or press Ctrl+C in `specstory watch`. If Windows reported a file watching error just as SpecStory was shutting down, the file watcher could get stuck closing and SpecStory never exited. SpecStory now stops waiting for a stuck file watcher after 5 seconds. This could affect every supported agent except Cursor Cloud Agents.

## v2.17.0 2026-11-06

### 📢 Announcements

- The SpecStory CLI now supports [GitHub Copilot CLI](https://github.com/features/copilot/cli) (i.e. `copilot`), for sessions created from Copilot CLI version `1.0.105` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [VS Code Copilot](https://code.visualstudio.com/docs/setup/copilot), [Muse Code](https://developer.meta.com/ai/products/muse-code/), [Pi](https://pi.dev), [Qwen Code](https://github.com/QwenLM/qwen-code), [Grok Build](https://x.ai/cli), [OpenCode](https://opencode.ai/) and [Cursor Cloud Agents](https://cursor.com/docs/cloud-agent). Sessions Copilot runs for the GitHub Copilot app and for VS Code's Agents window are saved too, since they are stored the same way. Thanks to [sawankumarbundelkhandi](https://github.com/sawankumarbundelkhandi) for the GitHub Copilot CLI provider contribution in [PR 349](https://github.com/specstoryai/getspecstory/pull/349).
- Copilot CLI is a cross-provider `specstory resume` target: you can resume any agent's session into Copilot CLI, and resume a Copilot CLI session into another agent.

### ⚙️ Improvements

- `specstory resume` and `specstory search` now show who a session belongs to when a project is shared with your team in SpecStory Cloud. Teammates' sessions and search results are labeled with their name, or their email if they have no name set. Your own sessions stay unlabeled. Shared projects are labeled the same way, with a count when more teammates have their own copy, such as `Greg +1`.

### 🐛 Bug Fixes

- The last turn of a Muse Code session is saved when Muse exits. Muse could write it and exit before SpecStory noticed, leaving that turn out of the history until the next `specstory sync`.
- Long session titles and search matches no longer run past the edge of the terminal in `specstory resume` and `specstory search`, which could cut off the end of the line, including the prompt count on sessions with a long one.

## v2.16.1 2026-11-02

### 🐛 Bug Fixes

- Cursor IDE chats created in Cursor `3.27.14` or higher are saved again. That Cursor release changed how it stores a chat's message list, so SpecStory treated every new chat as empty: `specstory sync`, `run` and `watch` skipped it with "no conversation", and `specstory list`, `search` and `resume` left it out. Chats created before the Cursor update were not affected. Re-run `specstory sync cursoride` to save any chats that were skipped. Thanks to [diegodtanton](https://github.com/diegodtanton) for the detailed report in [issue 377](https://github.com/specstoryai/getspecstory/issues/377).
- Cursor IDE chats from multi-root windows that were never saved as a `.code-workspace` file (folders added with "Add Folder to Workspace…") are now found. SpecStory only recognized saved `.code-workspace` files as multi-root workspaces, so `specstory sync` and `watch` run from one of the window's folders found none of its chats. Those chats are now saved to the first folder's `.specstory/history`, the same place a saved `.code-workspace` window already puts them. The same matching is used for VS Code Copilot. Re-run `specstory sync cursoride` from the first folder to save chats that were missed. Thanks to [iemgnod](https://github.com/iemgnod) for the report in [issue 223](https://github.com/specstoryai/getspecstory/issues/223).
- `specstory list`, `search` and `resume` now show Cursor IDE chats from a multi-root window under the window's first folder instead of under the `.code-workspace` file path, so the project they list is one you can run `specstory sync` from.

## v2.16.0 2026-10-18

### 📢 Announcements

- The SpecStory CLI now supports [Cursor Cloud Agents](https://cursor.com/docs/cloud-agent) (i.e. `cursorcloud`), Cursor's hosted agents launched from `https://cursor.com/agents`, Slack, GitHub, Linear, the Cursor apps, or the Cloud Agents API, for sessions read from Cloud Agents API version `1.0.0`. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [VS Code Copilot](https://code.visualstudio.com/docs/setup/copilot), [Muse Code](https://developer.meta.com/ai/products/muse-code/), [Pi](https://pi.dev), [Qwen Code](https://github.com/QwenLM/qwen-code), [Grok Build](https://x.ai/cli) and [OpenCode](https://opencode.ai/).
- Cursor Cloud agent sessions are never written to your local machine by Cursor, so SpecStory reads them from the Cursor API with your Cursor API key (provide via the `CURSOR_API_KEY` ENV var, or `cursor_api_key` under `[providers]` in `~/.specstory/cli/config.toml`) and matches agents to your project by its git `origin`.
- The Cursor API serves full session transcripts, including tool calls and their output, for only 24 hours after a run finishes; after that it returns only the conversation text. SpecStory keeps a local copy of each Cursor Cloud Agent transcript in `.specstory/cursorcloud/` in your project (or in the directory set by `cursorcloud_mirror_dir` in `~/.specstory/cli/config.toml`), so a session synced within those 24 hours keeps its tool calls. Run `specstory sync` at least every 24 hours, or keep `specstory watch` running, to capture the details of each run in time. Don't delete the `.specstory/cursorcloud/` directory in your project or a run older than 24 hours can only be rebuilt from the conversation text alone without its tool calls. The directory holds unredacted transcripts, so SpecStory adds a `.gitignore` file to that directory to keep it out of git.
- You can resume a Cursor Cloud Agent session into another agent, and resume any agent's session into a Cursor Cloud Agent. Resuming a Cursor Cloud Agent session into Cursor Cloud reopens the same agent. Resuming any other session starts a new cloud agent, which is a new paid run, seeded with the session so far. Sessions over 1,000,000 characters are too large to resume into a Cursor Cloud Agent.

### 🐛 Bug Fixes

- A session resumed with `specstory resume` into an agent that shows session titles (Cursor CLI, Cursor IDE, Cursor Cloud Agents, VS Code Copilot, Droid, DeepSeek TUI or OpenCode) is now titled with the original session's first prompt, as it is in `specstory list` and SpecStory Cloud. Previously it was titled with a short filename slug such as `tell-me-all-about`, and sessions from Claude Code, Codex CLI, Gemini CLI and Pi were titled "Resumed session".

## v2.15.1 2026-09-24

### 🐛 Bug Fixes

- Your answers to Codex CLI's `request_user_input` questions are now included in saved markdown. Previously the question and options were saved, but the selected option and any note were dropped, leaving an empty result. Each question is now shown with its options and your answer underneath, and questions you cancelled are marked as unanswered. Thanks to [daviddwlee84](https://github.com/daviddwlee84) for the detailed report and reproduction in [issue 333](https://github.com/specstoryai/getspecstory/issues/333).
- For Codex tools that SpecStory doesn't have a dedicated format for, the tool's arguments are now also shown as JSON. Previously they were lost whenever the tool also returned output.
- On Windows, `specstory run` and `specstory watch` no longer stop saving sessions partway through. Occasionally, when the agent created new session files while SpecStory was starting to watch a new directory, the file watcher could hang: no error was shown, and nothing more was saved to markdown or SpecStory Cloud until SpecStory was restarted. This could affect every supported agent.

## v2.15.0 2026-09-23

### 📢 Announcements

- The SpecStory CLI now supports [OpenCode](https://opencode.ai/) (i.e. `opencode`), the open source terminal coding agent, for sessions created from OpenCode version `2.0.14` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [VS Code Copilot](https://code.visualstudio.com/docs/setup/copilot), [Muse Code](https://developer.meta.com/ai/products/muse-code/), [Pi](https://pi.dev), [Qwen Code](https://github.com/QwenLM/qwen-code) and [Grok Build](https://x.ai/cli).
- OpenCode is a cross-provider `specstory resume` target: you can resume any agent's session into OpenCode, and resume an OpenCode session into another agent. OpenCode's free Zen models decline to continue a conversation that was not produced through Zen, so a resumed session needs another configured model to continue. Thanks to [marton78](https://github.com/marton78) for the original OpenCode provider contribution in [PR 156](https://github.com/specstoryai/getspecstory/pull/156).

### ✏️ Markdown Enhancements

- Grok Build's image, video, workflow, scheduler, and feedback tools now render as readable fields in saved markdown, with prompts and workflow scripts in code blocks, instead of as raw JSON.
- Grok Build's `search_tool` now lists each discovered tool's parameters (type, whether required, and description) instead of its full JSON schema. A single tool search can return hundreds of tools, so saved sessions that search connected integrations are now much shorter.
- Grok Build shell commands, monitors, background-task lookups, images, workflows, scheduled tasks, and feedback drafts now show their command, prompt, name, or ID in the collapsed tool header, so a session can be scanned without expanding each tool.
- Grok Build tool results no longer include Grok's notices about unrelated background tasks, or the wrapper tags around `grep` results. A background shell command's task ID, status, and output file now show as labeled fields.
- Grok Build `use_tool` results that are JSON are now shown in a JSON code block, and several tool fields now have consistently capitalized labels (e.g. `URL`, `Query`, `Description`).

## v2.14.1 2026-09-22

### 🐛 Bug Fixes

- Claude Code sessions are now found when `CLAUDE_CONFIG_DIR` is set. Claude Code uses this variable to run separate profiles (for example, a personal and a work account), each storing its sessions in `$CLAUDE_CONFIG_DIR/projects`, but SpecStory only read `~/.claude/projects`. As a result, `specstory sync` reported the sessions as not found, and `specstory run` and `specstory watch` silently saved nothing. SpecStory now reads from the same place Claude Code writes to, so `CLAUDE_CONFIG_DIR="$HOME/.claude-work" specstory run claude` saves that profile's sessions without symlinking its `projects` directory into `~/.claude`. Thanks to [simkimsia](https://github.com/simkimsia) for the detailed report in [issue 325](https://github.com/specstoryai/getspecstory/issues/325).
- Codex CLI tool output from code mode `exec` calls is now included in saved markdown and SpecStory Cloud sessions. Previously this output was silently dropped because Codex writes it as a list of content parts rather than as text. Images in tool output are noted with an `[image]` marker rather than embedded.
- Long Codex CLI tool output is now truncated after 5000 characters instead of 5000 bytes, so the cut no longer splits multi-byte characters (e.g. Chinese text or emoji) and leaves saved markdown as invalid UTF-8. Thanks to [daviddwlee84](https://github.com/daviddwlee84) for reporting the same problem with Codex custom-tool inputs in [issue 311](https://github.com/specstoryai/getspecstory/issues/311), which was resolved in v2.13.0.
- Session names derived from a long first prompt are now shortened to 100 characters instead of 100 bytes. Prompts written without spaces, such as Chinese, no longer end in `��` replacement characters in `specstory list`, `specstory resume`, and SpecStory Cloud session titles.

## v2.14.0 2026-09-22

### 📢 Announcements

- The SpecStory CLI now supports [Grok Build](https://x.ai/cli) (i.e. `grok`, `agent`), SpaceXAI's terminal coding agent, for sessions created from Grok Build version `1.0.34` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [VS Code Copilot](https://code.visualstudio.com/docs/setup/copilot), [Muse Code](https://developer.meta.com/ai/products/muse-code/), [Pi](https://pi.dev) and [Qwen Code](https://github.com/QwenLM/qwen-code).
- Grok is a cross-provider `specstory resume` target: you can resume any agent's session into Grok, and resume a Grok session into another agent.

### 🐛 Bug Fixes

- Bare `specstory run` launches Claude Code as documented, rather than choosing the first provider alphabetically. The help text and configured command now use the same default.
- Muse Code sessions containing a single JSONL line larger than the 64MB limit now render with that line skipped, instead of failing to render the whole session.

## v2.13.0 2026-09-17

### ⚙️ Improvements

- `specstory check` now treats missing optional agents as informational instead of showing a failed check for each agent you haven't installed. Permission problems, broken installations, and unreadable IDE storage still appear as errors, as does a missing custom command supplied with `-c`. Exit codes are unchanged.
- Pi transcripts now include edit diffs, read ranges, search options, and clearer PowerShell tool output. Narration and tool calls retain their original order, and unfamiliar tool fields are preserved instead of silently omitted.
- `specstory skills` now recognizes Pi as an installation target, using `.pi/skills` for project skills and `~/.pi/agent/skills` for global skills.
- Claude Code live session saving (`specstory run` or `specstory watch`) now defers file writes (transcript, statistics, and debug writes) while a Bash or PowerShell tool call is in progress, reducing cases where Claude Code 2.1.269+ diff sweep incorrectly shows SpecStory's files as edits made by those commands. Deferred updates are flushed on shutdown. `specstory sync` and final exports after Claude exits still write immediately, and a five-minute fallback prioritizes saving SpecStory history in case of a hung tool call, so very long commands that eventually do finish may still show these edits as originating with the tool.

### 🐛 Bug Fixes

- Improved saving when a coding agent exits: pending session updates finish in order, and final writes are picked up before `specstory run` returns. This fixes shutdown paths that could lose the last update or let an older save overwrite a newer one, including when an agent exits with an error. The agent's exit status is preserved.
- Selecting a session to resume now overrides conflicting resume flags in custom commands for Claude Code, Cursor CLI, Droid, Gemini, Antigravity, and DeepSeek TUI. Previously a configured session ID could take precedence over the session you selected.
- Cursor CLI live saving now picks up changes to existing sessions resumed outside SpecStory, rather than ignoring sessions that were already present when watching started. Reading a newly created session before its first message has been written no longer causes a crash.
- Pi sessions are now found consistently when you access a project through a symlink or use different path capitalization on a case-insensitive filesystem. Watching and resuming use the same canonical project location.
- Codex custom-tool inputs are no longer cut off after 200 characters in saved markdown. Remaining cases where embedded code fences could break transcript formatting are also fixed for Claude Code, Droid, and DeepSeek TUI tool output.
- Sessions transferred into DeepSeek TUI with `specstory resume` are now discoverable by project. Previously their generated file layout could hide the workspace information from session discovery, leaving them out of subsequent listings and syncs.

## v2.12.0 2026-09-16

### 📢 Announcements

- The SpecStory CLI now supports [Qwen Code](https://github.com/QwenLM/qwen-code) (i.e., `qwen`) for sessions created from Qwen Code version `0.23.4` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), [Visual Studio Code Copilot](https://code.visualstudio.com/docs/setup/copilot), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI), [Muse Code](https://developer.meta.com/ai/products/muse-code/) and [Pi](https://pi.dev). Qwen Code sessions can also be resumed in other agents with `specstory resume`, and other agents' sessions can be resumed in Qwen Code. Thanks to [JinYang88](https://github.com/JinYang88) for the alternative Qwen Code provider in [PR 267](https://github.com/specstoryai/getspecstory/pull/267), which informed clearer shell command transcripts that show the working directory and more consistent use of the shared session schema.
- Qwen is a cross-provider `specstory resume` target: you can resume any agent's session into Qwen, and resume a Qwen session into another agent.

### 🐛 Bug Fixes

- `pi_cmd` now works in your configuration file. Pi accepted a custom command from the `-c` flag, but the `pi_cmd` config key was silently ignored, so a custom Pi command or extra flags set there had no effect. Every agent that `specstory run` can launch now honors its `<agent>_cmd` key.

### ⚙️ Improvements

- The JSONL session providers (e.g., Claude Code, Codex CLI, Antigravity CLI, Pi, etc.) used to fail rendering a session upon encountering a single JSON line beyond a per provider size limit. The line size limit is now universal across providers (64MB), and the too long line is skipped with the rest of the session still rendering.

## v2.11.0 2026-09-14

### 📢 Announcements

- The SpecStory CLI now supports [Pi](https://pi.dev) for agent sessions created from Pi `0.85.1` (the current `@earendil-works/pi-coding-agent` release) or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), [Visual Studio Code Copilot](https://code.visualstudio.com/docs/setup/copilot), Google's [Antigravity CLI](https://antigravity.google/), [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI) and [Muse Code](https://developer.meta.com/ai/products/muse-code/). `specstory sync`, `list`, `search`, `reindex` and `check` all understand Pi sessions, including Pi's branching, compaction and tool results. Pi's own `PI_CODING_AGENT_DIR` and `PI_CODING_AGENT_SESSION_DIR` settings are honored, so sessions are found wherever Pi keeps them.
- `specstory run pi` and `specstory watch pi` save Pi sessions to local markdown and the SpecStory Cloud live as you work, the same as the other supported agents. `run pi` waits for the last save before it returns, and exits with Pi's own exit code when Pi fails.
- Pi is a cross-provider `specstory resume` target: you can resume any agent's session into Pi, and resume a Pi session into another agent. Pi continues an existing session by its exact id (`pi --session-id <id>`).

### 🐛 Bug Fixes

- `specstory watch` now exits with an error when no provider watcher could start, for example when watching a provider that does not support live watching. Previously it printed the watching banner and then silently exited 0.

## v2.10.0 2026-08-17

### 📢 Announcements

- The SpecStory CLI now supports [Muse Code](https://developer.meta.com/ai/products/muse-code/) for agent sessions created from Muse Code `0.1.0-R708.1` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), [Visual Studio Code Copilot](https://code.visualstudio.com/docs/setup/copilot), Google's [Antigravity CLI](https://antigravity.google/) and [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI).
- You can use `specstory resume` to resume Muse Code sessions in other coding agents, and to resume any agent's session into Muse Code.

### 🐛 Bug Fixes

- `output_dir` in `config.toml` is now honored by `specstory watch` and `specstory resume`, not just by `run` and `sync`. Previously only the `--output-dir` flag reached `watch`, so with the setting in your config file the startup save went to your configured directory while everything written during the watch went to `./.specstory/history` — leaving markdown in two places, with the configured copy going stale. Thanks to [petercurcio](https://github.com/petercurcio) for the detailed report in [issue 273](https://github.com/specstoryai/getspecstory/issues/273). If you hit this, the copies under `./.specstory/history` are the newer ones; move or delete them once, and everything lands in your configured directory from now on.
- Codex CLI sessions started in Codex `0.147.0`+ are saved again. Codex changed how its Codex CLI TUI records a conversation in that release, and SpecStory read only the older form, so those sessions produced a markdown file containing just a header, with every prompt and reply missing. Both forms are now read. This affects only sessions **started** in `0.147.0`+. Sessions from earlier versions, and older sessions you resume under `0.147` were never affected, and their markdown is unchanged. Re-run `specstory sync` to fill in any sessions that were saved empty.
- `specstory watch` and `specstory run` now behave the same way at startup whichever agent you are watching: they save new activity from that point on, and leave sessions that already exist alone. Previously Codex CLI, Droid CLI, DeepSeek TUI and Antigravity CLI re-saved and re-synced their existing sessions on every start, while Claude Code, Cursor, VS Code Copilot, Gemini CLI and Muse Code did not. Run `specstory sync` when you want existing sessions written or refreshed.
- The first update to a session that already had a markdown file is no longer missing from `specstory watch` output. The line was sometimes being swallowed as if it were startup noise, so for some agents, some of the time your first prompt after starting `watch` appeared to do nothing; only the second one showed up.
- `specstory run` and `specstory watch` no longer reprocess your entire Codex CLI history every time they start. Codex stores sessions by date, and while SpecStory only ever watched the last few days for live changes, it was scanning and re-saving every day directory going back to your first ever session — rewriting all that markdown and re-syncing it to the SpecStory Cloud on each launch. Startup now covers the same trailing window that live watching does, plus the day of a session you are resuming, however old it is. If you have a long Codex history, expect `run` and `watch` to start noticeably faster and stop touching old markdown files; a full `specstory sync` still processes everything as before.

## v2.9.0 2026-08-12

### 📢 Announcements

- The SpecStory CLI now supports native Windows and the Windows Subsystem for Linux (WSL). Install on Windows by downloading `SpecStoryCLI_Windows_x86_64.zip` (or `_arm64`) from the [GitHub release](https://github.com/specstoryai/getspecstory/releases) and putting `specstory.exe` on your PATH. Signing the binary, and a package manager install (e.g. winget) is planned. Since the binaries are not yet code-signed, Windows SmartScreen may show an "unrecognized app" warning on first run. WSL users should just keep using the standard Linux install, which now reads Windows-side IDE data automatically.

### 🔧 CLI Configuration & Commands

- New `--user-data-dir` flag on `sync`, `check`, `list` and `watch` points an IDE provider at a non-default install location, for portable installs and for reading a Windows-side install from WSL. It takes a `provider_id:path` pair and is repeatable, e.g. `--user-data-dir cursoride:D:\apps\cursor\current\data\user-data --user-data-dir copilotide:/opt/vscode/data`. The path is the user-data-dir itself (the parent of the `User` directory), the same value the IDE's own `--user-data-dir` argument takes. Supported provider IDs are `cursoride`, `copilotide`, `copilotide-insiders`, `copilotide-vscodium` and `copilotide-vscodium-insiders`. If the override path doesn't exist, SpecStory warns and falls back to the standard location for your OS rather than leaving the provider idle.
- New `--config-dir` flag on `run`, `sync` and `watch` relocates the project-level config directory — both where the default `config.toml` is created and where it is read from — for cases where the project directory itself shouldn't be written to, e.g. `specstory sync --config-dir ~/specstory-configs/myproject`. Without the flag the project-level config stays at `./.specstory/cli/config.toml`.
- New `--no-stats` flag on `run`, `sync`, `watch`, `resume` and `search` skips session statistics entirely, so `./.specstory/statistics.json` is neither read nor written. Statistics stay on by default; `--no-stats` cannot be combined with `--only-stats`.

### ⚙️ Improvements

- Cursor IDE and VS Code Copilot conversations from WSL and SSH remote workspaces are now discovered and saved. The IDE records the same project differently depending on how it was opened (local path, WSL distro, or SSH remote); SpecStory now matches all of these forms and aggregates the sessions from every matching workspace entry, so conversations are found no matter which environment they were created in. Running from inside WSL also works: SpecStory detects WSL and reads the IDE's data from the Windows side via `/mnt/c/`.
- When `--output-dir` is set, the project identity file `.project.json` now lives in that directory alongside the markdown, statistics and debug output, instead of staying at `./.specstory/.project.json` — so you still capture every SpecStory output file under one directory, and SpecStory Cloud sync reads the identity from there too. If you already use `--output-dir` with SpecStory Cloud, copy your existing `./.specstory/.project.json` into the output directory once to keep the same project identity.
- Session statistics (`./.specstory/statistics.json`) now stay current during `run`, `watch`, `resume` and `sync -s` as each session saves, instead of updating only during a full `sync`. Use the new `--no-stats` flag if you don't want this.

## v2.8.0 2026-08-10

### 🐛 Bug Fixes

- Fenced code blocks in the rendered markdown (those triple backticks) are now sized correctly across all providers. When a session included tool output that itself contained embedded code fences — a cat of a README, a diff of a markdown file — the resulting markdown could become unbalanced and wreck how rendering engines display everything after it. Fences are now sized past any backtick runs in the content, and the old backslash-escape workaround (which left visible \ artifacts) is gone. Thanks to [huangruizhe](https://github.com/huangruizhe) for diagnosing the problem and proposing the fix in [PR 241](https://github.com/specstoryai/getspecstory/pull/241), which was the inspiration for this change. Note: your existing markdown files may update once on your next sync as fences are resized and escape artifacts removed.
- Consecutive user messages (e.g. from a turn the agent never answered) are now separated by a --- divider in the generated markdown for all providers. This may also cause small one-time markdown updates on your next sync.
- `specstory watch` no longer silently disables an IDE provider when the watch starts before the project has ever been opened in that IDE. Previously, running `specstory watch` in a fresh directory and then opening it in Cursor or VS Code meant nothing was ever saved; the watcher now waits for the IDE to create the workspace and picks up the first session automatically.
- The Cursor IDE provider now prefers the workspace entry whose path exactly matches the on-disk spelling of the project directory. On macOS's case-insensitive filesystem, opening the same folder as ~/source/... and ~/Source/... creates two separate workspace entries, splitting sessions between them; SpecStory now reads and writes the entry the IDE itself will use, and launches the IDE with the canonical path so it stops creating case-duplicate entries.
- `specstory run` for an IDE provider no longer hangs before watching starts when a custom launcher command includes `--wait`.

### ⚙️ Improvements

- `specstory run` with an IDE provider (Cursor IDE, VS Code Copilot) now shows progress in the terminal: a note while waiting for the IDE to open the project, confirmation when it connects, and a line for each session save, instead of sitting silent while you work in the IDE.

## v2.7.0 2026-08-07

### 📢 Announcements

- The SpecStory CLI now supports [Visual Studio Code Copilot](https://code.visualstudio.com/docs/setup/copilot) for Copilot agent sessions created from  Visual Studio Code `1.132.0` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product), Google's [Antigravity CLI](https://antigravity.google/) and [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI).
- VS Code Insiders, VSCodium, and VSCodium Insiders are supported as their own providers (`copilotide-insiders`, `copilotide-vscodium`, `copilotide-vscodium-insiders`). They register automatically once they contain at least one Copilot chat, so machines without them see no extra providers in `check`, `watch`, or `sync`.
- You can use `specstory resume` to resume VS Code Copilot sessions in other coding agents, and to resume any agent's session into VS Code Copilot, including into a project folder that has never been opened in VS Code (SpecStory creates the workspace entry, which VS Code adopts on first open). When resuming into Copilot, SpecStory will prompt you to fully quit VS Code first: a running VS Code discards externally imported sessions when it exits.

## v2.6.0 2026-08-03

### 🐛 Bug Fixes

- The Codex CLI provider no longer holds an open file descriptor for every historical Codex session file during `specstory run` and `specstory watch` on macOS. File watches are now limited to a trailing 7-day window of session directories (plus the directory of a resumed session), and watches that age out of the window are released at day rollover, so file descriptor usage stays flat no matter how long a watch runs. Previously, installs with a large Codex session history could pin tens of thousands of descriptors per process and exhaust the system-wide file table, [issue 266](https://github.com/specstoryai/getspecstory/issues/266). All historical sessions are still scanned and synced at startup and during `specstory sync`, as before.
- The Claude Code provider no longer holds an open file descriptor for every historical Claude Code session file during `specstory run` and `specstory watch` on macOS. Session files modified within the trailing 7-day window are watched individually, and a periodic self-healing pass picks up new session files and re-watches dormant sessions the moment they become active again. Even a session idle for longer than the window resumes live markdown updates within seconds. Sessions are still fully covered at startup and during `specstory sync`, as before.

## v2.5.0 2026-07-24

### 📢 Announcements

- The SpecStory CLI now supports the [Antigravity CLI](https://antigravity.google/) (i.e. `antigravity-cli`, the `agy` binary) for sessions created from Antigravity CLI version `1.1.5` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), Factory's [Droid CLI](https://factory.ai/product/cli), [Cursor IDE](https://cursor.com/product) and [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI).
- The [Antigravity CLI](https://antigravity.google/) provider does _not_ support using `specstory resume` to resume other agent's sessions in Antigravity. Resuming Antigravity CLI sessions in other agents is fully supported. This is due to issues with creating the protocol buffer data structures Antigravity uses for session storage.
- The [Gemini CLI](https://github.com/google-gemini/gemini-cli) provider is now deprecated and will eventually be completely replaced by the [Antigravity CLI](https://antigravity.google/) provider. The Gemini CLI provider remains in place today to help with synchronizing legacy Gemini CLI sessions, and to allow those sessions to be resumed in other agents.

## v2.4.0 2026-07-20

### ⚙️ Improvements

- SpecStory coding agent session histories are now saved by default with secrets redacted via the [Betterleaks](https://github.com/betterleaks/betterleaks) library. Thank you to [warnes](https://github.com/warnes) for the [contribution](https://github.com/specstoryai/getspecstory/pull/235).
- Redaction also covers all the data synced to SpecStory Cloud, not just local markdown.

### 🔧 CLI Configuration & Commands

- If you don't want secret redaction for any reason (not recommended), use the `--no-redact-secrets` flag or `enabled = false` in the `[redaction]` section of your `.specstory/cli/config.toml`.

### 🐛 Bug Fixes

- Fixed some indeterminism in Clade Code session rendering order around the Claude `local-command-caveat` that could cause markdown edit churn on repeated `sync` runs.

## v2.3.0 2026-07-17

### 📢 Announcements

- The SpecStory CLI now supports the [Cursor IDE](https://cursor.com/product) (i.e. `cursoride`) for sessions created from Cursor version 3 or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), [Gemini CLI](https://github.com/google-gemini/gemini-cli), Factory's [Droid CLI](https://factory.ai/product/cli), and [DeepSeek TUI](https://github.com/Hmbown/CodeWhale)
- You can now use `specstory resume` to resume agent sessions from Cursor IDE into terminal coding agents such as Claude Code, and Codex.

## v2.2.0 2026-07-14

### 📢 Announcements

- [SpecStory Pro](https://specstory.com/pricing) users can now use `specstory resume` to resume agent sessions from other machines using any session that's been synced to their SpecStory Cloud account from any other computer.
- [SpecStory Pro](https://specstory.com/pricing) users can now use `specstory search` to search, browse and view agent sessions you've synced to SpecStory Cloud from any other computer.
- [SpecStory Pro](https://specstory.com/pricing) users can now use `specstory skills` to generate, review, and install skills forged from the SpecStory histories that are synced to SpecStory Cloud from all their computers.

### ⚙️ Improvements

- SpecStory CLI operations that use the `~/.specstory/sessions.db` SQLite database (e.g. `specstory reindex`, `specstory search`, `specstory resume`) now self-heal if the `sessions.db` file is removed but the `sessions.db-wal` and/or `session.db-shm` files remain.
- More agent sessions from the Cursor CLI provider are now attributed to the correct project in `specstory search` and `specstory resume` and not to an `unknown` project. This is challenging as the Cursor CLI agent session data does not include the project directory, and instead has a one-way hash of the project directory. We know use additional techniques to determine the correct project directory for the session, when it's possible to do so.

## v2.1.0 2026-07-06

### ⚙️ Improvements

- Delete any session or project from the `~/.specstory/sessions.db` index using the `d` hotkey in `specstory resume` or `specstory search`.
- Small improvement in the `specstory search` / `resume` TUI to label the currently active search query.

## v2.0.0 2026-06-29

### 📢 Announcements

- The SpecStory CLI now supports cross-project and cross-agent resume using `specstory resume`. Run `specstory resume` in any project dir and by default it shows you all the agent coding sessions for that project across all the supported providers. You can select any session and then select any coding agent you have installed to resume it in. For example, you can resume a Claude Code session in Codex. You can press `tab` in the UI to switch to a project browser and resume sessions from other projects in the current project. You can press `a` in the UI to filter the sessions by type of coding agent. You can pre-select the target agent you'll be resuming into by specifying it with `specstory resume <agent>`.
- The SpecStory CLI now supports indexed project and cross-project full-text search of your agent coding sessions using `specstory search`. By default you'll be searching across all projects, and you can limit it to the current project directory with `tab` and filter results to a specific agent with `a`.
- The `resume` and `search` features rely on a session index created in `~/.specstory/session.db`. This index is created automatically the first time you run `resume` or `search`, or you can create it manually with `specstory reindex`.

### ⚙️ Improvements

- Massive improvement in the `sync` performance for Claude Code projects with many sessions.
- Skip rendering content-less messages with just an agent header, [contribution](https://github.com/specstoryai/getspecstory/pull/237) by [huangruizhe](https://github.com/huangruizhe).

### 🐛 Bug Fixes

- The Codex CLI provider now respects `CODEX_HOME` if set, [issue 136](https://github.com/specstoryai/getspecstory/issues/136), [contribution](https://github.com/specstoryai/getspecstory/pull/238) by [Shravan-0](https://github.com/Shravan-0).

## v1.13.0 2026-05-18

### 📢 Announcements

- The SpecStory CLI now supports [DeepSeek TUI](https://github.com/Hmbown/DeepSeek-TUI) (i.e. `deepseek-tui`) for sessions created from DeepSeek TUI version `0.8.39` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/), [Gemini CLI](https://github.com/google-gemini/gemini-cli) and Factory's [Droid CLI](https://factory.ai/product/cli). Thank you to [KiBlazer](https://github.com/KiBlazer) for the [contribution](https://github.com/specstoryai/getspecstory/pull/218).

## v1.12.0 2026-03-19

### ⚙️ Improvements

- Improve markdown file naming accuracy for the Claude Code provider by filtering additional system-injected messages from slug generation.
- Ensure all markdown file names are lower case for consistency.
- Better efficiency by the Factory Droid CLI provider during `specstory watch` and `specstory watch droid` commands.

## v1.11.0 2026-03-02

### 📢 Announcements

- `specstory sync` now generates session statistics at `./.specstory/statistics.json`. This data is available for custom tooling or analysis, or you can safely ignore it.

### 🔧 CLI Configuration & Commands

- `specstory sync` now supports an `--only-stats` flag that skips the full local and/or cloud sync and only generates or updates `./.specstory/statistics.json`.

### ⚙️ Improvements

- Update project directory handling for the Gemini CLI provider. Gemini CLI `v0.30.0+` changed how it names project directories under `~/.gemini/tmp/`. Previously it used a SHA256 hash of the project's absolute path (e.g., `c18385f0...`). Now it uses the project folder's basename and stores the actual project path in a `.project_root` file inside that directory. [Issue #183](https://github.com/specstoryai/getspecstory/issues/183)
- Use file system events rather than polling in Gemini CLI provider to avoid noisy logging activity (every 30s) during `specstory watch`.

### 🐛 Bug Fixes

- Ensure Claude Code provider doesn't use session summary self-message as first user message when creating markdown file slug. [Contribution](https://github.com/specstoryai/getspecstory/pull/178) from @salmonumbrella.


## v1.10.0 2026-02-23

### 📢 Announcements

-  Added optional [OpenTelemetry](https://opentelemetry.io/) metrics for agent sessions. Enable via the `--telemetry-endpoint`, `--telemetry-service-name`, and `--no-telemetry-prompts` [flags](https://docs.specstory.com/integrations/terminal-coding-agents/usage#flags) on `run`, `sync`, or `watch`, or through the `telemetry` [configuration options](https://docs.specstory.com/integrations/terminal-coding-agents/usage#configuration). See the [OpenTelemetry](https://github.com/specstoryai/getspecstory/blob/dev/specstory-cli/README.md#open-telemetry) section of the README for more information.


## v1.9.0 2026-02-23

### ⚙️ Improvements

- SpecStory CLI now supports configuration files in TOML format at user (`~/.specstory/cli/config.toml`) and project (`./.specstory/cli/config.toml`) levels. See the [usage guide](https://docs.specstory.com/integrations/terminal-coding-agents/usage) for more details.

### 🔧 CLI Configuration & Commands

- Now the `specstory check` command checks your user and project level config files for validity.
- New `--debug-dir` flag and configuration to set the location of your debug output, separate from the `--output-dir` location.

## v1.8.0 2026-02-22

### 🔧 CLI Configuration & Commands

- Provide activity updates to stdout while `specstory watch` is running.
- `specstory watch --json` flag for easily parsable output activity updates.

### ✏️ Markdown Enhancements

- Added markdown rendering for the Codex CLI's new `exec_command` shell tool.

### 🐛 Bug Fixes

- Updated processing of tool call results in Gemini CLI provider to fix broken session rendering with newer versions of Gemini CLI.


## v1.7.0 2026-02-16

### 🔧 CLI Configuration & Commands

- New `--print` flag for `specstory sync -s {session-ID} --print` command to output the markdown to stdout rather than sync it to a file. The flag works for multiple sessions with `specstory sync -s {id1} -s {id2} --print`.
- For the `specstory run claude` command, prefer the Claude Code "native install", `~/.local/bin/claude`, over the npm install, `~/.claude/local/claude`, when both are present.

### 🐛 Bug Fixes

- Fixed slow `specstory run` startup when logged into SpecStory Cloud but the service is unavailable.


## v1.6.0 2026-02-08

### 🔧 CLI Configuration & Commands

- New `specstory list` command to list all sessions for all supported providers for the current project directory. Can also be used to list sessions for a specific provider, e.g. `specstory list claude`.
- `specstory list --json` flag for easily parsable output.


## v1.5.0 2026-01-31

### ⚙️ Improvements

- The Claude Code provider now gracefully handles corrupt JSON objects in JSONL session data, continuing to parse valid entries rather than failing to render the session.

### 🔧 CLI Configuration & Commands

- `specstory sync` now displays progress feedback while parsing sessions.
- The `-s` flag on `specstory sync` now accepts multiple session IDs: `specstory sync -s {id1} -s {id2}`.

### ✏️ Markdown Enhancements

- `WebFetch` and `WebSearch` tool outputs for the Claude Code provider now include the source URL and search term in their output.
- Improved markdown formatting for the Claude Code provider when `WebFetch` returns markdown content.


## v1.4.0 2026-01-29

### 📢 Announcements

- The SpecStory CLI now supports Factory's [Droid CLI](https://factory.ai/product/cli) (i.e. `droid`) for sessions created from Factory Droid version `0.56.3` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli), [Codex CLI](https://developers.openai.com/codex/cli/) and [Gemini CLI](https://github.com/google-gemini/gemini-cli).


## v1.3.0 2026-01-25

### 🔧 CLI Configuration & Commands

- Added a `--local-time-zone` flag to the `sync`, `run`, `watch` commands to use local timezone for file name and content timestamps rather than UTC.


## v1.2.0 2026-01-25

### 🔧 CLI Configuration & Commands

- Added a `specstory watch` command to watch a project directory for any coding agent activity from any supported provider and auto-save sessions to local markdown and/or the [SpecStory Cloud](https://cloud.specstory.com).
- Handle the case where `./.specstory/history` dir is deleted while the long running `run` or `watch` commands are still running.


## v1.1.0 2026-01-23

### 🔧 CLI Configuration & Commands

- Added a `--only-cloud-sync` flag to the `sync` and `run` commands to skip local markdown writes and only sync to the [SpecStory Cloud](https://cloud.specstory.com).


## v1.0.0 2026-01-16

### 📢 Announcements

- Now that the SpecStory CLI is open sourced under the [Apache 2.0 license](https://github.com/specstoryai/getspecstory/blob/main/specstory-cli/LICENSE.txt) at [https://github.com/specstoryai/getspecstory/tree/main/specstory-cli](https://github.com/specstoryai/getspecstory/tree/main/specstory-cli) it is now also graduating to `v1.0.0` 🎉 

### ⚙️ Improvements

- When logged in to [SpecStory Cloud](https://cloud.specstory.com/), show links to your project or session after `sync` or `run`.


## v0.18.0 2026-01-16

### 📢 Announcements

- The SpecStory CLI is now open sourced under the [Apache 2.0 license](https://github.com/specstoryai/getspecstory/blob/main/specstory-cli/LICENSE.txt) at [https://github.com/specstoryai/getspecstory/tree/main/specstory-cli](https://github.com/specstoryai/getspecstory/tree/main/specstory-cli) and [contributions](https://github.com/specstoryai/getspecstory/blob/main/specstory-cli/CONTRIBUTING.md) are welcome!

### ⚙️ Improvements

- Include the agent's question in the markdown output from `AskUserQuestion` tool use with the Claude Code provider.


## v0.17.0 2026-01-07

### ✏️ Markdown Enhancements

- A major internal refactor was done to move markdown generation from the providers to the CLI layer, and to standardize the markdown output across all providers.
- Updated the markdown version to `v2.1.0` with tool types standardized as ` write`, `read`, `search`, `shell`, `task`, `generic`, `unknown`, and with timestamps on all user and agent messages, where available.
- The Cursor CLI provider now generates SpecStory markdown `v2.1.0` files, which support a significantly enhanced web UI when sessions are viewed in the SpecStory Cloud web app.
- The Cursor CLI provider now preserves model "thinking" content in the markdown output.
- The Claude Code provider now provides timestamps for user and agent messages in the markdown output.
- The Claude Code provider no longer includes the `<system-reminder>...</system-reminder>` content about malicious content in the generated markdown on "Read" tool results.
- The Codex CLI provider has improved markdown output for the `shell_command` tool.

### 🐛 Bug Fixes

- Fixed an issue where the CLI would still initialize the analytics client library when the `--no-usage-analytics` flag was used.


## v0.16.0 2025-11-21

### 📢 Announcements

- The SpecStory CLI now supports Google's [Gemini CLI](https://github.com/google-gemini/gemini-cli) (i.e. `gemini`) for sessions created from Gemini CLI version `0.15.1` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code), [Cursor CLI](https://cursor.com/docs/cli) and [Codex CLI](https://developers.openai.com/codex/cli/).

### 🐛 Bug Fixes

- Fixed an issue where the Cursor CLI provider would not find sessions when a symlink was anywhere in the current working directory.


## v0.15.0 2025-11-15

### ✏️ Markdown Enhancements

- The Codex CLI provider now generates SpecStory markdown v2.0.0 files, which support a significantly enhanced web UI when sessions are viewed in the SpecStory Cloud web app.
- The Codex CLI provider now supports markdown output for the `apply_patch` tool, which is used to apply a patch to a file.


## v0.14.1 2025-11-14

### 🐛 Bug Fixes

- `specstory run` with the Claude Code provider no longer creates additional markdown files for "Warmup" messages.
- `specstory run` would give SpecStory Cloud sync stats timeout count of n - 1 sessions, where n is the number of incremental syncs attempted. This has been fixed.

## v0.14.0 2025-11-12

### ⚙️ Improvements

- Reduced network activity during more efficient bulk SpecStory Cloud syncs.
- Display count of session syncs that timed out during SpecStory Cloud syncs.
- Increased the timeout for SpecStory Cloud syncs to 120 seconds to account for initial syncs of large projects with many sessions.

### ✏️ Markdown Enhancements

- The Claude Code provider now skips putting "Warmup" messages in the markdown output.
- The Claude Code provider now generates SpecStory markdown v2.0.0 files, which support a significantly enhanced web UI when sessions are viewed in the SpecStory Cloud web app.
- "Bash" tool use now supports multi-line commands in the markdown output for the Claude Code provider.
- "Grep" tool use now extracts the pattern and path from the tool use arguments and displays them in the markdown output for the Claude Code provider.


## v0.13.0 2025-10-26

### 🔧 CLI Configuration & Commands

- Introduced a SpecStory Cloud sync debounce in `specstory run` to reduce the number of network syncs to the SpecStory Cloud.

### ✏️ Markdown Enhancements

- Removed the `<user_query>` tags around user messages in the markdown file names and markdown content that's output from newer versions of the Cursor CLI.

### 🐛 Bug Fixes

- Fixed the SpecStory cloud counters displayed after `specstory run` to match the actual number of sessions created/updated/skipped.


## v0.12.0 2025-10-23

### ⚙️ Improvements

- Skip the synthetic "warmup" user message that's always present in newer Claude Code sessions to generate more unique slugs for SpecStory history markdown filenames.
- A pure Go SQLite library now replaces the C-based SQLite library for Cursor CLI provider database operations, improving cross-platform compatibility and performance.


## v0.11.0 2025-10-05

### 📢 Announcements

- The SpecStory CLI now supports OpenAI's [Codex CLI](https://developers.openai.com/codex/cli/) (i.e. `codex`) for sessions created from Codex CLI version `0.42.0` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code) and [Cursor CLI](https://cursor.com/docs/cli).


## v0.10.1 2025-09-30

### 🐛 Bug Fixes

- Fixed an issue where the CLI would abort when encountering JSON in a Claude Code JSONL file that was larger than 10MB [issue #108](https://github.com/specstoryai/getspecstory/issues/108) The new limit is 250MB.


## v0.10.0 2025-09-26

### 📢 Announcements

- The SpecStory CLI now supports the [Cursor CLI](https://cursor.com/cli) (i.e. `cursor-agent`) for sessions created from Cursor CLI version `2025.09.18-7ae6800` or higher. Sessions from earlier versions may work, but are not officially supported. This provides the same support for saving to local markdown files and to the SpecStory Cloud as for [Claude Code](https://claude.ai/docs/api/claude-code).

### 🔧 CLI Configuration & Commands

- The `check`, `run` and `sync` commands now take an optional `<agent-provider>` argument to specify the provider to use for the command, e.g. `specstory check claude`, `specstory run cursor`, or `specstory sync claude`,  if unspecified it defaults to `claude` for `run` and both providers for `check` and `sync`
- The `-s` / `--session` flag replaces the `-u` / `--session-uuid` flag to specify a specific session ID for the `sync` command 
- The `--command` flag replaces the `--claude-code-cmd` flag to specify a custom command to run the agent

## v0.9.1 2025-09-10

### 🐛 Bug Fixes

- Fixed an issue where special characters in the project name were not being properly handled to find the Claude Code project directory [issue #102](https://github.com/specstoryai/getspecstory/issues/102)
- Fixed an issue where a symlink anywhere in the project directory was not being properly handled to find the Claude Code project directory [issue #85](https://github.com/specstoryai/getspecstory/issues/85)


## v0.9.0 2025-09-07

### 📢 Announcements

- Search across all your AI Chat history with the [SpecStory Cloud](https://cloud.specstory.com) web app
- Automatically synchronize your Claude Code AI chat sessions with SpecStory Cloud, when logged in, using `specstory sync` and `specstory run`

### 🔧 CLI Configuration & Commands

- Login to SpecStory Cloud using `specstory login`, logout using `specstory logout`
- Skip cloud sync, when logged in, using the `--no-cloud-sync` flag

### 🐛 Bug Fixes

- Don't create a new markdown file for a resumed or compacted session, append the resumed session to the existing markdown file
- Fixed stray usage output during non-usage related errors
- Fixed stray log output to stdout when running `specstory -v`, `specstory --version`, `specstory --help`, `specstory -h`, and invalid flags.


## v0.8.0 2025-08-06

### ⚙️ Improvements

- Skip writing markdown files for sessions that have no user messages, this is especially useful to avoid creating empty markdown files when using interactive mode (`specstory run`)

### 🔧 CLI Configuration & Commands

- Fancy-schmancy new SpecStory logo that shows for `specstory` and  `specstory help`
- Improved the output of `specstory sync`, to include showing the progress of parsing and processing JSONL files

### 🐛 Bug Fixes

- Use of `/clear` command in Claude Code was resulting in subsequent sessions that were not being written to markdown files
- Use of `/compact` or force-compacting the history in Claude Code was resulting in subsequent sessions that were not being written to markdown files
- Fixed stray log output to stdout when running `specstory run`, `specstory version`, and `specstory help`


## v0.7.0 2025-08-04

### ⚙️ Improvements

- Creates a `.specstory/.project.json` file to track the project ID and name the project, in preparation for the future cloud sync feature in the CLI
- Moved to structured logging with `log/slog`

### ✏️ Markdown Enhancements

- Uses the Claude Code provided summary of the session as the header of the markdown file, if available
- Normalized the header formatting of markdown files to match the Cursor/VSC extension's markdown

### 🔧 CLI Configuration & Commands

- Improved the explanation provided when `specstory sync` is run in a directory that is not an existing Claude Code project directory
- `specstory check` now tells you where the `claude` command that SpecStory will use is located
- New `--console` flag for the `run` and `sync` commands to enable error/warn/info debug output to stdout, replaces the `--verbose` flag
- New `--debug` flag for the `run` and `sync` commands to enable debug level output to `--log` or `--console` output
- Moved the log output (`--log` flag) to `.specstory/debug/debug.log` file
- Improved the output of `specstory sync` to show the progress of parsing JSONL files and syncing markdown files


## v0.6.0 2025-07-17

### ⚙️ Improvements

- Support for the new "Native binary installation" of Claude Code (`curl -fsSL claude.ai/install.sh | bash`) which results in a `~/.local/bin/claude` binary

### 🔧 CLI Configuration & Commands

- New `--output-dir` flag for the `sync` and `run` commands to specify the output directory for the markdown files and logs, [issue #86](https://github.com/specstoryai/getspecstory/issues/86)
- Added `--resume <session-id>` flag to the `run` command to resume a specific session by ID

### 🐛 Bug Fixes

- Fixed an issue where sometimes the `run` command would result in duplicate markdown files with slightly offset filename timestamps for the interactive session


## v0.5.0 2025-07-14

### ✏️ Markdown Enhancements

- Include content from the agent `thinking` in the markdown output
- Improved markdown formatting for agent tool use for "MultiEdit"
- Indicate if tool use was successful or not in the markdown output
- Fix the `---` separator between user messages and agent messages

### ⚙️ Improvements

- No longer use a `.specstory/.history.json` file to track sessions

### 🔧 CLI Configuration & Commands

- More helpful output from `specstory check` when Claude Code installed and accessible
- Helpful output from `specstory check` when Claude Code cannot be run

### 📦 Distribution & Build

- Improved the version update check to include the new version number in the output

### 🐛 Bug Fixes

- `--version` flag was not working, only the `version` command was working
- Fixed duplicate output of error messages


## v0.4.0 2025-07-09

### ✏️ Markdown Enhancements

- Improved markdown formatting for agent tools use for "Bash", "Write", "Read" and "Grep"
- Change attribution of chats from Claude Code to "Agent" rather than "Assistant"
- Include the model and model version in the "Agent" attribution
- Don't include the `isMeta`/`true` user messages "Caveat: The messages below were generated by the user.." in the markdown file
- Good markdown formatting for `/` commands entered by the user in Claude Code
- Better markdown file naming by skipping `isMeta` and `/` commands from the user message for naming the filename
- Don't include the `<system-reminder>...</system-reminder>` about malicious content in the generated markdown on "Read" tool results

### 🔧 CLI Configuration & Commands

- Moved from a flag based CLI to one based on commands
  - Commands for: `run`, `sync`, `check`, `help`, `version`
  - Flags for: `--log`, `--verbose`, `--silent`, `--no-version-check`, `--no-usage-analytics`
- Command specific help, e.g. `specstory help sync`
- Fully styled help via [Fang](https://github.com/charmbracelet/fang)
- Improved help text and example usage

### 🐛 Bug Fixes

- Remove the proactive check for Claude Code in the PATH, as this no longer works with Anthropic's self-managed install approach (`~/.claude/local/claude` with a `claude` alias)
- Instead of defaulting to `claude` when no Claude Code Command (`-c`) is provided, first check for the presence of `~/.claude/local/claude` and use that as the default if present, to work with Anthropic's self-managed install approach
- If `~` is used in the Claude Code Command (`-c`) it was being treated literally, rather than expanded


## v0.3.0 2025-07-03

### ✏️ Markdown Enhancements

- Generate markdown files with formatted todos including priority indicators (🔥/🌡️/❄️) and completion status (`[ ]`, `[⚡]`, `[X]`) for the `TodoWrite` tool

### ⚙️ Improvements

- Added progress and summary output to runs of the `-s` sync markdown command
- Add result output to runs of the `-u` single session command

### 🔧 CLI Configuration & Commands

- Added `--silent` mode to suppress output during single session (`-u`) or sync (`-s`)

### 🐛 Bug Fixes

- Flag validation - Using `--silent` and `-v` flags together returns an error


## v0.2.0 2025-07-01

### ✏️ Markdown Enhancements

- Now when the user message to Claude Code consists of just an image, or includes one or more images, `specstory` will include this fact in the generated markdown file.
- Now when Claude Code breaks up user messages into multiple parts, `specstory` includes all the parts in the generated markdown file, not just the first part.

### 🐛 Bug Fixes

- Fixed an issue where `specstory` would not find the Claude Code `~/.claude/projects` directory for the project if the project path contained the `_` character.
- Fixed an issue where running with the `-u` flag when there was no `.specstory/history` directory would cause `specstory` to exit with an error


## v0.1.0 2025-06-26

### ⚙️ Improvements

- Deterministic filenames - Implemented deterministic filenames for consistent builds

### 📦 Distribution & Build

- Automatic version checking - Check for newer versions of `specstory` and output a message if available
- Version check bypass - Use `--no-version-check` to disable version checking for current run

### 🔧 CLI Configuration & Commands

- Installation verification - Added `--check-install` command for system validation
- Logging control - New `--log` flag for enhanced debugging capabilities
- Flag validation - Using `-s` and `-u` flags together now properly returns an error
- Analytics control - Use `--no-usage-analytics` to disable analytics for current run
- Version check bypass - Use `--no-version-check` to disable version checking for current run

### 📊 Analytics

- Analytics control - Use `--no-usage-analytics` to disable analytics for current run
- Session tracking - Enhanced analytics integration with configurable opt-out options

### 🐛 Bug Fixes

- Sidechain stability - Fixed hanging issues in sidechain operations
- Exception handling - Resolved exception errors in sidechain processing
- Duplicate prevention - CLI no longer writes duplicate files
- Major stability fix - Resolved critical stability issue (the big fix)



## v0.0.3 2025-06-20

### 📦 Distribution & Build

- Version updates - Update pinned CLI version

### 📊 Analytics

- Shared analytics ID - CLI now sync analytics IDs (macOS only)
- PostHog tracking - Added basic PostHog tracking of activated sessions when CLI runs in interactive mode



## v0.0.2 2025-06-20

### ✏️ Markdown Enhancements

- Tool argument display - Show grep tool arguments in markdown output
- Tool result messages - Tool outputs now properly display as assistant responses

### ⚙️ Improvements

- Better error handling - No longer checks if CLI path exists, just tries to run and shows errors if they occur

### 📦 Distribution & Installation

- Homebrew support - Fixed Homebrew setup and artifact URLs for easier installation
- Dual archive format - CLI now distributed as both tar.gz and zip archives
- Build improvements - Added ID to archives for better build tracking

### 🔧 CLI Configuration & Commands

- Verbose flag - Added `-v` verbose flag to show informational logging only when needed
- Updated flags - Improved CLI flag handling and configuration
