package mistralvibe

import (
	"encoding/json"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// writeDebugRaw exports all accepted journal records. The CLI owns
// session-data.json; exporting here must never reopen a changing session.
func writeDebugRaw(sessionID string, records []json.RawMessage) error {
	return spi.WriteDebugRecords(spi.GetDebugDir(sessionID), records)
}
