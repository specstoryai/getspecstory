# Mistral Vibe CLI session format

The supported baseline is **`vibe 3.2.8`**, verified on Linux x86_64. Record types, history operations, and tool names were checked against the Python source shipped with 3.2.8. Live 3.2.10 sessions, which use the same store format (minor 10), were also checked, and the tool names now come from the 3.2.10 source. The provider ID is `vibe`. The CLI version is not recorded inside the session store, so normalized `ProviderInfo.Version` is `unknown`; the model is recorded in `meta.json` under `config.active_model`.

## Native store and write lifecycle

Vibe uses `$VIBE_HOME`, defaulting to `~/.vibe`. Sessions live under:

```text
$VIBE_HOME/logs/session/unified/<session-uuid>/
    meta.json                  # session metadata (cwd, title, timestamps, model, token usage)
    CURRENT                    # names the active generation and snapshot sequence
    listing-summary.json       # lightweight summary used by the native session picker
    history-index/             # native history lookup data; not read
    tool-results/              # full copies of very large tool results; not read (see below)
    chunks/
        <sha256>.json          # checkpoint chunks: JSON arrays of materialized projection entries
    journal/
        0000000000000001.jsonl # append-only recovery journal (rotates to higher sequence numbers)
        0000000000000611.jsonl
        ...
    generations/
        <generation>/
            manifest.json      # chunk list + journal replay start sequence
            checkpoint.json
            projection-state.json
            runtime-state.json
```

Sessions are stored **flat by session UUID** — there is no per-project directory encoding. Project scoping therefore reads each session's `meta.json` and matches `environment.working_directory` (falling back to `origin_directory`) against the requested project path, as recorded. The requested path is tried both canonicalized and as given, so a project reached through a symlink still matches.

### Subagent sessions

A subagent's conversation is stored beside the others in a `child-<id>/` directory without a `meta.json`. The provider does not export it. The parent session shows the `agents.spawn` call and, as `agent_result` entries, how each of the subagent's turns ended.

### Context compaction

Compacting the context replaces what the model sees, not the stored history. The earlier entries stay, followed by a `checkpoint` entry, so the whole conversation is still exported.

### Checkpoint and journal replay

Vibe compacts older journal records into **checkpoint chunks** as a session grows. The durable conversation is read in two parts:

1. **Checkpoint entries**: The `CURRENT` file names the active generation. That generation's `manifest.json` lists `projection_state.chunks` — hash-named files under `chunks/`, each a JSON array of materialized projection entries (messages, reasoning, effects). If an id appears again, the later entry replaces the earlier one. The manifest's `snapshot_sequence` is the journal sequence the checkpoint covers.
2. **Journal replay**: The manifest's `recovery_journal_segment.first_sequence` is the sequence to replay from. Journal records with `sequence >= first_sequence` are replayed on top of the checkpoint entries via their history operations.

A session that has never been checkpointed has no `CURRENT` file; all journal files are replayed from the start. The `generations/` checkpoints and `chunks/` are the durable conversation record — the journal alone is only the recent tail. Vibe normally writes a checkpoint at the end of a turn, so a finished session usually has an **empty** newest journal file.

Publishing a checkpoint deletes superseded generations, chunks, and journal files. The provider therefore reads `CURRENT` before and after each pass and starts over if it changed. A referenced file that is still missing or invalid is an error, not a shorter session.

`CURRENT` records `store_format_minor`, which is `10` for 3.2.8 and 3.2.9. Vibe's source can already read `11` (compressed chunks) and `12` (a single-log layout, marked by `layout` in `CURRENT`) without writing them. The provider warns above `10` and refuses an unknown `layout`.

### Raw data and debug export

`RawData` is JSONL: the checkpoint's history entries, then every journal record still on disk, each exactly as Vibe wrote it. `meta.json` is left out because it names the local user. `--debug-raw` writes `meta.json` as `1.json`, followed by the same records.

## Journal record types

Each journal line is a JSON object with `type`, `sequence`, `record_sha256`, `previous_record_sha256`, and a `payload`. The record types that matter for conversation reconstruction:

| Type | Interpretation |
|---|---|
| `command_reserved` | A user turn was accepted. `payload.params.message` holds the user content parts. |
| `core_input` | LLM input checkpoint (system prompt, capabilities, tool catalog). Large; not conversation. |
| `action_intent` | An LLM call was requested. |
| `action_result` | An LLM call completed. `payload.result.result.parts` holds `reasoning`/`text`/`tool_call` parts; `payload.result.result.usage` holds token counts. |
| `projection_delta` | UI projection update. `payload.delta` is an array of history operations that materialize the conversation entries. **This is the primary conversation source.** |
| `session_relocated` | The session moved to another directory. Carries new metadata and a `payload.delta` like the one above. |
| `callback_registered` / `callback_resolved` | Approval workflow state. Not conversation. |
| `receipt_succeeded` / `receipt_failed` | Outcome of a client command, one per turn. Not conversation. |
| `process_operation_dispatched` / `process_state_changed` / `process_notification_submitted` | Background process bookkeeping. Not conversation. |

Vibe's source also defines `projection_advanced`, a full state snapshot. It has not been observed and is reported as an unknown record.

### Projection delta entries

Replaying `projection_delta` ops yields the entry types below, each with `id`, `type`, `turnId`, `createdAt`, `updatedAt`, and `generationStatus`:

| Entry type | Content |
|---|---|
| `message` (role `user`) | `content`: array of `{type:"text", text:…}`. `source:"turn_start"`. Starts a new turn. |
| `message` (role `assistant`) | `content`: array of `{type:"text", text:…}`. `source:"harness"`. |
| `reasoning` | `text`: the model's reasoning/thinking text. |
| `effect` | A tool call. `detail.toolName` (e.g. `file_system.bash`), `detail.input` (arguments object), `toolCallId`, and `state` (`status:` `running`→`completed`, `output` with the result payload). |
| `agent_result` | How a subagent's turn ended: `agentPath`, `outcome`, `message`, `output`. Rendered as text. |
| `checkpoint` | A status line, such as "Context compacted" or "Conversation rewound". Kept in RawData only. |
| `notice` / `callback` | Hook, goal, and approval status. Kept in RawData only. |

`append_entry` adds a new entry; `replace_entry` replaces the entry with the same `id` (used when an `effect` transitions from `running` to `completed` and gains its `state.output`); `remove_entry` drops one, for example a tool call still open when its turn ended; `set_history_entries` replaces the whole history; `set_envelope` updates session state and carries no conversation. The final state of each entry is what the last op for that id left behind.

All entries in one turn share the same `turnId`. A new user message starts a new `turnId`, and entries keep the order of Vibe's own history.

### Tool names

Vibe tool names are dot-qualified, e.g. `file_system.bash`, `file_system.read_file`, `file_system.write_file`, `file_system.edit`, `vibe.todo`. `testdata/tools.txt` lists them. The one name without a group is `search_tool_functions`, the runtime's own tool lookup; Vibe records how many tools it found but not the search text. The provider matches the full name, because MCP tools use the same `group.tool` form. There is no `grep` tool: the agent searches through the shell.

### Effect output shape

A completed `effect` entry's `state.output` is an object with `type` (`"success"`/`"failure"`), `content` (array), and `structured_content` (tool-specific result fields — e.g. for `file_system.read_file`: `content`, `path`, `offset`, `limit`, `total_lines`, `was_truncated`; for `file_system.bash`: `stdout`, `stderr`, `returncode`, `timed_out`, `was_truncated`). `state.outputText` carries a plain-text rendering when present.

`state.status` is one of `pending`, `running`, `blocked`, `completed`, `failed`, `cancelled`, or `skipped`. A failed call has its message in both `state.error.message` and `output.error.message`; cancelled and skipped calls carry a `reason`. Vibe's source calls `returncode` a deprecated alias of `exit_code`, so both are read.

`output._meta` holds approval details and, for edits, a full copy of the file before the change. It is kept in RawData and left out of normalized tool output.

Very large results are replaced by an excerpt that names a file under `tool-results/`. The excerpt is what gets rendered.

## Token usage

`action_result` records carry `payload.result.result.usage` with `input_tokens`, `output_tokens`, `cached_input_tokens`, `cache_write_tokens`, `reasoning_tokens`, and `total_tokens`. The `action_id` correlates with the assistant message and reasoning entry ids (which embed it: `assistant-<action_id>`, `reasoning-<action_id>-<n>`), and with tool calls through the `tool_call` part ids. Usage is attached to the first message an action produced, once, because statistics sum it.

Only the journal has per-call usage. Once Vibe deletes a journal file after a checkpoint, the messages it covered have no usage. `meta.json` keeps a session total, which cannot be assigned to individual messages.

## Session metadata (meta.json)

`meta.json` carries `session_id`, `start_time`/`end_time` (ISO 8601), `environment.working_directory`, `origin_directory`, `repository_root`, `title`, `config.active_model`, and aggregate `token_usage`. The provider uses `environment.working_directory` (then `origin_directory`) for project scoping and `config.active_model` for the session's model label.

## Native and cross-agent resume

`vibe --resume <session-uuid>` resumes a session by ID; `vibe --continue` resumes the most recent. Reconstruction of Vibe's journaled store from neutral SessionData is **not supported** by this provider (`SupportsReconstruction()` returns false): writing the native store means producing a hash-chained journal and its checkpoints, which is not implemented. Vibe can import older `meta.json` + `messages.jsonl` sessions on resume, which may offer a simpler route; that is untested. `ReconstructSession` and `NativeSessionPath` return `spi.ErrReconstructionUnsupported`.
