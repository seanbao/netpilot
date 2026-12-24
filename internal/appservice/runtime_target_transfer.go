package appservice

import (
	"math"
	"net"
	"reflect"
	"strconv"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const maxRuntimeTargetTransferStreams = 1024

type runtimeTransferKey struct{ owner, attempt string }

// Admission is captured only after the native winner's target fact commits.
// The later connection-monitor batch is a carrier, never the source of its
// target, network, permission, path or artifact identity.
type runtimeTransferAdmission struct {
	CatalogBinding        *routing.RouteObservedBinding
	TrialIdentitySHA256   string
	Key                   runtimeTransferKey
	Scope                 routing.TargetEvidenceScope
	ScopeEpoch            uint64
	Target                routing.TargetDescriptor
	TargetEpoch           uint64
	Path                  routing.BoundPathRef
	ArtifactSHA256        string
	AdmissionStateVersion model.StateVersion
	PlanIdentitySHA256    string
	PlanGeneration        uint64
	RuleFingerprint       string
	OriginalAdapter       string
	ActualAdapter         string
	AdapterChain          []string
	Host                  string
	DestinationIP         string // requested destination; not the proxy's remote socket
	DestinationIsFakeIP   bool
	EndedUnixNS           int64
	ValidUntilUnixMS      int64
}

func bindRuntimeTransferCatalogAdmission(a *runtimeTransferAdmission, authority *runtimeCatalogEventAuthority) {
	if authority == nil {
		return
	}
	index := *authority.Binding.RuleIndex
	a.CatalogBinding = &routing.RouteObservedBinding{CatalogIdentitySHA256: authority.Binding.CatalogIdentitySHA256,
		RuleSpace: authority.Binding.RuleSpace, RuleIndex: &index, RuleFingerprint: authority.Binding.RuleFingerprint,
		OriginalPath: authority.Binding.OriginalPath, ScopeIdentitySHA256: authority.Context.LearningScope.IdentitySHA256,
		ScopeEpoch: a.ScopeEpoch, TargetIdentity: a.Target.Identity, TargetEpoch: a.TargetEpoch}
	if authority.TransferTrial != nil && authority.TransferTrial.Candidate == a.Path {
		a.TrialIdentitySHA256 = authority.TransferTrial.IdentitySHA256
	}
}

// Progress preserves measured intervals, including idle intervals and missing
// prefixes. It is not application goodput, a slow-path verdict or a rank score.
// A stream contributes once regardless of monitor restart or diagnostic IDs.
type runtimeTargetTransferProgress struct {
	Windows, DownloadWindows, IdleWindows   int64
	UploadBytes, DownloadBytes              int64
	ElapsedNS, DownloadProgressElapsedNS    int64
	IdleElapsedNS                           int64
	FirstObservedUnixNS, LastObservedUnixNS int64
	MissingWindows, Terminal                bool
}

type runtimeTargetTransferStream struct {
	timing timingBins // Anonymous phase buckets follow the same publication fence as this cursor.
	// The first reply, a later byte crossing and EOF belong to one connection.
	// Stage the debit alongside its cursor so a batch cannot sponsor two trials.
	responseOfferIssued bool
	Admission           runtimeTransferAdmission
	Progress            runtimeTargetTransferProgress
	Last                *model.RuntimeObservation
}

func runtimeTransferWinnerAdmission(event RuntimeTargetEvent, observation routing.TargetObservation,
	targetEpoch uint64, version model.StateVersion) (runtimeTransferAdmission, bool) {
	if observation.Outcome != routing.TargetEvidenceSuccess || event.Stage != "settled" || event.IdentityOmitted ||
		event.Disposition != "winner" || event.DialOutcome != "returned_connection" || event.ContextState != "" ||
		event.ConnectionCloseRequested || event.CancellationReason != "" || event.ActualAdapter == "" ||
		len(event.AdapterChain) == 0 || event.AdapterChain[0] != event.ActualAdapter || targetEpoch == 0 {
		return runtimeTransferAdmission{}, false
	}
	return runtimeTransferAdmission{
		Key: runtimeTransferKey{event.OwnerEpoch, event.AttemptID}, Scope: observation.Scope,
		ScopeEpoch: observation.ScopeEpoch, Target: observation.Target, TargetEpoch: targetEpoch,
		Path: observation.Key.Path, ArtifactSHA256: observation.ArtifactSHA256, AdmissionStateVersion: version,
		PlanIdentitySHA256: observation.PlanIdentitySHA256, PlanGeneration: observation.PlanGeneration,
		RuleFingerprint: event.RuleFingerprint, OriginalAdapter: event.OriginalAdapter,
		ActualAdapter: event.ActualAdapter, AdapterChain: append([]string(nil), event.AdapterChain...),
		Host: event.Host, DestinationIP: event.DestinationIP, DestinationIsFakeIP: event.DestinationIsFakeIP,
		EndedUnixNS: event.EndedUnixNS, ValidUntilUnixMS: observation.ValidUntilUnixMS,
	}, true
}

func runtimeTransferAdmissionCurrent(a runtimeTransferAdmission, learning *runtimeTargetLearningState, now int64) bool {
	return runtimeTransferScopeCurrent(a, learning, now) && a.ValidUntilUnixMS > now
}

func runtimeTransferScopeCurrent(a runtimeTransferAdmission, learning *runtimeTargetLearningState, now int64) bool {
	return learning != nil && learning.Snapshot != nil && a.Scope == learning.Snapshot.Scope &&
		a.ScopeEpoch == learning.ScopeEpoch && a.TargetEpoch == runtimeTargetLeaseEpoch(*learning.Snapshot, a.Target.Identity) &&
		a.EndedUnixNS/1_000_000 <= now
}

func pruneRuntimeTargetTransfersLocked(store *stateStore, now int64) {
	learning := runtimeTargetCommittedLearning(store)
	for key, stream := range store.runtimeTargetTransfers {
		if runtimeTransferCustodyDeadline(stream.Admission, learning, now) <= now {
			delete(store.runtimeTargetTransfers, key)
		}
	}
}

func admitRuntimeTargetTransfersLocked(store *stateStore, admissions []runtimeTransferAdmission, now int64) {
	pruneRuntimeTargetTransfersLocked(store, now)
	for _, admission := range admissions {
		if !runtimeTransferAdmissionCurrent(admission, runtimeTargetCommittedLearning(store), now) {
			continue
		}
		if store.runtimeTargetTransfers == nil {
			store.runtimeTargetTransfers = make(map[runtimeTransferKey]*runtimeTargetTransferStream)
		}
		if _, exists := store.runtimeTargetTransfers[admission.Key]; exists {
			continue // neither duplicates nor later telemetry may relabel a stream
		}
		if len(store.runtimeTargetTransfers) >= maxRuntimeTargetTransferStreams {
			// Refuse new custody at capacity. Evicting an active stream to admit
			// its replay could double count it; missing custody remains unknown.
			continue
		}
		store.runtimeTargetTransfers[admission.Key] = &runtimeTargetTransferStream{Admission: admission}
	}
}

// Both report paths call this, so byte windows may arrive before or after the
// committed dial fact. The existing bounded live view supplies pending raw
// observations; history is never replayed to reconstruct execution authority.
func reconcileRuntimeTargetTransfersLocked(store *stateStore, profileID string, now int64) {
	pruneRuntimeTargetTransfersLocked(store, now)
	for _, live := range store.liveObservations[profileID] {
		o := live.observation
		if o.Transfer == nil {
			continue
		}
		key := runtimeTransferKey{o.Transfer.NativeOwnerEpoch, o.Transfer.AttemptID}
		if stream := store.runtimeTargetTransfers[key]; stream != nil {
			stream.observeBefore(o, now, runtimeTransferCustodyDeadline(stream.Admission, runtimeTargetCommittedLearning(store), now))
		}
	}
}

func (stream *runtimeTargetTransferStream) observe(o model.RuntimeObservation, now int64) {
	stream.observeBefore(o, now, stream.Admission.ValidUntilUnixMS)
}

func (stream *runtimeTargetTransferStream) observeBefore(o model.RuntimeObservation, now, deadline int64) {
	a := stream.Admission
	if o.Transfer == nil || model.ValidateRuntimeTransfer(o) != nil || o.Provenance == nil ||
		o.ProfileID != a.Scope.Profile.ID || o.Provenance.ProfileID != a.Scope.Profile.ID ||
		o.Transfer.NativeOwnerEpoch != a.Key.owner || o.Transfer.AttemptID != a.Key.attempt ||
		o.Network != string(a.Target.Identity.Protocol) || !reflect.DeepEqual(o.Chain, a.AdapterChain) ||
		o.Outbound != a.AdapterChain[len(a.AdapterChain)-1] {
		return
	}
	host := a.Host
	if host == "" {
		host = a.DestinationIP
	}
	destination := a.DestinationIP
	if destination == "" {
		destination = host
	}
	if o.Host != host || o.Destination != net.JoinHostPort(destination, strconv.Itoa(int(a.Target.Identity.Port))) {
		return
	}
	first, last := o.Transfer.Windows[0], o.Transfer.Windows[len(o.Transfer.Windows)-1]
	if first.StartedUnixNS < a.EndedUnixNS || last.ObservedUnixNS/1_000_000 > now ||
		last.ObservedUnixNS/1_000_000 >= deadline {
		return
	}
	lastSequence := int64(0)
	if stream.Last != nil {
		if runtimeTransferRegresses(*stream.Last, o) {
			return
		}
		previous := stream.Last.Transfer.Windows
		lastSequence = previous[len(previous)-1].Sequence
		if lastSequence == last.Sequence {
			return
		}
	}
	progress := stream.Progress
	for _, window := range o.Transfer.Windows {
		if window.Sequence <= lastSequence {
			continue
		}
		if lastSequence != window.Sequence-1 {
			progress.MissingWindows = true
		}
		upload, download := window.UploadEndBytes-window.UploadStartBytes, window.DownloadEndBytes-window.DownloadStartBytes
		if progress.Windows == math.MaxInt64 || upload > math.MaxInt64-progress.UploadBytes ||
			download > math.MaxInt64-progress.DownloadBytes || window.ElapsedNS > math.MaxInt64-progress.ElapsedNS {
			return // overflow cannot become a very fast/slow sample
		}
		progress.Windows++
		progress.UploadBytes += upload
		progress.DownloadBytes += download
		progress.ElapsedNS += window.ElapsedNS
		if download > 0 {
			progress.DownloadWindows++
			progress.DownloadProgressElapsedNS += window.ElapsedNS
		}
		if upload == 0 && download == 0 {
			progress.IdleWindows++
			progress.IdleElapsedNS += window.ElapsedNS
		}
		if progress.FirstObservedUnixNS == 0 {
			progress.FirstObservedUnixNS = window.StartedUnixNS
		}
		progress.LastObservedUnixNS = window.ObservedUnixNS
		progress.Terminal = window.Terminal
		lastSequence = window.Sequence
	}
	copy := o
	copy.Chain = append([]string(nil), o.Chain...)
	copy.Transfer = model.CloneRuntimeTransferObservation(o.Transfer)
	copy.Provenance = cloneRuntimeEvidenceProvenance(o.Provenance)
	stream.Last, stream.Progress = &copy, progress
}
