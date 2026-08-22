package appservice

import "github.com/seanbao/netpilot/internal/model"

const runtimeArtifactTicketLimit = 32

// Artifact tickets are compiler receipts, independent of packet metadata and
// Host request labels. A process restart must genuinely prepare the stored
// profile again before catalog admission; it cannot restore these capabilities
// by copying a hash out of durable history.
type runtimeArtifactTicket struct {
	ProfileID             string
	ProfileContentSHA256  string
	ConfigurationRevision string
	SourceStateVersion    model.StateVersion
	ArtifactSHA256        string
}

func (store *stateStore) rememberRuntimeArtifactLocked(ticket runtimeArtifactTicket) {
	retained := store.runtimeArtifactIssued[:0]
	for _, previous := range store.runtimeArtifactIssued {
		if previous.ProfileID == ticket.ProfileID && previous.ProfileContentSHA256 == ticket.ProfileContentSHA256 && previous.ConfigurationRevision == ticket.ConfigurationRevision && previous.ArtifactSHA256 == ticket.ArtifactSHA256 && previous.SourceStateVersion == ticket.SourceStateVersion {
			continue
		}
		retained = append(retained, previous)
	}
	store.runtimeArtifactIssued = append(retained, ticket)
	if len(store.runtimeArtifactIssued) > runtimeArtifactTicketLimit {
		store.runtimeArtifactIssued = store.runtimeArtifactIssued[len(store.runtimeArtifactIssued)-runtimeArtifactTicketLimit:]
	}
}

func runtimeCatalogArtifactIssuedLocked(store *stateStore, config *model.RuntimeConfig, artifact string) bool {
	// Once admitted, an active exact source remains bound even if preparing
	// other profiles later replaces old compiler tickets in the bounded queue.
	if accepted := store.runtimeCatalogAccepted; accepted != nil && accepted.Catalog.Source.Profile.ID == config.ProfileID &&
		accepted.Catalog.Source.ConfigurationRevision == config.ConfigurationRevision && accepted.Publication.ArtifactSHA256 == artifact {
		return true
	}
	for i := len(store.runtimeArtifactIssued) - 1; i >= 0; i-- {
		ticket := store.runtimeArtifactIssued[i]
		if ticket.ProfileID == config.ProfileID && ticket.ConfigurationRevision == config.ConfigurationRevision &&
			ticket.ArtifactSHA256 == artifact && config.StateVersion.Covers(ticket.SourceStateVersion) {
			return true
		}
	}
	return false
}
