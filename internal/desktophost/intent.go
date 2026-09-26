//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const emptyIntentRevision = "pti1_empty"

var intentID = regexp.MustCompile(`^toi1_[0-9a-f]{32}$`)
var intentRevision = regexp.MustCompile(`^pti1_(empty|[0-9a-f]{32})$`)
var intentHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func validateIntent(i *pb.TargetOperationIntent) bool {
	if !intentID.MatchString(i.GetIntentId()) || i.CreatedUnixMs <= 0 || proto.Size(i) > 32<<10 ||
		len(i.ProfileDisplayName) > 160 || strings.IndexFunc(i.ProfileDisplayName, unicode.IsControl) >= 0 {
		return false
	}
	m := i.ProtoReflect()
	field := m.WhichOneof(m.Descriptor().Oneofs().ByName("command"))
	if field == nil {
		return false
	}
	if v := i.GetVerification(); v != nil {
		return v.ProfileId != "" && len(v.ProfileId) <= 256 && v.GetTicket().GetVerificationId() != "" && v.Target != nil && v.TimeoutMs > 0
	}
	if v := i.GetEnhancementGrantConfirm(); v != nil {
		c, r := v.Command, v.Reviewed
		if c == nil || r == nil || !intentHash.MatchString(c.ReviewSha256) || c.ProfileId != r.ProfileId || c.ReviewId != r.ReviewId ||
			c.ReviewSha256 != r.ReviewSha256 || c.ExpectedCollectionRevision != r.CollectionRevision || c.ExpectedSlotRevision != r.SlotRevision {
			return false
		}
	}
	if v := i.GetEnhancementGrantRevoke(); v != nil {
		c, r := v.Command, v.ReviewedRecord
		if c == nil || r == nil || !intentHash.MatchString(c.ExpectedRecordSha256) || c.RecordId != r.RecordId || c.ExpectedRecordRevision != r.Revision ||
			c.ExpectedRecordSha256 != r.IdentitySha256 {
			return false
		}
	}
	// All durable mutation variants carry their original typed command and ref.
	// Verify their type and canonical bytes without executing the command.
	wrapper := m.Get(field).Message()
	cmdField := wrapper.Descriptor().Fields().ByName("command")
	refField := wrapper.Descriptor().Fields().ByName("mutation_ref")
	if cmdField == nil || refField == nil || !wrapper.Has(cmdField) || !wrapper.Has(refField) {
		return false
	}
	ref := wrapper.Get(refField).Message().Interface().(*pb.MutationRef)
	command := wrapper.Get(cmdField).Message()
	op := new(pb.ExecuteRequest).ProtoReflect().Descriptor().Fields().ByNumber(protoreflect.FieldNumber(ref.Operation))
	if op == nil || op.Message() != command.Descriptor() {
		return false
	}
	start, end, err := appservice.MutationWindow(ref.LogicalId)
	if err != nil || ref.CreatedUnixMs != i.CreatedUnixMs || ref.CreatedUnixMs != start || ref.ExpiresUnixMs != end {
		return false
	}
	b, err := controlv1.CanonicalMutationPayload(command.Interface())
	return err == nil && ref.PayloadFingerprint == digest(b)
}

func loadIntent(path string) (*pb.TargetOperationIntentDiskRecord, error) {
	f, err := openPrivateFile(path, false)
	if errors.Is(err, os.ErrNotExist) {
		return &pb.TargetOperationIntentDiskRecord{SchemaVersion: 1, Snapshot: &pb.TargetOperationIntentSnapshot{Revision: emptyIntentRevision}}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 40 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) <= sha256.Size || len(data) > limit {
		return nil, errors.New("invalid intent file")
	}
	hash := sha256.Sum256(data[sha256.Size:])
	rec := new(pb.TargetOperationIntentDiskRecord)
	if !bytes.Equal(data[:sha256.Size], hash[:]) || proto.Unmarshal(data[sha256.Size:], rec) != nil || rec.SchemaVersion != 1 ||
		!intentRevision.MatchString(rec.GetSnapshot().GetRevision()) || rec.Snapshot.Revision == emptyIntentRevision ||
		!intentRevision.MatchString(rec.PreviousRevision) || rec.PreviousRevision == rec.Snapshot.Revision {
		return nil, errors.New("invalid intent record")
	}
	if i := rec.Snapshot.Intent; i != nil {
		if !validateIntent(i) || rec.DeletedIntentId != "" || rec.DeletedIntentSha256 != "" {
			return nil, errors.New("invalid stored intent")
		}
	} else if !intentID.MatchString(rec.DeletedIntentId) || !intentHash.MatchString(rec.DeletedIntentSha256) {
		return nil, errors.New("invalid intent tombstone")
	}
	// A preceding rename may have succeeded before directory sync failed.
	return rec, syncDirectory(filepath.Dir(path))
}

// The coordinator owns the directory lock and serializes the compare-and-swap.
// Reading after process death never starts work or silently replaces a bad file.
func (h *Coordinator) targetIntent(q *pb.TargetOperationIntentRequest) (*pb.TargetOperationIntentResponse, error) {
	path := filepath.Join(h.engine.options.DataDir, "target-operation.pb")
	before, err := loadIntent(path)
	if err != nil {
		return nil, failure(pb.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, "pending desktop operation is unreadable")
	}
	current := before.Snapshot
	reply := &pb.TargetOperationIntentResponse{Snapshot: current}
	next := &pb.TargetOperationIntentDiskRecord{SchemaVersion: 1, PreviousRevision: current.Revision, Snapshot: &pb.TargetOperationIntentSnapshot{Revision: "pti1_" + randomHex(16)}}
	switch {
	case q.GetRead():
		return reply, nil
	case q.GetCreate() != nil:
		c := q.GetCreate()
		if !intentRevision.MatchString(c.ExpectedRevision) || !validateIntent(c.Intent) || c.Intent.CreatedUnixMs > time.Now().Add(5*time.Minute).UnixMilli() {
			return nil, invalid("invalid pending desktop operation")
		}
		if current.Intent != nil && c.ExpectedRevision == before.PreviousRevision && proto.Equal(current.Intent, c.Intent) {
			return reply, nil
		}
		if current.Intent != nil || c.ExpectedRevision != current.Revision {
			return nil, conflict("pending operation changed")
		}
		next.Snapshot.Intent = c.Intent
	case q.GetDelete() != nil:
		d := q.GetDelete()
		if !intentRevision.MatchString(d.ExpectedRevision) || d.ExpectedRevision == emptyIntentRevision || !intentID.MatchString(d.ExpectedIntentId) || !intentHash.MatchString(d.ExpectedIntentSha256) {
			return nil, invalid("invalid pending operation reference")
		}
		if current.Intent == nil && before.PreviousRevision == d.ExpectedRevision && before.DeletedIntentId == d.ExpectedIntentId && before.DeletedIntentSha256 == d.ExpectedIntentSha256 {
			return reply, nil
		}
		data, err := (proto.MarshalOptions{Deterministic: true}).Marshal(current.Intent)
		if err != nil || current.Intent == nil || current.Revision != d.ExpectedRevision || current.Intent.IntentId != d.ExpectedIntentId || digest(data) != d.ExpectedIntentSha256 {
			return nil, conflict("pending operation changed")
		}
		next.DeletedIntentId, next.DeletedIntentSha256 = d.ExpectedIntentId, d.ExpectedIntentSha256
	default:
		return nil, invalid("missing pending operation action")
	}
	data, err := (proto.MarshalOptions{Deterministic: true}).Marshal(next)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(data)
	if err := atomicPrivateWrite(path, append(hash[:], data...)); err != nil {
		return nil, failure(pb.ErrorCode_ERROR_CODE_PERSISTENCE_FAILED, "pending operation persistence failed")
	}
	return &pb.TargetOperationIntentResponse{Snapshot: next.Snapshot}, nil
}
