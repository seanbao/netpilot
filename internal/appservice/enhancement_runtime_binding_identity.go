package appservice

import (
	"context"
	"encoding/json"
	"time"
)

const (
	enhancementIdentityMaxObjects = 8192
	enhancementIdentityMaxEdges   = 32768
	enhancementIdentityMaxDepth   = 64
	enhancementIdentityMaxMembers = 4096
	enhancementIdentityMaxBytes   = 8 << 20
	enhancementIdentityMaxTime    = 2 * time.Second
)

// The temporary traversal is shared across related roots. Anchors retain only
// each resulting digest; unrelated-root UUIDs never become scope permission.
// Bounds measure traversal and encoded digest work, not whole-process heap.
type enhancementRuntimeIdentityDigester struct {
	ctx       context.Context
	capture   RuntimeEnhancementCapture
	indices   map[string]int
	colors    []uint8
	heights   []int
	digests   []string
	uuidOwner map[string]int
	bytes     int
	deadline  time.Time
}

func newEnhancementRuntimeIdentityDigester(ctx context.Context, capture RuntimeEnhancementCapture) (*enhancementRuntimeIdentityDigester, error) {
	deadline := time.Now().Add(enhancementIdentityMaxTime)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(capture.Objects) > enhancementIdentityMaxObjects || len(capture.Roots) > enhancementIdentityMaxObjects ||
		capture.ObjectCount != uint32(len(capture.Objects)) {
		return nil, ErrRuntimeEnhancementBinding
	}
	d := &enhancementRuntimeIdentityDigester{ctx: ctx, capture: capture, indices: make(map[string]int, len(capture.Objects)),
		colors: make([]uint8, len(capture.Objects)), heights: make([]int, len(capture.Objects)), digests: make([]string, len(capture.Objects)),
		uuidOwner: make(map[string]int), deadline: deadline}
	edges := 0
	for i, row := range capture.Objects {
		if err := d.current(); err != nil {
			return nil, err
		}
		if !runtimeCatalogBoundedText(row.ObjectID, 64) || len(row.EffectiveMembers) > enhancementIdentityMaxMembers {
			return nil, ErrRuntimeEnhancementBinding
		}
		if _, duplicate := d.indices[row.ObjectID]; duplicate {
			return nil, ErrRuntimeEnhancementBinding
		}
		d.indices[row.ObjectID] = i
		edges += len(row.EffectiveMembers)
		if row.EmptyFallbackID != "" {
			edges++
		}
		if row.DialerObjectID != "" {
			edges++
		}
		if edges > enhancementIdentityMaxEdges {
			return nil, ErrRuntimeEnhancementBinding
		}
	}
	return d, nil
}

func (d *enhancementRuntimeIdentityDigester) current() error {
	if err := d.ctx.Err(); err != nil {
		return err
	}
	if !time.Now().Before(d.deadline) {
		return ErrRuntimeEnhancementBinding
	}
	return nil
}

func (d *enhancementRuntimeIdentityDigester) visit(id string, depth int) (string, int, error) {
	if err := d.current(); err != nil {
		return "", 0, err
	}
	i, exists := d.indices[id]
	if !exists || depth > enhancementIdentityMaxDepth || d.colors[i] == 1 {
		return "", 0, ErrRuntimeEnhancementBinding
	}
	if d.colors[i] == 2 {
		if depth+d.heights[i] > enhancementIdentityMaxDepth {
			return "", 0, ErrRuntimeEnhancementBinding
		}
		return d.digests[i], d.heights[i], nil
	}
	row := d.capture.Objects[i]
	if !row.Complete || !enhancementRuntimeIdentity(row.RuntimeIdentity) || !runtimeCatalogBoundedText(row.Name, 512) ||
		!runtimeCatalogBoundedText(row.Kind, 128) {
		return "", 0, ErrRuntimeEnhancementBinding
	}
	if previous, duplicate := d.uuidOwner[row.RuntimeIdentity]; duplicate && previous != i {
		return "", 0, ErrRuntimeEnhancementBinding
	}
	d.uuidOwner[row.RuntimeIdentity] = i
	d.colors[i] = 1
	maximum := 0
	child := func(id string) (string, error) {
		if id == "" {
			return "", nil
		}
		digest, height, err := d.visit(id, depth+1)
		if err == nil {
			maximum = max(maximum, height+1)
		}
		return digest, err
	}
	members := make([]string, 0, len(row.EffectiveMembers))
	for _, id := range row.EffectiveMembers {
		if id == "" {
			return "", 0, ErrRuntimeEnhancementBinding
		}
		digest, err := child(id)
		if err != nil {
			return "", 0, err
		}
		members = append(members, digest)
	}
	fallback, err := child(row.EmptyFallbackID)
	if err != nil {
		return "", 0, err
	}
	dialer, err := child(row.DialerObjectID)
	if err != nil {
		return "", 0, err
	}
	const domain = "netpilot-native-reachable-identity-v1"
	// JSON may expand any scalar byte into a six-byte escape. Hashes are
	// exactly 71 plain ASCII bytes; include quotes and each array comma. The
	// fixed reserve exceeds all field names, delimiters and scalar quotes.
	// Refuse before Marshal allocates an output larger than remaining work.
	encodedBound := 512 + 6*(len(domain)+len(row.Name)+len(row.Kind)+len(row.RuntimeIdentity)) + len(members)*74 + len(fallback) + len(dialer)
	if encodedBound > enhancementIdentityMaxBytes-d.bytes {
		return "", 0, ErrRuntimeEnhancementBinding
	}
	if err := d.current(); err != nil {
		return "", 0, err
	}
	encoded, err := json.Marshal(struct {
		Domain, Name, Kind, UUID string
		Members                  []string
		Fallback, Dialer         string
	}{domain, row.Name, row.Kind, row.RuntimeIdentity, members, fallback, dialer})
	if err != nil || len(encoded) > enhancementIdentityMaxBytes-d.bytes {
		return "", 0, ErrRuntimeEnhancementBinding
	}
	if err := d.current(); err != nil {
		return "", 0, err
	}
	d.bytes += len(encoded)
	d.colors[i], d.heights[i], d.digests[i] = 2, maximum, "sha256:"+sha256Hex(encoded)
	if err := d.current(); err != nil {
		return "", 0, err
	}
	return d.digests[i], maximum, nil
}
