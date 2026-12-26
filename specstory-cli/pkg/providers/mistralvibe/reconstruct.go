package mistralvibe

import (
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// Compile-time assertion that Provider satisfies the full spi.Provider contract.
var _ spi.Provider = (*Provider)(nil)

// ReconstructSession is unsupported for Mistral Vibe. The native session store
// is a hash-chained recovery journal (journal/*.jsonl with per-record
// sha256 chaining) plus generation checkpoints under generations/ — not a
// plaintext transcript that can be synthesized from neutral SessionData. A
// resumable reconstruction would have to reproduce Vibe's journal hash chain
// and projection checkpoints, so the text-serializer approach the other
// providers use cannot produce a session `vibe --resume` will actually load.
// Until such a serializer exists, this provider carries the interface method
// but declines to reconstruct.
func (p *Provider) ReconstructSession(data *schema.SessionData, opts spi.ReconstructOptions) (*spi.ReconstructedSession, error) {
	return nil, spi.ErrReconstructionUnsupported
}

// NativeSessionPath is unsupported for the same reason as ReconstructSession:
// there is no plaintext session file this provider can write that `vibe` would
// resume from, so there is no native path to resolve.
func (p *Provider) NativeSessionPath(projectPath string, filename string) (string, error) {
	return "", spi.ErrReconstructionUnsupported
}

// SupportsReconstruction reports false: see ReconstructSession above — no
// serializer exists that produces a session `vibe` would actually resume, so
// this provider must never be offered as a cross-agent or cloud resume target.
func (p *Provider) SupportsReconstruction() bool {
	return false
}
