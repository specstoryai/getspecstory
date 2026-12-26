# Mistral Vibe CLI session format

The supported baseline is **`vibe 3.2.8`**, verified on Linux x86_64. The provider ID is `vibe`. The CLI version is not recorded inside the session store, so normalized `ProviderInfo.Version` is `unknown`; the model is recorded in `meta.json` under `config.active_model`.

## Native store and write lifecycle

Vibe uses `$VIBE_HOME`, defaulting to `~/.vibe`. Sessions live under:

```text
$VIBE_HOME/logs/session/unified/<session-uuid>/
    meta.json                  # session metadata (cwd, title, timestamps, model, token usage)
    CURRENT                    # names the active generation and snapshot sequence
    listing-summary.json       # lightweight summary used by the native session picker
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

Sessions are stored **flat by session UUID** — there is no per-project directory encoding. Project scoping therefore reads each session's `meta.json` and matches `environment.working_directory` (falling back to `origin_directory`) against the requested project path, canonicalizing both sides so a symlinked path still matches.

### Checkpoint and journal replay

Vibe compacts older journal records into **checkpoint chunks** as a session grows. The durable conversation is read in two parts:

1. **Checkpoint entries**: The `CURRENT` file names the active generation. That generation's `manifest.json` lists `projection_state.chunks` — hash-named files under `chunks/`, each a JSON array of materialized projection entries (messages, reasoning, effects). Chunks do not overlap: every entry appears in exactly one chunk. The manifest's `snapshot_sequence` is the journal sequence the checkpoint covers.
2. **Journal replay**: The manifest's `recovery_journal_segment.first_sequence` is the sequence to replay from. Journal records with `sequence >= first_sequence` are replayed on top of the checkpoint entries via their `projection_delta` ops.

A session that has never been checkpointed has no `CURRENT` file; all journal files are replayed from the start. The `generations/` checkpoints and `chunks/` are the durable conversation record — the journal alone is only the recent tail.

## Journal record types

Each journal line is a JSON object with `type`, `sequence`, `record_sha256`, `previous_record_sha256`, and a `payload`. The record types that matter for conversation reconstruction:

| Type | Interpretation |
|---|---|
| `command_reserved` | A user turn was accepted. `payload.params.message` holds the user content parts. |
| `core_input` | LLM input checkpoint (system prompt, capabilities, tool catalog). Large; not conversation. |
| `action_intent` | An LLM call was requested. |
| `action_result` | An LLM call completed. `payload.result.result.parts` holds `reasoning`/`text`/`tool_call` parts; `payload.result.result.usage` holds token counts. |
| `projection_delta` | UI projection update. `payload.delta` is an array of ops (`append_entry`, `replace_entry`, `set_envelope`) that materialize the conversation entries. **This is the primary conversation source.** |
| `callback_registered` / `callback_resolved` | Approval workflow state. Not conversation. |

### Projection delta entries

Replaying `projection_delta` ops yields three entry types, each with `id`, `type`, `turnId`, `createdAt`, `updatedAt`, and `generationStatus`:

| Entry type | Content |
|---|---|
| `message` (role `user`) | `content`: array of `{type:"text", text:…}`. `source:"turn_start"`. Starts a new turn. |
| `message` (role `assistant`) | `content`: array of `{type:"text", text:…}`. `source:"harness"`. |
| `reasoning` | `text`: the model's reasoning/thinking text. |
| `effect` | A tool call. `detail.toolName` (e.g. `file_system.bash`), `detail.input` (arguments object), `toolCallId`, and `state` (`status:` `running`→`completed`, `output` with the result payload). |

`append_entry` adds a new entry; `replace_entry` replaces the entry with the same `id` (used when an `effect` transitions from `running` to `completed` and gains its `state.output`). The final state of each entry is what the last op for that id left behind.

All entries in one turn share the same `turnId`. A new user message starts a new `turnId`, so grouping entries by `turnId` and ordering by `createdAt` reconstructs the conversation.

### Tool names

Vibe tool names are dot-qualified, e.g. `file_system.bash`, `file_system.read_file`, `file_system.write_file`, `file_system.edit`, `file_system.grep`, `web_search.open_url`. The provider classifies them into the shared tool-type taxonomy by their suffix.

### Effect output shape

A completed `effect` entry's `state.output` is an object with `type` (`"success"`/`"error"`), `content` (array), and `structured_content` (tool-specific result fields — e.g. for `file_system.read_file`: `content`, `path`, `offset`, `limit`, `total_lines`, `was_truncated`; for `file_system.bash`: `stdout`, `stderr`, `exit_code`). `state.outputText` carries a plain-text rendering when present.

## Token usage

`action_result` records carry `payload.result.result.usage` with `input_tokens`, `output_tokens`, `cached_input_tokens`, `cache_write_tokens`, `reasoning_tokens`, and `total_tokens`. The `action_id` correlates with the assistant message and reasoning entry ids (which embed it: `assistant-<action_id>`, `reasoning-<action_id>-<n>`), allowing usage to be attached to the corresponding agent message.

## Session metadata (meta.json)

`meta.json` carries `session_id`, `start_time`/`end_time` (ISO 8601), `environment.working_directory`, `origin_directory`, `repository_root`, `title`, `config.active_model`, and aggregate `token_usage`. The provider uses `environment.working_directory` (then `origin_directory`) for project scoping and `config.active_model` for the session's model label.

## Native and cross-agent resume

`vibe --resume <session-uuid>` resumes a session by ID; `vibe --continue` resumes the most recent. Reconstruction of Vibe's journaled store from neutral SessionData is **not supported** by this provider (`SupportsReconstruction()` returns false): the native store is a hash-chained recovery journal plus generation checkpoints, not a plaintext transcript that can be synthesized. `ReconstructSession` and `NativeSessionPath` return `spi.ErrReconstructionUnsupported`.
