//go:build netpilot_native_composition

package netpilot

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

// All facets delegate to the original Native reader. Only one real catalogue
// validation pauses while the public Service read owns its actual Store lock.
type temporaryAdmissionReaderFacets interface {
	appservice.RuntimeCatalogReader
	appservice.RuntimeEnhancementCaptureReader
	appservice.RuntimeEnhancementCaptureRefresher
	appservice.RuntimeEnhancementExecutionSourceValidator
	appservice.RuntimeEnhancementReviewReaderFactory
	appservice.RuntimeEnhancementChoicesCaptureReader
	appservice.RuntimeEnhancementCaptureBindingValidator
	appservice.RuntimeEnhancementTargetCaptureReader
	appservice.RuntimeEnhancementTargetChoicesReader
}

type temporaryAdmissionStoreGate struct {
	temporaryAdmissionReaderFacets
	armed            atomic.Bool
	entered, release chan struct{}
}

func (r *temporaryAdmissionStoreGate) ValidateRuntimeRouteCatalog(ctx context.Context, id string, publication appservice.RuntimeCatalogPublication) error {
	if r.armed.CompareAndSwap(true, false) {
		close(r.entered)
		select {
		case <-r.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return r.temporaryAdmissionReaderFacets.ValidateRuntimeRouteCatalog(ctx, id, publication)
}

func temporaryAdmissionRealBusy(t *testing.T, f *retirementControllerFixture, gate *temporaryAdmissionStoreGate, request appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	released := false
	release := func() {
		if !released {
			close(gate.release)
			released = true
		}
	}
	defer release()
	gate.armed.Store(true)
	done := make(chan error, 1)
	go func() {
		_, found, err := f.service.ReadEnhancementGrantCatalogReference(ctx, appservice.RuntimeCatalogAdmissionRequest{
			ProfileID: f.profile, ExpectedStateVersion: request.ExpectedStateVersion,
			ExpectedConfigurationRevision: request.ExpectedConfigurationRevision,
			ExpectedOwnerEpoch:            f.owner, ExpectedArtifactSHA256: f.artifact, NowUnixMS: time.Now().UnixMilli(),
		})
		if err == nil && !found {
			err = errors.New("actual catalogue reference was not found")
		}
		done <- err
	}()
	select {
	case <-gate.entered:
	case err := <-done:
		t.Fatal("actual public read did not enter the Store-owned validator", err)
	case <-ctx.Done():
		t.Fatal("actual Store barrier did not enter", ctx.Err())
	}
	core, busy := f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(ctx, request)
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal("original public catalogue read failed after its release", err)
		}
	case <-ctx.Done():
		t.Fatal("original Store holder did not finish", ctx.Err())
	}
	if core != nil || !appservice.IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(busy) ||
		!errors.Is(busy, context.DeadlineExceeded) || ctx.Err() != nil {
		t.Fatal("only the actual pre-work Store TryLock may issue admission busy", core, busy, ctx.Err())
	}
	return busy
}

func TestNativeCompositionTemporaryAdmissionRetriesOnlyRealStoreBusy(t *testing.T) {
	reader, ok := newNativeRuntimeCatalogReader().(temporaryAdmissionReaderFacets)
	if !ok {
		t.Fatal("original production reader facets are unavailable")
	}
	gate := &temporaryAdmissionStoreGate{temporaryAdmissionReaderFacets: reader, entered: make(chan struct{}), release: make(chan struct{})}
	f := newRetirementControllerFixture(t, false, 949501, gate)
	read, err := f.service.ReadRuntimeTemporaryTargetRoute(t.Context(), appservice.RuntimeTemporaryTargetRouteReadRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	request := appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{ProfileID: f.profile,
		ExpectedStateVersion: read.SourceStateVersion, ExpectedConfigurationRevision: read.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, ExpectedCollectionEpoch: read.Epoch}
	busy := temporaryAdmissionRealBusy(t, f, gate, request)
	var actual *appservice.RuntimeTemporaryTargetScopedStateCollection
	t.Run("same-existing-context-deadline-and-request", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		deadline, _ := ctx.Deadline()
		calls := 0
		core, err := prepareTemporaryTargetScopedStateCollection(ctx, request, f.service.LearningWriterRelease, func(got context.Context, req appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
			calls++
			gotDeadline, bounded := got.Deadline()
			if got != ctx || !bounded || gotDeadline != deadline || !reflect.DeepEqual(req, request) {
				t.Fatal("retry replaced the original context, deadline or source request")
			}
			if calls == 1 {
				return nil, busy
			}
			return f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(got, req)
		})
		if err != nil || core == nil || calls != 2 || core.Binding().SourceStateVersion != request.ExpectedStateVersion {
			t.Fatal("actual opaque Core admission did not follow the one real busy", core, err, calls)
		}
		actual = core
	})
	t.Run("only-typed-busy-retries", func(t *testing.T) {
		for _, original := range []error{context.Canceled, context.DeadlineExceeded, fmt.Errorf("source deadline: %w", context.DeadlineExceeded),
			appservice.ErrRuntimeTemporaryTargetRouteSource, appservice.ErrRuntimeTemporaryTargetRouteConflict, errors.New(busy.Error())} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			calls := 0
			core, err := prepareTemporaryTargetScopedStateCollection(ctx, request, f.service.LearningWriterRelease, func(context.Context, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
				calls++
				return nil, original
			})
			cancel()
			if core != nil || err != original || calls != 1 {
				t.Fatal("unknown, cancellation, source, CAS or ordinary deadline was retried", core, err, calls)
			}
		}
	})
	t.Run("cancel-after-busy-does-not-prepare-again", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		calls := 0
		_, err := prepareTemporaryTargetScopedStateCollection(ctx, request, f.service.LearningWriterRelease, func(context.Context, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
			calls++
			cancel()
			return nil, busy
		})
		if !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatal("cancellation during the original retry wait admitted another attempt", err, calls)
		}
	})
	t.Run("continuous-busy-stops-at-original-deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		deadline, _ := ctx.Deadline()
		calls := 0
		wasEmpty := native.TemporaryTargetScopedExecutionRegistryEmpty()
		_, err := prepareTemporaryTargetScopedStateCollection(ctx, request, f.service.LearningWriterRelease, func(got context.Context, req appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
			calls++
			gotDeadline, _ := got.Deadline()
			if got != ctx || gotDeadline != deadline || !reflect.DeepEqual(req, request) {
				t.Fatal("continuous busy renewed its context or rebased source")
			}
			return nil, busy
		})
		if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != context.DeadlineExceeded || calls == 0 ||
			native.TemporaryTargetScopedExecutionRegistryEmpty() != wasEmpty {
			t.Fatal("continuous busy escaped its deadline or changed Native membership", err, calls)
		}
	})
	t.Run("occupied-writer-parks-until-release-or-deadline", func(t *testing.T) {
		for _, finish := range []string{"release", "cancel", "deadline"} {
			t.Run(finish, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
				defer cancel()
				ready := make(chan struct{})
				calls, registrations := 0, 0
				_, err := prepareTemporaryTargetScopedStateCollection(ctx, request, func() <-chan struct{} {
					registrations++
					switch finish {
					case "release":
						close(ready)
					case "cancel":
						cancel()
					}
					return ready
				}, func(got context.Context, req appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
					calls++
					if got != ctx || !reflect.DeepEqual(req, request) {
						t.Fatal("replaced request")
					}
					if calls == 1 {
						return nil, busy
					}
					return nil, appservice.ErrRuntimeTemporaryTargetRouteConflict
				})
				if registrations != 1 {
					t.Fatal("unexpected writer registrations", registrations)
				}
				if finish == "release" {
					if calls != 2 || err != appservice.ErrRuntimeTemporaryTargetRouteConflict {
						t.Fatal("lost conflict", calls, err)
					}
				} else if calls != 1 || err == nil || err != ctx.Err() {
					t.Fatal("polled occupied writer or lost cancellation", calls, err)
				}
			})
		}
	})
	t.Run("finite-input-boundaries", func(t *testing.T) {
		calls := 0
		prepare := func(context.Context, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
			calls++
			return nil, busy
		}
		bounded, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		for _, ctx := range []context.Context{nil, context.Background()} {
			if _, err := prepareTemporaryTargetScopedStateCollection(ctx, request, f.service.LearningWriterRelease, prepare); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) {
				t.Fatal("unbounded or nil context entered admission", err)
			}
		}
		if _, err := prepareTemporaryTargetScopedStateCollection(bounded, request, f.service.LearningWriterRelease, nil); !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) || calls != 0 {
			t.Fatal("invalid finite inputs called prepare", err, calls)
		}
		if actual == nil {
			t.Fatal("actual earlier Core collection unavailable for contradictory-result boundary")
		}
		_, err := prepareTemporaryTargetScopedStateCollection(bounded, request, f.service.LearningWriterRelease, func(context.Context, appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
			calls++
			return actual, busy
		})
		if !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteSource) || calls != 1 {
			t.Fatal("non-nil Core plus busy was retried or accepted", err, calls)
		}
		expired, expireCancel := context.WithDeadline(t.Context(), time.Unix(1, 0))
		defer expireCancel()
		_, err = prepareTemporaryTargetScopedStateCollection(expired, request, f.service.LearningWriterRelease, prepare)
		if !errors.Is(err, context.DeadlineExceeded) || calls != 1 {
			t.Fatal("expired original context entered prepare", err, calls)
		}
	})
	t.Run("actual-Core-rejects-frozen-epoch-and-state-version", func(t *testing.T) {
		badEpoch := request
		badEpoch.ExpectedCollectionEpoch++
		for _, req := range []appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest{badEpoch, request} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			calls := 0
			_, err := prepareTemporaryTargetScopedStateCollection(ctx, req, f.service.LearningWriterRelease, func(got context.Context, frozen appservice.RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*appservice.RuntimeTemporaryTargetScopedStateCollection, error) {
				calls++
				if !reflect.DeepEqual(frozen, req) {
					t.Fatal("busy rebased the original conflicting request")
				}
				if calls == 1 {
					if req.ExpectedCollectionEpoch == request.ExpectedCollectionEpoch {
						if _, err := f.service.SaveProfile(got, model.ImportProfileRequest{SourceName: "admission-version-conflict.yaml", Content: "rules:\n  - MATCH,REJECT\n"}); err != nil {
							t.Fatal(err)
						}
					}
					return nil, busy
				}
				return f.service.PrepareRuntimeTemporaryTargetScopedStateCollection(got, frozen)
			})
			cancel()
			if !errors.Is(err, appservice.ErrRuntimeTemporaryTargetRouteConflict) || calls != 2 {
				t.Fatal("actual Core CAS conflict was retried or source was rebased", err, calls)
			}
		}
	})
}

func TestTemporaryAdmissionRetryStaysInsideSingleCorePrepareBoundary(t *testing.T) {
	raw, err := os.ReadFile("temporary_target_scoped_controller.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "temporary_target_scoped_controller.go", raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	ident := func(e ast.Expr, name string) bool { v, ok := e.(*ast.Ident); return ok && v.Name == name }
	callName := func(e ast.Expr) string {
		switch v := e.(type) {
		case *ast.Ident:
			return v.Name
		case *ast.SelectorExpr:
			if receiver, ok := v.X.(*ast.Ident); ok {
				return receiver.Name + "." + v.Sel.Name
			}
		}
		return ""
	}
	var body *ast.BlockStmt
	for _, declaration := range file.Decls {
		f, ok := declaration.(*ast.FuncDecl)
		if !ok || f.Name.Name != "refreshLocked" || f.Recv == nil || len(f.Recv.List) != 1 {
			continue
		}
		receiver, ok := f.Recv.List[0].Type.(*ast.StarExpr)
		if ok && ident(receiver.X, "temporaryTargetScopedController") {
			if body != nil {
				t.Fatal("duplicate controller refresh boundary")
			}
			body = f.Body
		}
	}
	if body == nil {
		t.Fatal("original controller refresh boundary missing")
	}
	calls := map[string]int{"c.flushLocked": 0, "service.ReadRuntimeTemporaryTargetRoute": 0, "service.ReadEnhancementGrantCatalogReference": 0,
		"prepareTemporaryTargetScopedStateCollection": 0, "native.PrepareTemporaryTargetScopedStateCollection": 0, "native.InstallTemporaryTargetScopedExecutionCollection": 0}
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if _, tracked := calls[callName(call.Fun)]; tracked {
				calls[callName(call.Fun)]++
				if len(call.Args) == 0 || !ident(call.Args[0], "ctx") {
					t.Fatal("single admission call lost its original context", callName(call.Fun))
				}
			}
		}
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			ast.Inspect(n, func(child ast.Node) bool {
				if call, ok := child.(*ast.CallExpr); ok {
					if _, tracked := calls[callName(call.Fun)]; tracked {
						t.Fatal("retry or callback moved outside the one Core admission boundary", callName(call.Fun))
					}
				}
				return true
			})
		}
		return true
	})
	for call, count := range calls {
		if count != 1 {
			t.Fatal("retry moved outside the one Core admission boundary", call, count)
		}
	}
	failureReturnsOriginal := func(statement ast.Stmt, stage string, withInit bool) bool {
		guard, ok := statement.(*ast.IfStmt)
		if !ok || guard.Else != nil || (guard.Init != nil) != withInit || len(guard.Body.List) != 1 {
			return false
		}
		condition, ok := guard.Cond.(*ast.BinaryExpr)
		if !ok || condition.Op != token.NEQ || !ident(condition.X, "err") || !ident(condition.Y, "nil") {
			return false
		}
		returned, ok := guard.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(returned.Results) != 1 {
			return false
		}
		if ident(returned.Results[0], "err") {
			return true
		}
		wrapped, ok := returned.Results[0].(*ast.CallExpr)
		if !ok || callName(wrapped.Fun) != "temporaryTargetScopedRefreshFailure" || len(wrapped.Args) != 3 ||
			!ident(wrapped.Args[0], "ctx") || !ident(wrapped.Args[2], "err") {
			return false
		}
		literal, ok := wrapped.Args[1].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return false
		}
		value, err := strconv.Unquote(literal.Value)
		return err == nil && value == stage
	}
	publication, coreGuard, nativeGuard, installGuard := -1, -1, -1, -1
	for index, statement := range body.List {
		if assignment, ok := statement.(*ast.AssignStmt); ok {
			if len(assignment.Lhs) == 2 && ident(assignment.Lhs[1], "err") && len(assignment.Rhs) == 1 {
				if call, ok := assignment.Rhs[0].(*ast.CallExpr); ok && index+1 < len(body.List) {
					switch callName(call.Fun) {
					case "prepareTemporaryTargetScopedStateCollection":
						if ident(assignment.Lhs[0], "core") && failureReturnsOriginal(body.List[index+1], "corePrepare", false) {
							coreGuard = index + 1
						}
					case "native.PrepareTemporaryTargetScopedStateCollection":
						if ident(assignment.Lhs[0], "next") && failureReturnsOriginal(body.List[index+1], "nativePrepare", false) {
							nativeGuard = index + 1
						}
					}
				}
			}
			if len(assignment.Lhs) == 3 && len(assignment.Rhs) == 3 && callName(assignment.Lhs[0]) == "c.owned" &&
				callName(assignment.Lhs[1]) == "c.service" && callName(assignment.Lhs[2]) == "c.profile" &&
				ident(assignment.Rhs[0], "next") && ident(assignment.Rhs[1], "service") && ident(assignment.Rhs[2], "profile") {
				if publication != -1 {
					t.Fatal("duplicate ownership publication")
				}
				publication = index
			}
		}
		if guard, ok := statement.(*ast.IfStmt); ok && failureReturnsOriginal(guard, "install", true) {
			assignment, ok := guard.Init.(*ast.AssignStmt)
			if ok && len(assignment.Lhs) == 1 && ident(assignment.Lhs[0], "err") && len(assignment.Rhs) == 1 {
				if call, ok := assignment.Rhs[0].(*ast.CallExpr); ok && callName(call.Fun) == "native.InstallTemporaryTargetScopedExecutionCollection" {
					installGuard = index
				}
			}
		}
	}
	if coreGuard < 0 || nativeGuard <= coreGuard || installGuard <= nativeGuard || publication <= installGuard {
		t.Fatal("Core/Native failure no longer returns its original error before ownership publication")
	}
}
