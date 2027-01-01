package mistralvibe

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/specstoryai/getspecstory/specstory-cli/internal/testutil"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

const fixtureSessionID = "11111111-2222-3333-4444-555555555555"

// The debug export honors the flag: off creates no files, on writes numbered
// per-record files under the session's debug directory.
func TestDebugRaw_HonorsFlag(t *testing.T) {
	dir := fixtureSessionDir(t)

	t.Run("flag off creates no files", func(t *testing.T) {
		testutil.IsolateDebugDir(t)
		if _, err := parseToAgentSession(dir, "/home/user/project", false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(spi.GetDebugDir(fixtureSessionID)); !os.IsNotExist(err) {
			t.Errorf("debug dir exists with the flag off: %v", err)
		}
	})

	t.Run("flag on writes numbered records", func(t *testing.T) {
		testutil.IsolateDebugDir(t)
		if _, err := parseToAgentSession(dir, "/home/user/project", true); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(spi.GetDebugDir(fixtureSessionID))
		if err != nil {
			t.Fatalf("debug dir not written: %v", err)
		}
		var numbered int
		for _, e := range entries {
			if filepath.Ext(e.Name()) == ".json" && e.Name() != "session-data.json" {
				numbered++
			}
		}
		if numbered == 0 {
			t.Error("no numbered record files written")
		}
	})
}

// Refreshing the export removes records that no longer exist and preserves
// CLI-owned files: export three records, then two, and the old 3.json must go.
func TestWriteDebugRaw_RefreshRemovesStale(t *testing.T) {
	testutil.IsolateDebugDir(t)
	debugDir := spi.GetDebugDir(fixtureSessionID)

	three := []json.RawMessage{
		json.RawMessage(`{"seq":1}`),
		json.RawMessage(`{"seq":2}`),
		json.RawMessage(`{"seq":3}`),
	}
	if err := writeDebugRaw(fixtureSessionID, three); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1.json", "2.json", "3.json"} {
		if _, err := os.Stat(filepath.Join(debugDir, n)); err != nil {
			t.Fatalf("expected %s after first export: %v", n, err)
		}
	}

	two := []json.RawMessage{
		json.RawMessage(`{"seq":1}`),
		json.RawMessage(`{"seq":2}`),
	}
	testutil.AssertDebugRefresh(t, debugDir,
		[]string{"3.json"},
		[]string{"session-data.json"},
		func() {
			if err := writeDebugRaw(fixtureSessionID, two); err != nil {
				t.Fatal(err)
			}
		})
}
