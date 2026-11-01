//go:build (linux && !android) || windows

package desktophost

import (
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
)

var quotaSourceID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

type subscriptionQuota struct {
	Remaining  *int64 `json:"remaining"`
	Total      *int64 `json:"total"`
	Expire     *int64 `json:"expire"`
	CapturedMS int64  `json:"capturedMs"`
}

func parseSubscriptionQuota(header string, captured int64) *subscriptionQuota {
	if len(header) == 0 || len(header) > 4096 {
		return nil
	}
	fields := make(map[string]*int64, 4)
	for part := range strings.SplitSeq(header, ";") {
		name, raw, _ := strings.Cut(part, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		switch name {
		case "upload", "download", "total", "expire":
		default:
			continue
		}
		raw = strings.TrimSpace(raw)
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || raw[0] < '0' || raw[0] > '9' || fields[name] != nil {
			return nil
		}
		fields[name] = &value
	}
	q := &subscriptionQuota{CapturedMS: captured, Total: fields["total"]}
	if up, down := fields["upload"], fields["download"]; up != nil && down != nil && q.Total != nil && *q.Total > 0 {
		remaining := max(0, max(0, *q.Total-*up)-*down)
		q.Remaining = &remaining
	}
	if expire := fields["expire"]; expire != nil && *expire > 0 && *expire <= 8640000000000 {
		q.Expire = expire
	}
	if q.Remaining == nil && q.Expire == nil {
		return nil
	}
	return q
}

// Keyed by the exact Core content lease. A preview binds a staged capture to
// its subscription source. An apply or validated unchanged refresh commits it.
// Coordinator.mu protects all captures, which live only in this process.
type subscriptionQuotas map[string]*quotaCapture
type quotaCapture struct {
	quota                 *subscriptionQuota
	hash, profile, source string
	created, expires      int64 // Zero expiry means Core accepted the capture.
}

func (s subscriptionQuotas) stage(lease *pb.ProfileContentLease, hash string, quota *subscriptionQuota) {
	now := lease.GetCreatedUnixMs()
	maps.DeleteFunc(s, func(_ string, c *quotaCapture) bool { return c.expires != 0 && c.expires <= now })
	token := lease.GetOpaqueToken()
	if len(s) >= 64 && s[token] == nil {
		var oldest string
		for token, c := range s {
			if oldest == "" || c.evictBefore(s[oldest]) {
				oldest = token
			}
		}
		delete(s, oldest)
	}
	s[token] = &quotaCapture{hash: hash, quota: quota, created: now, expires: lease.GetExpiresUnixMs()}
}

func (c *quotaCapture) evictBefore(other *quotaCapture) bool {
	if (c.expires == 0) != (other.expires == 0) {
		return c.expires > 0
	}
	return c.created < other.created
}

func (s subscriptionQuotas) lookup(action, profile, source string) any {
	for token, c := range s {
		if c.profile != profile || (c.source != source && c.hash != source) {
			continue
		}
		switch action {
		case "read":
			if c.expires == 0 && c.source != "" {
				return c.quota
			}
		case "clear":
			delete(s, token)
		}
	}
	if action == "clear" {
		return true
	}
	return nil
}

func (s subscriptionQuotas) forget(profile string) {
	maps.DeleteFunc(s, func(_ string, c *quotaCapture) bool { return c.profile == profile })
}

func (s subscriptionQuotas) observe(r *pb.RequestEnvelope, result *pb.ExecuteResponse) {
	req := r.GetExecute()
	token := r.GetProfileContentLease().GetOpaqueToken()
	c := s[token]
	if c != nil && (c.expires == 0 || c.expires <= time.Now().UnixMilli()) {
		c = nil
	}
	switch {
	case result.GetPreviewProfileUpdate() != nil:
		cmd := req.GetPreviewProfileUpdate().GetCommand()
		profile, source := cmd.GetProfileId(), cmd.GetExpectedSubscriptionSourceId()
		preview := result.GetPreviewProfileUpdate()
		if c == nil || profile == "" || preview.GetProfile().GetId() != profile ||
			source == "" || cmd.GetSubscriptionUrlSha256() != c.hash ||
			(c.profile != "" && (c.profile != profile || c.source != source)) {
			return
		}
		c.profile, c.source = profile, source
		warnings := preview.GetWarnings()
		if c.quota != nil && len(warnings) == 1 && warnings[0] == "subscription_content_unchanged" {
			s.commit(c)
		}
	case result.GetApplyProfileUpdate() != nil:
		cmd := req.GetApplyProfileUpdate().GetCommand()
		profile := result.GetApplyProfileUpdate().GetProfileId()
		if c == nil || cmd.GetSubscriptionUrlSha256() != c.hash || profile == "" {
			return
		}
		if cmd.ProfileId == nil && cmd.NewSubscriptionUrl != "" {
			c.profile, c.source = profile, "" // The lifecycle read supplies the new source ID.
		} else if c.profile != profile || c.source == "" || c.source != cmd.ExpectedSubscriptionSourceId {
			return
		}
		s.commit(c)
	case result.GetGetProfileLifecycle() != nil:
		life := result.GetGetProfileLifecycle()
		if life.ProfileId != req.GetGetProfileLifecycle().GetProfileId() {
			return
		}
		src := life.GetSubscription()
		for key, saved := range s {
			if saved.profile != life.ProfileId || saved.expires != 0 {
				continue
			}
			if saved.hash != src.GetUrlSha256() || src.GetSourceId() == "" || (saved.source != "" && saved.source != src.SourceId) {
				delete(s, key)
			} else {
				saved.source = src.SourceId
			}
		}
	case result.GetDeleteProfile() != nil:
		s.forget(result.GetDeleteProfile().ProfileId)
	case result.GetUpdateProfileSubscription() != nil:
		s.forget(result.GetUpdateProfileSubscription().ProfileId)
	case result.GetPutProfileContent() != nil:
		key := req.GetPutProfileContent().GetRelease().GetLease().GetOpaqueToken()
		if released := s[key]; released != nil && released.expires != 0 {
			delete(s, key)
		}
	}
}

func (s subscriptionQuotas) commit(c *quotaCapture) {
	// Concurrent downloads can finish their previews in a different order.
	for _, old := range s {
		if old.expires == 0 && old.profile == c.profile && old.hash == c.hash &&
			old.source == c.source && old.created > c.created {
			return
		}
	}
	maps.DeleteFunc(s, func(_ string, old *quotaCapture) bool {
		return old.expires == 0 && old.profile == c.profile
	})
	c.expires = 0
}
