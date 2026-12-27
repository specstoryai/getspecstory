package mistralvibe

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// maxRecordLineSize is the per-record cap, shared with every other provider.
var maxRecordLineSize = spi.MaxRecordLineSize

// Journal record types.
const (
	recCommandReserved    = "command_reserved"
	recCoreInput          = "core_input"
	recActionIntent       = "action_intent"
	recActionResult       = "action_result"
	recProjectionDelta    = "projection_delta"
	recCallbackRegistered = "callback_registered"
	recCallbackResolved   = "callback_resolved"
)

// Projection delta ops.
const (
	opAppendEntry  = "append_entry"
	opReplaceEntry = "replace_entry"
	opSetEnvelope  = "set_envelope"
)

// Projection entry types.
const (
	entryMessage   = "message"
	entryReasoning = "reasoning"
	entryEffect    = "effect"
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
	Op    string          `json:"op"`
	Entry json.RawMessage `json:"entry"`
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
	Detail           *effectDetail `json:"detail,omitempty"` // effect entries
	State            *effectState  `json:"state,omitempty"`  // effect entries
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
	Kind     string                 `json:"kind"`
	ToolName string                 `json:"toolName"`
	Input    map[string]interface{} `json:"input"`
}

// effectState carries a tool-call entry's evolving state. On completion it
// holds the output payload.
type effectState struct {
	Status     string                 `json:"status"`
	OutputText string                 `json:"outputText"`
	Output     map[string]interface{} `json:"output"`
}

// actionResultPayload is the payload of an action_result record.
type actionResultPayload struct {
	ActionID string `json:"action_id"`
	Result   struct {
		Result struct {
			FinishReason string       `json:"finish_reason"`
			Usage        *actionUsage `json:"usage"`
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

// sessionSnapshot keeps the replayed projection entries and the raw journal
// records together so normalized data, raw uploads, and debug exports describe
// the same read.
type sessionSnapshot struct {
	meta    *sessionMeta
	entries []*projectionEntry      // final state of each entry, in first-appearance order
	usage   map[string]*actionUsage // actionID -> usage from action_result records
	records []json.RawMessage       // original journal lines
}

// readJournal reads a session directory's full conversation state. Vibe
// compacts older journal records into checkpoint chunks referenced by the
// active generation's manifest; the durable conversation is the checkpoint
// entries plus a replay of the journal records written after the checkpoint.
// A session that has never been checkpointed has no CURRENT file and is read
// by replaying all journal files from the start.
func readJournal(sessionDir string, meta *sessionMeta) (*sessionSnapshot, error) {
	snapshot := &sessionSnapshot{
		meta:  meta,
		usage: make(map[string]*actionUsage),
	}
	entryIndex := make(map[string]int) // entry ID -> index in snapshot.entries

	// Load the checkpoint entries, if a generation checkpoint exists.
	firstSequence, err := loadCheckpointEntries(sessionDir, snapshot, entryIndex)
	if err != nil {
		return nil, err
	}

	// Replay the journal records written after the checkpoint.
	files, err := journalFiles(sessionDir)
	if err != nil {
		return nil, err
	}
	for _, path := range files {
		if err := readJournalFile(path, func(raw []byte, lineNumber int) error {
			line := strings.TrimSpace(string(raw))
			if line == "" {
				return nil
			}
			var rec journalRecord
			if jErr := json.Unmarshal([]byte(line), &rec); jErr != nil {
				slog.Warn("vibe: skipping corrupted journal line", "file", path, "lineNumber", lineNumber, "error", jErr)
				return nil
			}
			// Skip records already compacted into the checkpoint.
			if firstSequence > 0 && rec.Sequence < firstSequence {
				return nil
			}
			snapshot.records = append(snapshot.records, json.RawMessage(raw))
			switch rec.Type {
			case recProjectionDelta:
				applyProjectionDelta(snapshot, rec.Payload, entryIndex, path, lineNumber)
			case recActionResult:
				applyActionResult(snapshot, rec.Payload, path, lineNumber)
			case recCommandReserved, recCoreInput, recActionIntent, recCallbackRegistered, recCallbackResolved:
				// Observed harness records that carry no conversation content or
				// token usage for the normalized session. They stay in RawData but
				// are not rendered, so they are named here rather than falling
				// through to the unknown-kind log below.
			default:
				// Only a genuinely new record kind reaches here.
				slog.Warn("vibe: unknown journal record type", "type", rec.Type, "file", path, "lineNumber", lineNumber)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return snapshot, nil
}

// loadCheckpointEntries reads the active generation's projection-state chunks
// into the snapshot and returns the journal sequence number to replay from
// (0 when there is no checkpoint, meaning replay everything).
func loadCheckpointEntries(sessionDir string, snapshot *sessionSnapshot, entryIndex map[string]int) (int64, error) {
	currentPath := filepath.Join(sessionDir, "CURRENT")
	data, err := os.ReadFile(currentPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil // never checkpointed; replay all journal files
		}
		return 0, fmt.Errorf("vibe: reading %s: %w", currentPath, err)
	}
	var current currentPointer
	if err := json.Unmarshal(data, &current); err != nil {
		slog.Warn("vibe: skipping unparseable CURRENT file", "path", currentPath, "error", err)
		return 0, nil
	}
	if current.Generation == "" {
		return 0, nil
	}

	manifestPath := filepath.Join(sessionDir, "generations", current.Generation, "manifest.json")
	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil // generation directory already cleaned up
		}
		return 0, fmt.Errorf("vibe: reading %s: %w", manifestPath, err)
	}
	var manifest generationManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		slog.Warn("vibe: skipping unparseable generation manifest", "path", manifestPath, "error", err)
		return 0, nil
	}

	// Each projection-state chunk is a JSON array of materialized entries.
	// Chunks do not overlap: every entry appears in exactly one chunk.
	for _, chunkHash := range manifest.ProjectionState.Chunks {
		chunkPath := filepath.Join(sessionDir, "chunks", chunkHash+".json")
		chunkData, err := os.ReadFile(chunkPath)
		if err != nil {
			slog.Warn("vibe: skipping unreadable projection chunk", "path", chunkPath, "error", err)
			continue
		}
		var entries []projectionEntry
		if err := json.Unmarshal(chunkData, &entries); err != nil {
			slog.Warn("vibe: skipping unparseable projection chunk", "path", chunkPath, "error", err)
			continue
		}
		for i := range entries {
			e := entries[i]
			if e.ID == "" || e.Type == "" {
				continue
			}
			if idx, ok := entryIndex[e.ID]; ok {
				snapshot.entries[idx] = &e
			} else {
				entryIndex[e.ID] = len(snapshot.entries)
				e2 := e
				snapshot.entries = append(snapshot.entries, &e2)
			}
		}
	}

	// Replay journal records from the sequence after the checkpoint.
	if manifest.RecoveryJournalSegment.FirstSequence > 0 {
		return manifest.RecoveryJournalSegment.FirstSequence, nil
	}
	return manifest.SnapshotSequence + 1, nil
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

// applyProjectionDelta replays one projection_delta record's ops into the
// snapshot. append_entry adds a new entry; replace_entry replaces the entry
// with the same id (used when an effect gains its output on completion).
func applyProjectionDelta(snapshot *sessionSnapshot, payload json.RawMessage, entryIndex map[string]int, path string, lineNumber int) {
	var pd projectionDelta
	if err := json.Unmarshal(payload, &pd); err != nil {
		slog.Warn("vibe: skipping corrupted projection_delta", "file", path, "lineNumber", lineNumber, "error", err)
		return
	}
	for _, op := range pd.Delta {
		switch op.Op {
		case opAppendEntry, opReplaceEntry:
			if len(op.Entry) == 0 {
				continue
			}
			var entry projectionEntry
			if err := json.Unmarshal(op.Entry, &entry); err != nil {
				slog.Warn("vibe: skipping corrupted projection entry", "file", path, "lineNumber", lineNumber, "error", err)
				continue
			}
			if entry.ID == "" || entry.Type == "" {
				continue
			}
			if idx, ok := entryIndex[entry.ID]; ok {
				// Replace in place, preserving first-appearance order.
				snapshot.entries[idx] = &entry
			} else {
				entryIndex[entry.ID] = len(snapshot.entries)
				e := entry
				snapshot.entries = append(snapshot.entries, &e)
			}
		case opSetEnvelope:
			// Session-state envelope update; not conversation content.
		}
	}
}

// applyActionResult extracts token usage from an action_result record, keyed by
// action ID so it can be attached to the corresponding assistant message.
func applyActionResult(snapshot *sessionSnapshot, payload json.RawMessage, path string, lineNumber int) {
	var ar actionResultPayload
	if err := json.Unmarshal(payload, &ar); err != nil {
		slog.Warn("vibe: skipping corrupted action_result", "file", path, "lineNumber", lineNumber, "error", err)
		return
	}
	if ar.ActionID == "" || ar.Result.Result.Usage == nil {
		return
	}
	snapshot.usage[ar.ActionID] = ar.Result.Result.Usage
}

// orderedEntries returns the snapshot's entries sorted by creation time (then
// by first-appearance order for ties), which reconstructs the conversation
// order.
func (snapshot *sessionSnapshot) orderedEntries() []*projectionEntry {
	entries := make([]*projectionEntry, len(snapshot.entries))
	copy(entries, snapshot.entries)
	sortStableByCreatedAt(entries)
	return entries
}

// sortStableByCreatedAt stable-sorts entries by their createdAt timestamp.
func sortStableByCreatedAt(entries []*projectionEntry) {
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && entries[j-1].CreatedAt > entries[j].CreatedAt; j-- {
			entries[j-1], entries[j] = entries[j], entries[j-1]
		}
	}
}
