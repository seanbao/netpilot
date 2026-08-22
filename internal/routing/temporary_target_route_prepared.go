package routing

// PreparedTemporaryTargetRouteCollection owns immutable validated content.
// It may be shared by concurrent selectors. No method exposes its maps/slices.
// The native owner must atomically publish it, validate successor epochs, and
// retain a monotonic deadline/expiry tombstone for each record. Unix timestamps
// in this pure model alone cannot prevent reactivation after wall-clock rollback.
// Current group unwrap, protocol capabilities and native publication authenticity
// remain native/Core gates; a structurally valid hash is not authentication.
type PreparedTemporaryTargetRouteCollection struct {
	epoch           uint64
	identity        string
	source          RouteCatalogSource
	catalogIdentity string
	network         NetworkContext
	members         map[string]*TemporaryTargetRouteExecution
	byTarget        map[temporaryTargetLookupKey][]*TemporaryTargetRouteExecution
}

type temporaryTargetLookupKey struct {
	Authority TemporaryTargetRouteAuthority
	Target    TargetIdentity
}

// PreparedTemporaryTargetRouteExecution is an opaque handle obtained only
// from a validated collection. A saved handle must be checked using Allows
// against the currently installed collection at EACH new attempt.
type PreparedTemporaryTargetRouteExecution struct {
	entry *TemporaryTargetRouteExecution
}

func PrepareTemporaryTargetRouteCollection(raw TemporaryTargetRouteCollection) (PreparedTemporaryTargetRouteCollection, error) {
	encoded, err := CanonicalTemporaryTargetRouteCollectionBytes(raw)
	if err != nil {
		return PreparedTemporaryTargetRouteCollection{}, err
	}
	owned, err := ParseCanonicalTemporaryTargetRouteCollection(encoded)
	if err != nil {
		return PreparedTemporaryTargetRouteCollection{}, err
	}
	p := PreparedTemporaryTargetRouteCollection{epoch: owned.Epoch, identity: owned.IdentitySHA256, source: owned.Source,
		catalogIdentity: owned.CatalogIdentitySHA256, network: owned.Network,
		members: make(map[string]*TemporaryTargetRouteExecution, len(owned.Entries)), byTarget: make(map[temporaryTargetLookupKey][]*TemporaryTargetRouteExecution, len(owned.Entries))}
	for i := range owned.Entries {
		entry := &owned.Entries[i]
		p.members[entry.Record.RecordID] = entry
		key := temporaryTargetLookupKey{entry.Record.Authority, temporaryTargetScopeTarget(entry.Record.MatchScope)}
		p.byTarget[key] = append(p.byTarget[key], entry)
	}
	return p, nil
}

func (p PreparedTemporaryTargetRouteCollection) Epoch() uint64              { return p.epoch }
func (p PreparedTemporaryTargetRouteCollection) IdentitySHA256() string     { return p.identity }
func (p PreparedTemporaryTargetRouteCollection) Source() RouteCatalogSource { return p.source }
func (p PreparedTemporaryTargetRouteCollection) Network() NetworkContext    { return p.network }
func (p PreparedTemporaryTargetRouteCollection) RecordCount() int           { return len(p.members) }

// Select normalizes the current flow once, then looks up only its exact
// authority and target tuple. There is no collection JSON, hashing or ranking
// on this path; disjoint address conjunctions inspect at most 16 small sets.
func (p PreparedTemporaryTargetRouteCollection) Select(input TemporaryTargetRouteMatchInput) (PreparedTemporaryTargetRouteExecution, bool) {
	if !p.currentSource(input.Authority) {
		return PreparedTemporaryTargetRouteExecution{}, false
	}
	target, address, ok := temporaryTargetFlowIdentity(input)
	if !ok {
		return PreparedTemporaryTargetRouteExecution{}, false
	}
	for _, entry := range p.byTarget[temporaryTargetLookupKey{input.Authority, target.Identity}] {
		if temporaryPreparedExecutionLive(entry, input.NowUnixMS) && temporaryTargetScopeMatchesIdentity(entry.Record.MatchScope, target.Identity, address) {
			return PreparedTemporaryTargetRouteExecution{entry}, true
		}
	}
	return PreparedTemporaryTargetRouteExecution{}, false
}

// Allows preserves the saved execution's original deadline across snapshot
// refreshes. A different record elsewhere in the collection does not revoke
// this one. Revocation/replacement of THIS record takes effect even when all
// native source/catalog/network fields remain unchanged.
func (p PreparedTemporaryTargetRouteCollection) Allows(saved PreparedTemporaryTargetRouteExecution, input TemporaryTargetRouteMatchInput) bool {
	if saved.entry == nil || !p.currentSource(input.Authority) || !temporaryPreparedExecutionLive(saved.entry, input.NowUnixMS) {
		return false
	}
	member := p.members[saved.entry.Record.RecordID]
	if member == nil || member.Record.Revision != saved.entry.Record.Revision || member.Record.IdentitySHA256 != saved.entry.Record.IdentitySHA256 ||
		member.Record.Authority != input.Authority || !temporaryPreparedExecutionLive(member, input.NowUnixMS) {
		return false
	}
	return matchTemporaryTargetScope(member.Record.MatchScope, input)
}

// ValidateSuccessor is intended for installation, before an atomic publish.
// A different owner/source is handled by the native owner transition, never
// silently adopted here. An empty successor still prevents old-epoch replay.
func (p PreparedTemporaryTargetRouteCollection) ValidateSuccessor(next PreparedTemporaryTargetRouteCollection) error {
	if p.members == nil || next.members == nil || p.source != next.source || p.catalogIdentity != next.catalogIdentity || p.network != next.network ||
		next.epoch < p.epoch || next.epoch == p.epoch && next.identity != p.identity {
		return ErrTemporaryTargetRouteFence
	}
	for id, old := range p.members {
		if fresh := next.members[id]; fresh != nil && (fresh.Record.Revision < old.Record.Revision ||
			fresh.Record.Revision == old.Record.Revision && fresh.Record.IdentitySHA256 != old.Record.IdentitySHA256) {
			return ErrTemporaryTargetRouteFence
		}
	}
	return nil
}

func (p PreparedTemporaryTargetRouteCollection) currentSource(authority TemporaryTargetRouteAuthority) bool {
	return p.members != nil && p.source == authority.Source && p.catalogIdentity == authority.CatalogIdentitySHA256 && p.network == authority.Network
}

func temporaryPreparedExecutionLive(entry *TemporaryTargetRouteExecution, now int64) bool {
	return now > 0 && now >= entry.IssuedAtUnixMS && now < entry.ValidUntilUnixMS && now >= entry.Record.CreatedAtUnixMS && now < entry.Record.ExpiresAtUnixMS
}

func (h PreparedTemporaryTargetRouteExecution) RecordID() string {
	if h.entry == nil {
		return ""
	}
	return h.entry.Record.RecordID
}
func (h PreparedTemporaryTargetRouteExecution) RecordRevision() uint64 {
	if h.entry == nil {
		return 0
	}
	return h.entry.Record.Revision
}
func (h PreparedTemporaryTargetRouteExecution) RecordIdentitySHA256() string {
	if h.entry == nil {
		return ""
	}
	return h.entry.Record.IdentitySHA256
}
func (h PreparedTemporaryTargetRouteExecution) IdentitySHA256() string {
	if h.entry == nil {
		return ""
	}
	return h.entry.IdentitySHA256
}
func (h PreparedTemporaryTargetRouteExecution) SelectedPath() BoundPathRef {
	if h.entry == nil {
		return BoundPathRef{}
	}
	return h.entry.Record.SelectedPath
}
func (h PreparedTemporaryTargetRouteExecution) Authority() TemporaryTargetRouteAuthority {
	if h.entry == nil {
		return TemporaryTargetRouteAuthority{}
	}
	return h.entry.Record.Authority
}
func (h PreparedTemporaryTargetRouteExecution) ValidUntilUnixMS() int64 {
	if h.entry == nil {
		return 0
	}
	return h.entry.ValidUntilUnixMS
}
func (h PreparedTemporaryTargetRouteExecution) RecordExpiresAtUnixMS() int64 {
	if h.entry == nil {
		return 0
	}
	return h.entry.Record.ExpiresAtUnixMS
}
