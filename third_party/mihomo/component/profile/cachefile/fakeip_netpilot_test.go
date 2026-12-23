package cachefile

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/metacubex/bbolt"
)

// An interrupted old two-write allocation can leave either half, or an
// allocator marker with the same spelling as a legal single-label host.
func TestFakeIPJoinedMigrationFailureAndReplacement(t *testing.T) {
	for _, cidr := range []string{"198.18.0.0/24", "2001:db8::/120"} {
		t.Run(cidr, func(t *testing.T) {
			c := newResourceEffectsTestCache(t)
			s := c.FakeIpStore()
			prefix := netip.MustParsePrefix(cidr)
			if prefix.Addr().Is6() {
				s = c.FakeIpStore6()
			}
			a := prefix.Addr().Next().Next().Next().Next()
			b, other := a.Next(), a.Next().Next()
			if err := c.DB.Update(func(tx *bbolt.Tx) error {
				bucket, err := tx.CreateBucket(s.legacy)
				if err != nil {
					return err
				}
				for _, pair := range [][2][]byte{
					{[]byte("kept.example"), a.AsSlice()}, {a.AsSlice(), []byte("kept.example")},
					{b.AsSlice(), []byte("half.example")}, {[]byte("half.example"), other.AsSlice()},
					{other.AsSlice(), []byte{}},
				} {
					if err = bucket.Put(pair[0], pair[1]); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			joined := func() {
				t.Helper()
				if ip, ok := s.GetByHost("kept.example"); !ok || ip != a {
					t.Fatal("lost good forward allocation")
				}
				if host, ok := s.GetByIP(a); !ok || host != "kept.example" {
					t.Fatal("lost good reverse allocation")
				}
				if _, ok := s.GetByIP(b); ok {
					t.Fatal("accepted orphan reverse")
				}
				if _, ok := s.GetByHost("half.example"); ok {
					t.Fatal("accepted orphan forward")
				}
			}
			joined()
			if s.Offset(prefix) != a {
				t.Fatal("missing legacy cursor did not recover last verified pair")
			}
			checkBuckets := func(legacy bool) {
				t.Helper()
				if err := c.DB.View(func(tx *bbolt.Tx) error {
					if (tx.Bucket(s.legacy) != nil) != legacy || (tx.Bucket(s.bucketName) != nil) == legacy {
						t.Error("partial migration")
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Bind(prefix, "", a); err == nil {
				t.Fatal("accepted empty key")
			}
			// bbolt rejects the oversized forward key after the reverse write.
			if err := s.Bind(prefix, strings.Repeat("x", 1<<16), a); err == nil {
				t.Fatal("missing real bbolt failure")
			}
			checkBuckets(true)
			joined()
			if err := s.Bind(prefix, "key-offset-fake-ip", other); err != nil {
				t.Fatal(err)
			}
			checkBuckets(false)
			joined()
			if s.Offset(prefix) != other {
				t.Fatal("cursor not committed")
			}
			if err := s.Bind(prefix, "key-cycle-fake-ip", a); err != nil {
				t.Fatal(err)
			}
			if ip, ok := s.GetByHost("key-offset-fake-ip"); !ok || ip != other {
				t.Fatal("metadata alias")
			}
			if _, ok := s.GetByHost("kept.example"); ok {
				t.Fatal("recycled host still points to reassigned address")
			}
			if err := s.Bind(prefix, "key-cycle-fake-ip", b); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.GetByIP(a); ok {
				t.Fatal("rebound host retained its stale reverse")
			}
			if err := s.Bind(prefix, strings.Repeat("x", 1<<16), b); err == nil {
				t.Fatal("expected update rejection")
			}
			if ip, ok := s.GetByHost("key-cycle-fake-ip"); !ok || ip != b || s.Offset(prefix) != b {
				t.Fatal("rollback lost committed association")
			}
			if err := s.FlushFakeIP(); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.GetByIP(b); ok || s.Offset(prefix).IsValid() {
				t.Fatal("flush left persisted pair or cursor")
			}
		})
	}
}
