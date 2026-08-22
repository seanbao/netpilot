package resource

import (
	"errors"
	"time"

	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/profile/cachefile"
)

// HTTPReceipt belongs to one completed read. Request-start KV preimages and
// response fields are private, so another read cannot replace their pairing.
// A caller must validate its body/hash/parser before staging this receipt.
type HTTPReceipt struct {
	url, subscriptionName, etag, subscriptionInfo   string
	status                                          int
	hash                                            utils.HashType
	at                                              time.Time
	etagEnabled, etagCaptured, subscriptionCaptured bool
	etagExpected, subscriptionExpected              cachefile.ResourceEffectSnapshot
}

func (r *HTTPReceipt) URL() string {
	if r == nil {
		return ""
	}
	return r.url
}
func (r *HTTPReceipt) Status() int {
	if r == nil {
		return 0
	}
	return r.status
}
func (r *HTTPReceipt) BodyHash() utils.HashType {
	if r == nil {
		return utils.HashType{}
	}
	return r.hash
}
func (r *HTTPReceipt) SubscriptionInfo() string {
	if r == nil {
		return ""
	}
	return r.subscriptionInfo
}

// StageHTTPReceipt only keeps an accepted complete HTTP 2xx or conditional 304
// response. It does not perform I/O. Capture happened before the request.
func StageHTTPReceipt(batch *cachefile.ResourceEffectsBatch, r *HTTPReceipt) error {
	if r == nil {
		return nil
	}
	if (r.status < 200 || r.status >= 300) && r.status != 304 {
		return errors.New("unaccepted HTTP resource receipt")
	}
	if r.etagEnabled && r.etagCaptured && r.status != 304 {
		if err := batch.StageETagWithHash(r.etagExpected, cachefile.EtagWithHash{Hash: r.hash, ETag: r.etag, Time: r.at}); err != nil {
			return err
		}
	}
	if r.subscriptionInfo != "" && r.subscriptionCaptured {
		return batch.StageSubscriptionInfo(r.subscriptionExpected, r.subscriptionInfo)
	}
	return nil
}

func (r *HTTPReceipt) HasEffects() bool {
	return r != nil && ((r.etagEnabled && r.etagCaptured && r.status != 304) || (r.subscriptionInfo != "" && r.subscriptionCaptured))
}
