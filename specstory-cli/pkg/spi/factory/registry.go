// Package factory provides the provider registry and factory implementation.
// This package imports all concrete provider implementations and manages
// their registration, avoiding circular dependencies in the SPI layer.
package factory

import (
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/antigravitycli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/claudecode"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/codexcli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/copilotcli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/copilotide"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/cursorcli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/cursorcloud"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/cursoride"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/deepseektui"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/droidcli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/geminicli"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/grokbuild"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/mistralvibe"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/musecode"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/opencode"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/piagent"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/providers/qwencode"
	"github.com/specstoryai/getspecstory/specstory-cli/pkg/spi"
)

// Registry manages all registered providers
type Registry struct {
	providers         map[string]spi.Provider // key is the provider ID (e.g., "claude", "cursor")
	mu                sync.RWMutex
	initialized       bool
	providerListCache string    // Cached formatted provider list string
	providerListOnce  sync.Once // Ensures provider list is built only once
}

// Global registry instance
var (
	registry = &Registry{
		providers: make(map[string]spi.Provider),
	}
	once sync.Once
)

// ensureInitialized makes sure providers are registered
func (r *Registry) ensureInitialized() {
	once.Do(func() {
		r.registerAll()
	})
}

// registerAll registers all known providers.
// This is the ONLY place that needs to be updated when adding new providers.
func (r *Registry) registerAll() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.initialized {
		slog.Debug("Provider registry already initialized, skipping registration")
		return
	}

	slog.Debug("Initializing provider registry")

	// Register providers with simple IDs
	// Each provider directly implements the spi.Provider interface
	claudeProvider := claudecode.NewProvider()
	r.providers["claude"] = claudeProvider
	slog.Debug("Registered provider", "id", "claude", "name", claudeProvider.Name())

	cursorProvider := cursorcli.NewProvider()
	r.providers["cursor"] = cursorProvider
	slog.Debug("Registered provider", "id", "cursor", "name", cursorProvider.Name())

	codexProvider := codexcli.NewProvider()
	r.providers["codex"] = codexProvider
	slog.Debug("Registered provider", "id", "codex", "name", codexProvider.Name())

	copilotProvider := copilotcli.NewProvider()
	r.providers["copilot"] = copilotProvider
	slog.Debug("Registered provider", "id", "copilot", "name", copilotProvider.Name())

	geminiProvider := geminicli.NewProvider()
	r.providers["gemini"] = geminiProvider
	slog.Debug("Registered provider", "id", "gemini", "name", geminiProvider.Name())

	droidProvider := droidcli.NewProvider()
	r.providers["droid"] = droidProvider
	slog.Debug("Registered provider", "id", "droid", "name", droidProvider.Name())

	cursorideProvider := cursoride.NewProvider()
	r.providers[cursoride.ProviderID] = cursorideProvider
	slog.Debug("Registered provider", "id", cursoride.ProviderID, "name", cursorideProvider.Name())

	cursorcloudProvider := cursorcloud.NewProvider()
	r.providers[cursorcloud.ProviderID] = cursorcloudProvider
	slog.Debug("Registered provider", "id", cursorcloud.ProviderID, "name", cursorcloudProvider.Name())

	// The Copilot IDE provider is variant-driven: one instance per VS Code
	// distribution, keyed by the variant's own ID so the registry key always
	// matches the provider ID stamped into generated session data. Stock VS Code
	// is always registered like every other provider; the alternative
	// distributions register only when they hold at least one Copilot chat, so
	// merely having Insiders or VSCodium installed doesn't add provider entries
	// to watch banners, all-provider checks, and sync sweeps. The trade-off: a
	// variant's very first Copilot chat must happen without SpecStory (nothing
	// to watch exists until then).
	copilotideProvider := copilotide.NewProvider(copilotide.VSCode)
	r.providers[copilotide.VSCode.ID] = copilotideProvider
	slog.Debug("Registered provider", "id", copilotide.VSCode.ID, "name", copilotideProvider.Name())

	for _, variant := range []copilotide.Variant{copilotide.VSCodeInsiders, copilotide.VSCodium, copilotide.VSCodiumInsiders} {
		if !copilotide.HasAnyChatSessions(variant) {
			slog.Debug("Skipping Copilot IDE variant (no Copilot chats)", "id", variant.ID)
			continue
		}
		variantProvider := copilotide.NewProvider(variant)
		r.providers[variant.ID] = variantProvider
		slog.Debug("Registered provider", "id", variant.ID, "name", variantProvider.Name())
	}

	deepseekProvider := deepseektui.NewProvider()
	r.providers["deepseek"] = deepseekProvider
	slog.Debug("Registered provider", "id", "deepseek", "name", deepseekProvider.Name())

	antigravityProvider := antigravitycli.NewProvider()
	r.providers["antigravity"] = antigravityProvider
	slog.Debug("Registered provider", "id", "antigravity", "name", antigravityProvider.Name())

	grokProvider := grokbuild.NewProvider()
	r.providers["grok"] = grokProvider
	slog.Debug("Registered provider", "id", "grok", "name", grokProvider.Name())

	museProvider := musecode.NewProvider()
	r.providers["muse"] = museProvider
	slog.Debug("Registered provider", "id", "muse", "name", museProvider.Name())

	opencodeProvider := opencode.NewProvider()
	r.providers["opencode"] = opencodeProvider
	slog.Debug("Registered provider", "id", "opencode", "name", opencodeProvider.Name())

	piProvider := piagent.NewProvider()
	r.providers["pi"] = piProvider
	slog.Debug("Registered provider", "id", "pi", "name", piProvider.Name())
	qwenProvider := qwencode.NewProvider()
	r.providers["qwen"] = qwenProvider
	slog.Debug("Registered provider", "id", "qwen", "name", qwenProvider.Name())

	vibeProvider := mistralvibe.NewProvider()
	r.providers["vibe"] = vibeProvider
	slog.Debug("Registered provider", "id", "vibe", "name", vibeProvider.Name())

	r.initialized = true
	slog.Info("Provider registry initialized", "count", len(r.providers), "providers", r.ListIDsUnsafe())
}

// ListIDsUnsafe returns provider IDs without locking (for internal use only)
func (r *Registry) ListIDsUnsafe() []string {
	ids := make([]string, 0, len(r.providers))
	for id := range r.providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// GetRegistry returns the global registry instance
func GetRegistry() *Registry {
	registry.ensureInitialized()
	return registry
}

// Get retrieves a provider by ID (case-insensitive)
func (r *Registry) Get(id string) (spi.Provider, error) {
	r.ensureInitialized()
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Case-insensitive lookup
	for provID, provider := range r.providers {
		if strings.EqualFold(provID, id) {
			slog.Debug("Retrieved provider", "requested_id", id, "matched_id", provID, "name", provider.Name())
			return provider, nil
		}
	}

	// Log available providers when lookup fails to aid debugging
	availableIDs := make([]string, 0, len(r.providers))
	for id := range r.providers {
		availableIDs = append(availableIDs, id)
	}
	sort.Strings(availableIDs)

	slog.Warn("Provider not found",
		"requested_id", id,
		"available_providers", availableIDs)

	return nil, fmt.Errorf("provider '%s' not found", id)
}

// GetAll returns all registered providers as a map of ID to Provider
func (r *Registry) GetAll() map[string]spi.Provider {
	r.ensureInitialized()
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Return a copy to prevent external modification
	result := make(map[string]spi.Provider)
	for id, provider := range r.providers {
		result[id] = provider
	}

	return result
}

// ListIDs returns all registered provider IDs (sorted)
func (r *Registry) ListIDs() []string {
	r.ensureInitialized()
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.providers))
	for id := range r.providers {
		ids = append(ids, id)
	}

	sort.Strings(ids)
	return ids
}

// DefaultProviderID is the default agent for commands that launch one provider.
const DefaultProviderID = "claude"

// GetDefault returns the default provider (Claude)
func (r *Registry) GetDefault() (spi.Provider, error) {
	r.ensureInitialized()
	slog.Debug("Getting default provider (claude)")
	return r.Get(DefaultProviderID)
}

// GetProviderList returns a formatted string listing all providers.
// Used for help text and error messages.
// The result is cached since providers are static for the lifetime of the process.
func (r *Registry) GetProviderList() string {
	r.ensureInitialized()

	// Build the provider list only once and cache it
	r.providerListOnce.Do(func() {
		r.mu.RLock()
		defer r.mu.RUnlock()

		if len(r.providers) == 0 {
			r.providerListCache = "No providers registered"
			return
		}

		// Get sorted IDs for consistent ordering
		ids := make([]string, 0, len(r.providers))
		for id := range r.providers {
			ids = append(ids, id)
		}
		sort.Strings(ids)

		// Build the formatted list by accessing providers directly (no Get() calls)
		var parts []string
		for _, id := range ids {
			if provider, ok := r.providers[id]; ok {
				parts = append(parts, fmt.Sprintf("%s (%s)", id, provider.Name()))
			}
		}

		r.providerListCache = strings.Join(parts, ", ")
	})

	return r.providerListCache
}
