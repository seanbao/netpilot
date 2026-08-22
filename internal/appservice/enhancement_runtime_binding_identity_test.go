package appservice

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func enhancementRuntimeIdentityTestCapture(count int) RuntimeEnhancementCapture {
	c := RuntimeEnhancementCapture{ObjectCount: uint32(count), Objects: make([]RuntimeEnhancementObject, count)}
	for i := range c.Objects {
		c.Objects[i] = RuntimeEnhancementObject{ObjectID: fmt.Sprintf("n%d", i), Name: fmt.Sprintf("leaf-%d", i), Kind: "Direct", Complete: true,
			RuntimeIdentity: fmt.Sprintf("rn1:%032x", i+1), EffectiveMembers: []string{}}
	}
	return c
}

func TestEnhancementRuntimeIdentityDigestOrderDAGAndObjectIDsAreNotConsent(t *testing.T) {
	c := enhancementRuntimeIdentityTestCapture(3)
	c.Objects[0].EffectiveMembers = []string{"n1", "n2", "n1"}
	d, err := newEnhancementRuntimeIdentityDigester(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	first, depth, err := d.visit("n0", 0)
	if err != nil || depth != 1 || !validConfigurationRevision(first) {
		t.Fatal("shared DAG identity traversal failed", err)
	}
	priorBytes := d.bytes
	if again, _, err := d.visit("n0", 0); err != nil || again != first || d.bytes != priorBytes {
		t.Fatal("shared DAG was expanded or charged repeatedly", err)
	}
	c.Objects[0].EffectiveMembers = []string{"n2", "n1", "n1"}
	d, _ = newEnhancementRuntimeIdentityDigester(context.Background(), c)
	reordered, _, err := d.visit("n0", 0)
	if err != nil || reordered == first {
		t.Fatal("ordered native edges were treated as an unordered set", err)
	}
	c.Objects[0].EffectiveMembers = []string{"n1", "n2", "n1"}
	c.Objects[0].ObjectID, c.Objects[1].ObjectID, c.Objects[2].ObjectID = "r0", "r1", "r2"
	c.Objects[0].EffectiveMembers = []string{"r1", "r2", "r1"}
	d, _ = newEnhancementRuntimeIdentityDigester(context.Background(), c)
	renumbered, _, err := d.visit("r0", 0)
	if err != nil || renumbered != first {
		t.Fatal("transient capture enumeration IDs became object identity/consent", err)
	}
}

func TestEnhancementRuntimeIdentityDigestBoundsAndCancellation(t *testing.T) {
	for _, reason := range []string{"object_limit", "root_limit", "count_mismatch", "duplicate_id", "unknown_edge", "cycle", "depth", "cached_height_depth", "edge_limit", "member_limit", "duplicate_uuid", "unknown_uuid", "incomplete", "encoded_work", "deadline", "cancelled"} {
		t.Run(reason, func(t *testing.T) {
			ctx := context.Background()
			c := enhancementRuntimeIdentityTestCapture(2)
			c.Objects[0].EffectiveMembers = []string{"n1"}
			switch reason {
			case "object_limit":
				c = enhancementRuntimeIdentityTestCapture(enhancementIdentityMaxObjects + 1)
			case "root_limit":
				c.Roots = make([]RuntimeEnhancementRoot, enhancementIdentityMaxObjects+1)
			case "count_mismatch":
				c.ObjectCount++
			case "duplicate_id":
				c.Objects[1].ObjectID = c.Objects[0].ObjectID
			case "unknown_edge":
				c.Objects[0].EffectiveMembers = []string{"missing"}
			case "cycle":
				c.Objects[1].DialerObjectID = "n0"
			case "depth":
				c = enhancementRuntimeIdentityTestCapture(enhancementIdentityMaxDepth + 2)
				for i := 0; i < len(c.Objects)-1; i++ {
					c.Objects[i].DialerObjectID = c.Objects[i+1].ObjectID
				}
			case "edge_limit":
				c = enhancementRuntimeIdentityTestCapture(10)
				for i := range c.Objects {
					c.Objects[i].EffectiveMembers = make([]string, enhancementIdentityMaxMembers)
				}
			case "member_limit":
				c.Objects[0].EffectiveMembers = make([]string, enhancementIdentityMaxMembers+1)
			case "duplicate_uuid":
				c.Objects[1].RuntimeIdentity = c.Objects[0].RuntimeIdentity
			case "unknown_uuid":
				c.Objects[1].RuntimeIdentity = ""
			case "incomplete":
				c.Objects[1].Complete = false
			case "encoded_work":
				c.Objects[0].Name = strings.Repeat("a", 512)
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			d, err := newEnhancementRuntimeIdentityDigester(ctx, c)
			if err == nil {
				if reason == "deadline" {
					d.deadline = time.Now().Add(-time.Nanosecond)
				}
				if reason == "encoded_work" {
					d.bytes = enhancementIdentityMaxBytes - 1
				}
				if reason == "cached_height_depth" {
					if _, _, err := d.visit("n0", 0); err != nil {
						t.Fatal(err)
					}
					_, _, err = d.visit("n0", enhancementIdentityMaxDepth)
				} else {
					_, _, err = d.visit("n0", 0)
				}
			}
			if err == nil {
				t.Fatal("unbounded, ambiguous or cancelled native identity graph was accepted")
			}
		})
	}
}

func TestEnhancementRuntimeIdentityDigestAcceptsExactDepthBoundAndRejectsPreMarshalBudget(t *testing.T) {
	c := enhancementRuntimeIdentityTestCapture(enhancementIdentityMaxDepth + 1)
	for i := 0; i < len(c.Objects)-1; i++ {
		c.Objects[i].DialerObjectID = c.Objects[i+1].ObjectID
	}
	d, err := newEnhancementRuntimeIdentityDigester(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if _, height, err := d.visit("n0", 0); err != nil || height != enhancementIdentityMaxDepth {
		t.Fatal("exact native identity depth bound was rejected", err, height)
	}
	leaf := enhancementRuntimeIdentityTestCapture(1)
	leaf.Objects[0].Name = strings.Repeat("<", 512)
	d, err = newEnhancementRuntimeIdentityDigester(context.Background(), leaf)
	if err != nil {
		t.Fatal(err)
	}
	// Enough room for most small leaves, but not this scalar's worst-case
	// escaping. The preflight must reject without charging/retaining output.
	d.bytes = enhancementIdentityMaxBytes - 512
	before := d.bytes
	if _, _, err := d.visit("n0", 0); err == nil || d.bytes != before || d.digests[0] != "" || d.colors[0] == 2 {
		t.Fatal("over-budget JSON was encoded/charged before rejection", err)
	}
}
