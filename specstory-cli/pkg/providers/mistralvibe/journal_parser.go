package mistralvibe

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// maxRecordLineSize is the per-record cap, shared with every other provider.
var maxRecordLineSize = spi.MaxRecordLineSize

// maxStoreFormatMinor is the newest `store_format_minor` this reader knows, as
// written by vibe 3.2.8 and 3.2.9. Vibe raises it only for a change an older
// reader must not attempt: 11 is compressed chunks, 12 a single-log layout.
const maxStoreFormatMinor = 10

// checkpointReadAttempts bounds how often a session is re-read when Vibe
// publishes a new checkpoint (and deletes superseded files) mid-read.
const checkpointReadAttempts = 3

// Journal record types, from the store definition shipped with vibe 3.2.8.
const (
	recCommandReserved           = "command_reserved"
	recCoreInput                 = "core_input"
	recActionIntent              = "action_intent"
	recActionResult              = "action_result"
	recProjectionDelta           = "projection_delta"
	recSessionRelocated          = "session_relocated"
	recCallbackRegistered        = "callback_registered"
	recCallbackResolved          = "callback_resolved"
	recReceiptSucceeded          = "receipt_succeeded"
	recReceiptFailed             = "receipt_failed"
	recProcessDispatched         = "process_operation_dispatched"
	recProcessStateChanged       = "process_state_changed"
	recProcessNotificationQueued = "process_notification_submitted"
)

// Projection delta ops.
const (
	opAppendEntry       = "append_entry"
	opReplaceEntry      = "replace_entry"
	opRemoveEntry       = "remove_entry"
	opSetHistoryEntries = "set_history_entries"
	opSetEnvelope       = "set_envelope"
)

// Projection entry types.
const (
	entryMessage     = "message"
	entryReasoning   = "reasoning"
	entryEffect      = "effect"
	entryAgentResult = "agent_result"
	entryCheckpoint  = "checkpoint"
	entryNotice      = "notice"
	entryCallback    = "callback"
)

// Message roles.
const (
	roleUser      = "user"
	roleAssistant = "assistant"
)

// journalRecord is the envelope every journal line shares.
type journalRecord struct {
	Type     string          `json:"type"`
	Sequence int64           `json:"sequence"`
	Payload  json.RawMessage `json:"payload"`
}

// projectionDelta is the payload of a projection_delta record.
type projectionDelta struct {
	Delta []deltaOp `json:"delta"`
}

// deltaOp is one operation in a projection_delta payload.
type deltaOp struct {
	Op      string            `json:"op"`
	ID      string            `json:"id"`      // replace_entry, remove_entry
	Entry   json.RawMessage   `json:"entry"`   // append_entry, replace_entry
	Entries []json.RawMessage `json:"entries"` // set_history_entries
}

// projectionEntry is the union envelope of a projected conversation entry.
// Fields irrelevant to a given entry type are simply absent.
type projectionEntry struct {
	ID               string        `json:"id"`
	Type             string        `json:"type"`
	Role             string        `json:"role,omitempty"` // message entries
	Content          []contentPart `json:"content,omitempty"`
	Text             string        `json:"text,omitempty"` // reasoning entries
	TurnID           string        `json:"turnId"`
	InputEntryID     string        `json:"inputEntryId"`
	ToolCallID       string        `json:"toolCallId,omitempty"` // effect entries
	Title            string        `json:"title,omitempty"`
	Detail           *effectDetail `json:"detail,omitempty"`    // effect entries
	State            *effectState  `json:"state,omitempty"`     // effect entries
	AgentPath        string        `json:"agentPath,omitempty"` // agent_result entries
	Outcome          any           `json:"outcome,omitempty"`   // a string on agent_result, an object elsewhere
	Message          string        `json:"message,omitempty"`   // agent_result entries
	Output           string        `json:"output,omitempty"`    // agent_result entries
	GenerationStatus string        `json:"generationStatus"`
	CreatedAt        int64         `json:"createdAt"`
	UpdatedAt        int64         `json:"updatedAt"`
}

// contentPart is one element of a message entry's content array.
type contentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// effectDetail describes a tool-call (effect) entry's static detail.
type effectDetail struct {
	Kind      string                 `json:"kind"`
	ToolName  string                 `json:"toolName"`
	Input     map[string]interface{} `json:"input"`
	AgentName string                 `json:"agentName"` // agents.spawn
}

// effectState carries a tool-call entry's evolving state. On completion it
// holds the output payload.
type effectState struct {
	Status     string `json:"status"`
	OutputText string `json:"outputText"`
	Output     any    `json:"output"` // an object for every observed tool; Vibe allows any JSON
	Reason     string `json:"reason"` // cancelled and skipped calls
	Error      *struct {
		Message string `json:"message"`
	} `json:"error"` // failed calls
}

// actionResultPayload is the payload of an action_result record.
type actionResultPayload struct {
	ActionID string `json:"action_id"`
	Result   struct {
		Result struct {
			FinishReason string       `json:"finish_reason"`
			Usage        *actionUsage `json:"usage"`
			Parts        []struct {
				Type string `json:"type"`
				ID   string `json:"id"` // tool_call parts: the call id effects record
			} `json:"parts"`
		} `json:"result"`
		Type string `json:"type"`
	} `json:"result"`
}

// actionUsage is the token-usage shape on an action_result record.
type actionUsage struct {
	InputTokens       int64 `json:"input_tokens"`
	OutputTokens      int64 `json:"output_tokens"`
	CachedInputTokens int64 `json:"cached_input_tokens"`
	CacheWriteTokens  int64 `json:"cache_write_tokens"`
	ReasoningTokens   int64 `json:"reasoning_tokens"`
	TotalTokens       int64 `json:"total_tokens"`
}

// currentPointer is the content of the session's CURRENT file, naming the
// active generation.
type currentPointer struct {
	Generation       string `json:"generation"`
	SnapshotSequence int64  `json:"snapshot_sequence"`
	StoreFormatMinor int    `json:"store_format_minor"`
	Layout           string `json:"layout"`
}

// generationManifest is the subset of a generation's manifest.json the reader
// needs: the projection-state chunk list and the journal replay start.
type generationManifest struct {
	ProjectionState struct {
		Chunks []string `json:"chunks"`
	} `json:"projection_state"`
	RecoveryJournalSegment struct {
		FirstSequence int64 `json:"first_sequence"`
	} `json:"recovery_journal_segment"`
	SnapshotSequence int64 `json:"snapshot_sequence"`
}

// sessionSnapshot keeps the replayed projection entries and the native records
// they came from together, so normalized data, raw uploads, and debug exports
// describe the same read.
type sessionSnapshot struct {
	meta    *sessionMeta
	entries []*projectionEntry      // final state of each entry, in native history order
	usage   map[string]*actionUsage // actionID -> usage from action_result records
	// callAction maps a model tool-call id to the action that issued it, so an
	// action that produced only tool calls still has a message to carry its usage.
	callAction map[string]string
	records    []json.RawMessage // checkpoint entries, then every retained journal record
}

// readJournal reads a session directory's full conversation state. Vibe
// compacts older journal records into checkpoint chunks referenced by the
// active generation's manifest; the durable conversation is the checkpoint
// entries plus a replay of the journal records written after the checkpoint.
//
// Vibe deletes superseded generations, chunks, and journal files when it
// publishes a new checkpoint. A read that overlaps a publication would mix two
// states, so it is repeated until CURRENT is the same before and after. Damage
// that survives the retries is an error: a shortened conversation would
// overwrite good markdown.
func readJournal(sessionDir string, meta *sessionMeta) (*sessionSnapshot, error) {
	var lastErr error
	for range checkpointReadAttempts {
		before, err := readCurrent(sessionDir)
		if err != nil {
			return nil, err
		}
		snapshot, readErr := readSnapshot(sessionDir, meta, before)
		after, err := readCurrent(sessionDir)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(before, after) {
			return snapshot, readErr
		}
		lastErr = readErr
	}
	return nil, errors.Join(fmt.Errorf("vibe: %s kept changing while it was read", sessionDir), lastErr)
}

// readCurrent returns the raw CURRENT file, or nil for a session that has never
// been checkpointed.
func readCurrent(sessionDir string) ([]byte, error) {
	path := filepath.Join(sessionDir, "CURRENT")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("vibe: reading %s: %w", path, err)
	}
	return data, nil
}

// readSnapshot makes one pass over the checkpoint named by current and the
// journal files.
func readSnapshot(sessionDir string, meta *sessionMeta, current []byte) (*sessionSnapshot, error) {
	snapshot := &sessionSnapshot{
		meta:       meta,
		usage:      make(map[string]*actionUsage),
		callAction: make(map[string]string),
	}

	var firstSequence int64 // 0 replays everything: there is no checkpoint
	if current != nil {
		var err error
		if firstSequence, err = snapshot.loadCheckpoint(sessionDir, current); err != nil {
			return nil, err
		}
	}

	files, err := journalFiles(sessionDir)
	if err != nil {
		return nil, err
	}
	for _, path := range files {
		if err := readJournalFile(path, func(raw []byte, lineNumber int) error {
			line := bytes.TrimSpace(raw)
			var rec journalRecord
			if jErr := json.Unmarshal(line, &rec); jErr != nil {
				slog.Warn("vibe: skipping corrupted JSONL line", "file", path, "lineNumber", lineNumber, "error", jErr)
				return nil
			}
			snapshot.records = append(snapshot.records, json.RawMessage(line))
			// Usage is recorded only in the journal, so it is taken from every
			// retained record, including ones the checkpoint already covers.
			if rec.Type == recActionResult {
				snapshot.applyActionResult(rec.Payload, path, lineNumber)
			}
			// The checkpoint already holds the history these records produced.
			if rec.Sequence < firstSequence {
				return nil
			}
			switch rec.Type {
			case recProjectionDelta, recSessionRelocated:
				// session_relocated moves the session to another directory and
				// carries history operations alongside the new metadata.
				snapshot.applyProjectionDelta(rec.Payload, path, lineNumber)
			case recActionResult:
				// Handled above.
			case recCommandReserved, recCoreInput, recActionIntent, recCallbackRegistered, recCallbackResolved,
				recReceiptSucceeded, recReceiptFailed, recProcessDispatched, recProcessStateChanged, recProcessNotificationQueued:
				// Harness bookkeeping. Anything the user saw also arrives as a
				// projection operation, so these stay in RawData only.
			default:
				slog.Warn("vibe: unknown journal record type", "type", rec.Type, "file", path, "lineNumber", lineNumber)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return snapshot, nil
}

// isPlainName reports whether name is a single path element. Checkpoint files are
// named by values inside the session, which must not lead out of its directory.
func isPlainName(name string) bool {
	return name != "." && name != ".." && !strings.ContainsAny(name, `/\:`) && filepath.Base(name) == name
}

// loadCheckpoint reads the active generation's history chunks into the snapshot
// and returns the journal sequence number to replay from.
func (snapshot *sessionSnapshot) loadCheckpoint(sessionDir string, currentData []byte) (int64, error) {
	var current currentPointer
	if err := json.Unmarshal(currentData, &current); err != nil {
		return 0, fmt.Errorf("vibe: parsing CURRENT in %s: %w", sessionDir, err)
	}
	if current.Layout != "" || current.Generation == "" {
		return 0, fmt.Errorf("vibe: unsupported session store layout %q (format minor %d) in %s",
			current.Layout, current.StoreFormatMinor, sessionDir)
	}
	if current.StoreFormatMinor > maxStoreFormatMinor {
		slog.Warn("vibe: session uses a newer store format than this version supports",
			"path", sessionDir, "storeFormatMinor", current.StoreFormatMinor, "supported", maxStoreFormatMinor)
	}

	if !isPlainName(current.Generation) {
		return 0, fmt.Errorf("vibe: invalid generation name %q in %s", current.Generation, sessionDir)
	}
	manifestPath := filepath.Join(sessionDir, "generations", current.Generation, "manifest.json")
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		return 0, fmt.Errorf("vibe: reading checkpoint manifest: %w", err)
	}
	var manifest generationManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return 0, fmt.Errorf("vibe: parsing %s: %w", manifestPath, err)
	}

	for _, chunkHash := range manifest.ProjectionState.Chunks {
		if !isPlainName(chunkHash) {
			return 0, fmt.Errorf("vibe: invalid chunk name %q in %s", chunkHash, manifestPath)
		}
		chunkPath := filepath.Join(sessionDir, "chunks", chunkHash+".json")
		chunkData, err := os.ReadFile(chunkPath)
		if err != nil {
			return 0, fmt.Errorf("vibe: reading history chunk: %w", err)
		}
		var entries []json.RawMessage
		if err := json.Unmarshal(chunkData, &entries); err != nil {
			return 0, fmt.Errorf("vibe: parsing %s: %w", chunkPath, err)
		}
		for i, raw := range entries {
			if snapshot.putEntry(raw, chunkPath, i+1) {
				snapshot.records = append(snapshot.records, raw)
			}
		}
	}

	if manifest.RecoveryJournalSegment.FirstSequence > 0 {
		return manifest.RecoveryJournalSegment.FirstSequence, nil
	}
	return manifest.SnapshotSequence + 1, nil
}

// putEntry replaces the entry with the same id in place, or appends a new one,
// and reports whether the entry was usable. Vibe can append an identical user
// message twice; replacing by id renders it once.
func (snapshot *sessionSnapshot) putEntry(raw json.RawMessage, path string, position int) bool {
	var entry projectionEntry
	if err := json.Unmarshal(raw, &entry); err != nil || entry.ID == "" || entry.Type == "" {
		slog.Warn("vibe: skipping corrupted history entry", "file", path, "position", position, "error", err)
		return false
	}
	// Searching from the end is cheap in practice: updates target recent entries.
	for i := len(snapshot.entries) - 1; i >= 0; i-- {
		if snapshot.entries[i].ID == entry.ID {
			snapshot.entries[i] = &entry
			return true
		}
	}
	snapshot.entries = append(snapshot.entries, &entry)
	return true
}

// readJournalFile reads one journal file line by line, invoking visit for each
// non-empty line.
func readJournalFile(path string, visit func(line []byte, lineNumber int) error) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("vibe: opening journal %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	reader := bufio.NewReader(f)
	for lineNum := 1; ; lineNum++ {
		line, oversized, readErr := spi.ReadRecordLine(reader, maxRecordLineSize)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("vibe: reading line %d of %s: %w", lineNum, path, readErr)
		}
		if oversized {
			slog.Warn("vibe: skipping oversized journal line",
				"lineNumber", lineNum, "limit", maxRecordLineSize, "file", path)
		} else if trimmed := strings.TrimSpace(string(line)); trimmed != "" {
			if vErr := visit(line, lineNum); vErr != nil {
				return vErr
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
	}
}

// applyProjectionDelta replays one record's history operations into the
// snapshot, reproducing the history Vibe itself would restore.
func (snapshot *sessionSnapshot) applyProjectionDelta(payload json.RawMessage, path string, lineNumber int) {
	var pd projectionDelta
	if err := json.Unmarshal(payload, &pd); err != nil {
		slog.Warn("vibe: skipping corrupted history operations", "file", path, "lineNumber", lineNumber, "error", err)
		return
	}
	for _, op := range pd.Delta {
		switch op.Op {
		case opAppendEntry, opReplaceEntry:
			snapshot.putEntry(op.Entry, path, lineNumber)
		case opRemoveEntry:
			// Vibe drops still-open tool calls when a turn ends, and rewound turns.
			snapshot.entries = slices.DeleteFunc(snapshot.entries, func(e *projectionEntry) bool { return e.ID == op.ID })
		case opSetHistoryEntries:
			snapshot.entries = nil
			for _, raw := range op.Entries {
				snapshot.putEntry(raw, path, lineNumber)
			}
		case opSetEnvelope:
			// Session-state envelope update; not conversation content.
		default:
			slog.Warn("vibe: unknown history operation", "op", op.Op, "file", path, "lineNumber", lineNumber)
		}
	}
}

// applyActionResult records an LLM call's token usage and which tool calls it
// issued.
func (snapshot *sessionSnapshot) applyActionResult(payload json.RawMessage, path string, lineNumber int) {
	var ar actionResultPayload
	if err := json.Unmarshal(payload, &ar); err != nil {
		slog.Warn("vibe: skipping corrupted action_result", "file", path, "lineNumber", lineNumber, "error", err)
		return
	}
	if ar.ActionID == "" || ar.Result.Result.Usage == nil {
		return
	}
	snapshot.usage[ar.ActionID] = ar.Result.Result.Usage
	for _, part := range ar.Result.Result.Parts {
		if part.Type == "tool_call" && part.ID != "" {
			snapshot.callAction[part.ID] = ar.ActionID
		}
	}
}
