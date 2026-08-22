package appservice

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"github.com/seanbao/netpilot/internal/routing"
)

type RuntimeTransferPathRetirementReader interface {
	ReadRuntimeTransferPathRetirements(context.Context, RuntimeCatalogPublication) ([]routing.RouteTransferPathRetirement, error)
}

func validateRuntimeTransferPathRetirement(item runtimeTransferDecision, paths []routing.BoundPathRef) error {
	r := item.PathInvalidatedBy
	if r == nil {
		return nil
	}
	bad := errors.New("invalid native transfer path retirement")
	if item.Trial == nil || item.Baseline == nil || r.Guard.CohortIdentitySHA256 != item.Trial.IdentitySHA256 ||
		r.Guard.CreatedAtUnixMS != item.CreatedUnixMS || r.Guard.ValidUntilUnixMS != item.ValidUntilUnixMS ||
		r.ObservedAtUnixMS < item.CreatedUnixMS || r.ObservedAtUnixMS >= item.ValidUntilUnixMS ||
		(r.Kind != "unwrap" && r.Kind != "dial_traversal") || len(r.ObservedChain) > 8 {
		return bad
	}
	plan := routing.RouteCatalogTargetPlan{Binding: item.Binding, Scope: routing.CandidateScope{Candidates: paths}, TransferPathGuard: &r.Guard}
	if routing.ValidateRouteTransferPathGuard(plan) != nil {
		return bad
	}
	found := false
	for _, p := range r.Guard.Paths {
		// Guard paths must remain attributable to the immutable admitted cohort.
		if p.Path != *item.Baseline && p.Path != item.Trial.Candidate {
			return bad
		}
		if !slices.ContainsFunc(item.Samples, func(s runtimeTransferSample) bool {
			return s.Path == p.Path && slices.Equal(s.AdapterChain, p.AdapterChain)
		}) {
			return bad
		}
		if p.Path == r.Path {
			found = !slices.Equal(p.AdapterChain, r.ObservedChain)
		}
	}
	if !found {
		return bad
	}
	for _, name := range r.ObservedChain {
		if name == "" || len(name) > 256 || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.Contains(name, "://") {
			return bad
		}
	}
	return nil
}

func commitRuntimeTransferPathRetirementsLocked(ctx context.Context, store *stateStore, accepted *runtimeCatalogAccepted, now int64) error {
	current := runtimeTargetCommittedLearning(store)
	if accepted == nil || current == nil || current.Snapshot == nil || len(current.TransferDecisions) == 0 || current.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 {
		return nil
	}
	reader, ok := accepted.Reader.(RuntimeTransferPathRetirementReader)
	if !ok {
		return nil
	}
	receipts, err := reader.ReadRuntimeTransferPathRetirements(ctx, accepted.Publication)
	if err != nil {
		return err
	}
	if len(receipts) > maxRuntimeTransferDecisions {
		return ErrRuntimeCatalogCapacity
	}
	var next *runtimeTargetLearningState
	for _, receipt := range receipts {
		if receipt.ObservedAtUnixMS > now {
			return ErrRuntimeCatalogFence
		}
		for i, item := range current.TransferDecisions {
			if item.Trial == nil || item.Trial.IdentitySHA256 != receipt.Guard.CohortIdentitySHA256 || item.PathInvalidatedBy != nil || now >= item.ValidUntilUnixMS {
				continue
			}
			item.PathInvalidatedBy = &receipt
			if err := validateRuntimeTransferPathRetirement(item, current.Snapshot.Paths); err != nil {
				return err
			}
			issued := false
			for _, ticket := range store.runtimeCatalogIssued {
				if ticket.Result.CatalogIdentitySHA256 != current.CatalogIdentitySHA256 {
					continue
				}
				for _, plan := range ticket.Result.TargetPlans {
					if plan.TransferPathGuard != nil && reflect.DeepEqual(*plan.TransferPathGuard, receipt.Guard) && reflect.DeepEqual(plan.Binding, item.Binding) {
						issued = true
						break
					}
				}
			}
			if !issued {
				return ErrRuntimeCatalogFence
			}
			if next == nil {
				next = cloneRuntimeTargetLearning(current)
			}
			next.TransferDecisions[i] = item
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if next == nil {
		return nil
	}
	return store.mutateAndSaveLocked(func() { store.state.RuntimeTargetLearning = next })
}
