// Package dnspublication tracks named DNS clients owned by actual installed
// proxy adapters. It is a bounded memory publication lane, not routing consent.
package dnspublication

import (
	"sort"
	"sync"

	"github.com/metacubex/mihomo/common/ruleauthority"
)

// Participant is the opaque identity of one adapter's private named client.
// Callbacks perform memory-only registration changes, never dial/Start/Close.
type Participant struct {
	name                 string
	activate, deactivate func()
}

func NewParticipant(name string, activate, deactivate func()) *Participant {
	return &Participant{name: name, activate: activate, deactivate: deactivate}
}

// Adapter is optional: adapters without named DNS do not acquire a lifecycle.
type Adapter interface {
	DNSPublicationParticipant() *Participant
}

type ProviderMembers struct {
	Name       string
	Owner      *ruleauthority.ProviderOwner
	Activation uint64
	Members    []*Participant
}

var installed = struct {
	sync.Mutex
	static    []*Participant
	providers []ProviderMembers
	named     map[string]*Participant
}{named: make(map[string]*Participant)}

// ReplaceLocked is called from actual table admission with ControlWriter and
// the provider publication write gate retained. It never reacquires either.
func ReplaceLocked(static []*Participant, providers []ProviderMembers) {
	installed.Lock()
	defer installed.Unlock()
	installed.static = append([]*Participant(nil), static...)
	installed.providers = make([]ProviderMembers, len(providers))
	for i, provider := range providers {
		if provider.Owner == nil || !provider.Owner.ActivationMatches(provider.Activation) {
			continue
		}
		provider.Members = append([]*Participant(nil), provider.Members...)
		installed.providers[i] = provider
	}
	sort.SliceStable(installed.providers, func(i, j int) bool { return installed.providers[i].Name < installed.providers[j].Name })
	reconcileLocked()
}

// UpdateProviderMembers runs inside that exact owner's bounded Mutate callback.
// The captured activation is read while its publication read gate is held; no
// owner/name lookup or recursive RLock can lend a retired object new authority.
func UpdateProviderMembers(owner *ruleauthority.ProviderOwner, activation uint64, members []*Participant) {
	if owner == nil || !owner.ActivationMatches(activation) {
		return
	}
	installed.Lock()
	defer installed.Unlock()
	changed := false
	for i := range installed.providers {
		provider := &installed.providers[i]
		if owner != nil && provider.Owner == owner && provider.Activation == activation {
			provider.Members = append([]*Participant(nil), members...)
			changed = true
		}
	}
	if changed {
		reconcileLocked()
	}
}

func reconcileLocked() {
	next := make(map[string]*Participant)
	add := func(members []*Participant) {
		for _, member := range members {
			if member != nil && member.name != "" && member.activate != nil && member.deactivate != nil && next[member.name] == nil {
				next[member.name] = member
			}
		}
	}
	// Real static nodes win name collisions; actual provider table names then
	// provide deterministic order. Names choose the namespace, never ownership.
	add(installed.static)
	for _, provider := range installed.providers {
		add(provider.Members)
	}
	names := make([]string, 0, len(next))
	for name := range next {
		names = append(names, name)
	}
	sort.Strings(names)
	// Install each new exact client before retiring its old registration. The
	// DNS registry's id-fenced remover cannot delete that newer replacement.
	for _, name := range names {
		if installed.named[name] != next[name] {
			next[name].activate()
		}
	}
	for name, previous := range installed.named {
		if next[name] != previous {
			previous.deactivate()
		}
	}
	installed.named = next
}
