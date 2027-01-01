package mistralvibe

import (
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi/schema"
)

// ReconstructSession is not implemented for Mistral Vibe. Writing its native
// store means producing a hash-chained journal (journal/*.jsonl) and the
// checkpoints under generations/, which no serializer here does yet. Vibe can
// also import older meta.json + messages.jsonl sessions on resume; that may be a
// simpler route but is untested. See VIBE-FORMAT.md.
func (p *Provider) ReconstructSession(data *schema.SessionData, opts spi.ReconstructOptions) (*spi.ReconstructedSession, error) {
	return nil, spi.ErrReconstructionUnsupported
}

// NativeSessionPath is unsupported for the same reason as ReconstructSession:
// this provider writes no native session, so there is no path to resolve.
func (p *Provider) NativeSessionPath(projectPath string, filename string) (string, error) {
	return "", spi.ErrReconstructionUnsupported
}

// SupportsReconstruction reports false: see ReconstructSession above — no
// serializer exists that produces a session `vibe` would actually resume, so
// this provider must never be offered as a cross-agent or cloud resume target.
func (p *Provider) SupportsReconstruction() bool {
	return false
}
