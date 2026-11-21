//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func stage(ctx context.Context, s *appservice.Service, data []byte) (*pb.ProfileContentLease, error) {
	t := time.Now()
	l := model.ProfileContentLease{OpaqueToken: randomHex(32), CreatedUnixMS: t.UnixMilli(), ExpiresUnixMS: t.Add(10 * time.Minute).UnixMilli(), Descriptor: model.ProfileContentDescriptor{ContentSizeBytes: uint64(len(data)), ContentSHA256: digest(data)}}
	if _, err := s.BeginProfileContent(ctx, l, t); err != nil {
		return nil, err
	}
	complete := false
	defer func() {
		if !complete {
			_, _ = s.ReleaseProfileContent(context.Background(), l, time.Now())
		}
	}()
	for offset := 0; offset < len(data); {
		chunk := data[offset:min(offset+appservice.MaxProfileContentChunkBytes, len(data))]
		if _, err := s.AppendProfileContent(ctx, l, uint64(offset), chunk, digest(chunk), time.Now()); err != nil {
			return nil, err
		}
		offset += len(chunk)
	}
	if _, err := s.FinalizeProfileContent(ctx, l, time.Now()); err != nil {
		return nil, err
	}
	complete = true
	return &pb.ProfileContentLease{OpaqueToken: &l.OpaqueToken, CreatedUnixMs: &l.CreatedUnixMS, ExpiresUnixMs: &l.ExpiresUnixMS, Descriptor_: &pb.ProfileContentDescriptor{ContentSizeBytes: &l.Descriptor.ContentSizeBytes, ContentSha256: &l.Descriptor.ContentSHA256}}, nil
}

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("profile size is outside the supported range")
	}
	return data, nil
}

var excludedPublic = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32")}

func permittedAddress(a netip.Addr, lan bool) bool {
	if !a.IsValid() || a.Is4In6() || a.Zone() != "" {
		return false
	}
	if lan {
		return a.IsPrivate() && !netip.MustParsePrefix("fd00:ec2::/32").Contains(a) && !netip.MustParsePrefix("fd20:ce::/32").Contains(a)
	}
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a) {
		return false
	}
	for _, p := range excludedPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

const subscriptionFetchTimeout = 20 * time.Second

type subscriptionDialDeadline struct{}

func fetchClient(lan bool) *http.Client {
	var d net.Dialer
	tr := &http.Transport{
		DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10,
		ResponseHeaderTimeout: 10 * time.Second,
		DialTLSContext:        subscriptionTLSDialer(lan, net.DefaultResolver.LookupNetIP, d.DialContext, nil),
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New("subscription requires HTTPS")
		},
	}
	return &http.Client{Transport: tr, Timeout: subscriptionFetchTimeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || lan && !strings.EqualFold(r.URL.Host, via[0].URL.Host) {
			return errors.New("subscription redirect rejected")
		}
		_, err := appservice.DesktopSubscriptionSource(r.URL.String(), lan)
		return err
	}}
}

func subscriptionTLSDialer(lan bool, lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error), roots *x509.CertPool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil || port != "443" {
			return nil, errors.New("invalid subscription endpoint")
		}
		// net/http detaches dial contexts from request deadlines. Keep the
		// original budget across DNS resolution and redirects.
		deadline, ok := ctx.Value(subscriptionDialDeadline{}).(time.Time)
		if !ok {
			deadline = time.Now().Add(subscriptionFetchTimeout)
		}
		ctx, cancel := context.WithDeadline(ctx, deadline)
		defer cancel()
		ips, err := lookup(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, errors.New("subscription DNS unavailable")
		}
		config := &tls.Config{ServerName: host, RootCAs: roots}
		return dialSubscriptionIPs(ctx, ips, lan, network, port, func(attempt context.Context, network, pinned string) (net.Conn, error) {
			conn, err := dial(attempt, network, pinned)
			if err != nil {
				return nil, err
			}
			secure := tls.Client(conn, config)
			if err := secure.HandshakeContext(attempt); err != nil {
				conn.Close()
				return nil, err
			}
			return secure, nil
		})
	}
}

// Preserve resolver order within each family and validate the entire answer
// before dialing any of its pinned addresses.
func dialSubscriptionIPs(ctx context.Context, ips []netip.Addr, lan bool, network, port string,
	dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	var first, other []netip.Addr
	for _, ip := range ips {
		ip = ip.Unmap()
		if !permittedAddress(ip, lan) {
			return nil, errors.New("subscription address outside selected scope")
		}
		if ip.Is4() == ips[0].Unmap().Is4() {
			first = append(first, ip)
		} else {
			other = append(other, ip)
		}
	}
	deadline, _ := ctx.Deadline()
	for len(first)+len(other) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		budget := min(time.Until(deadline)/time.Duration(len(first)+len(other)), 5*time.Second)
		attempt, cancel := context.WithTimeout(ctx, budget)
		conn, err := dial(attempt, network, net.JoinHostPort(first[0].String(), port))
		cancel()
		if err == nil {
			return conn, nil
		}
		first = first[1:]
		if len(other) > 0 {
			first, other = other, first
		}
	}
	return nil, errors.New("subscription connection failed")
}

// Called with the lifecycle lock. Only the Core staging transaction needs it.
func (h *Coordinator) fetchSubscription(ctx context.Context, q *pb.FetchProfileSubscriptionRequest) (*pb.FetchProfileSubscriptionResponse, error) {
	src, err := appservice.DesktopSubscriptionSource(q.Url, q.TrustedLanHttps)
	if err != nil || src.URLSHA256 != q.ExpectedUrlSha256 {
		return nil, invalid("invalid subscription source or fingerprint")
	}
	service := appservice.DefaultService()
	client := h.subscriptionClient(q.TrustedLanHttps)
	h.mu.Unlock()
	data, quota, err := downloadSubscription(ctx, client, q.Url)
	h.mu.Lock()
	if deadline, ok := ctx.Deadline(); ctx.Err() != nil || (ok && !time.Now().Before(deadline)) {
		return nil, failure(pb.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED, "subscription deadline elapsed")
	}
	if h.closed || service != appservice.DefaultService() {
		return nil, unavailable("desktop Core changed during subscription download")
	}
	if err != nil {
		return nil, err
	}
	lease, err := stage(ctx, service, data)
	if err != nil {
		return nil, err
	}
	h.quotas.stage(lease, src.URLSHA256, quota)
	return &pb.FetchProfileSubscriptionResponse{Lease: lease, SourceUrlSha256: src.URLSHA256}, nil
}

func downloadSubscription(ctx context.Context, client *http.Client, url string) ([]byte, *subscriptionQuota, error) {
	deadline, ok := ctx.Deadline()
	if limit := time.Now().Add(subscriptionFetchTimeout); !ok || limit.Before(deadline) {
		deadline = limit
	}
	ctx = context.WithValue(ctx, subscriptionDialDeadline{}, deadline)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, invalid("invalid subscription URL")
	}
	version, _, _ := strings.Cut(buildVersion(), "+")
	req.Header.Set("User-Agent", "NetPilot/"+version+" mihomo")
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return nil, nil, unavailable("subscription fetch failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, unavailable("subscription server did not return a profile")
	}
	data, err := readBounded(res.Body, appservice.MaxProfileContentBytes)
	if err != nil {
		return nil, nil, invalid("subscription exceeds content budget or is empty")
	}
	var quota *subscriptionQuota
	if headers := res.Header.Values("Subscription-Userinfo"); len(headers) == 1 {
		quota = parseSubscriptionQuota(headers[0], time.Now().UnixMilli())
	}
	return data, quota, nil
}
func permission() *pb.NotificationPermissionStatusResponse {
	return &pb.NotificationPermissionStatusResponse{Required: proto.Bool(false), Requested: proto.Bool(false), Granted: proto.Bool(false), PermanentlyDenied: proto.Bool(false)}
}

type activityRecord struct {
	ref     *pb.ActivityRequestRef
	receipt *pb.ActivityRequestReceipt
	file    *pb.PickedProfileFile
	cancel  context.CancelFunc
}

var noncePattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (h *Coordinator) activityRequest(ctx context.Context, e *pb.ExecuteRequest, op pb.Operation) (*pb.ExecuteResponse, error) {
	var ref *pb.ActivityRequestRef
	begin := false
	ttl := 2 * time.Minute
	if op == 207 {
		q := e.GetEnsureNotificationPermission()
		begin = q.GetBegin() != nil
		if begin {
			ref = q.GetBegin().Ref
		} else {
			ref = q.GetQuery().GetRef()
		}
	} else {
		ttl = 5 * time.Minute
		q := e.GetPickProfileFile()
		begin = q.GetBegin() != nil
		if begin {
			ref = q.GetBegin().Ref
		} else {
			ref = q.GetQuery().GetRef()
		}
	}
	now := time.Now().UnixMilli()
	prefix := fmt.Sprintf("a1:%d:%d:%d:", op, ref.GetCreatedUnixMs(), ref.GetExpiresUnixMs())
	nonce, ok := strings.CutPrefix(ref.GetLogicalId(), prefix)
	if !ok || !noncePattern.MatchString(nonce) || nonce == strings.Repeat("0", 32) || ref.GetOperation() != op || ref.GetPayloadFingerprint() != digest([]byte("{}")) || ref.GetCreatedUnixMs() <= 0 || ref.GetCreatedUnixMs() > now+120000 || ref.GetExpiresUnixMs() <= ref.GetCreatedUnixMs() || ref.GetExpiresUnixMs()-ref.GetCreatedUnixMs() > ttl.Milliseconds() {
		return nil, invalid("invalid desktop activity reference")
	}
	for id, v := range h.activity {
		if v.ref.GetExpiresUnixMs() <= now {
			if v.cancel != nil {
				v.cancel()
			}
			delete(h.activity, id)
		}
	}
	a := h.activity[ref.GetLogicalId()]
	replayed := a != nil
	if a == nil {
		a = &activityRecord{ref: ref, receipt: &pb.ActivityRequestReceipt{Ref: ref, UpdatedUnixMs: proto.Int64(now)}}
		switch {
		case ref.GetExpiresUnixMs() <= now:
			a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_EXPIRED.Enum()
			a.receipt.TerminalUnixMs = proto.Int64(now)
		case !begin:
			return nil, failure(pb.ErrorCode_ERROR_CODE_NOT_FOUND, "unknown desktop activity")
		case len(h.activity) >= 128:
			return nil, unavailable("desktop activity capacity reached")
		case op == 207:
			a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_COMPLETED.Enum()
			a.receipt.TerminalUnixMs = proto.Int64(now)
			h.activity[ref.GetLogicalId()] = a
		default:
			for _, active := range h.activity {
				if active.cancel != nil {
					return nil, conflict("a file picker is already open")
				}
			}
			a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_PENDING.Enum()
			h.activity[ref.GetLogicalId()] = a
			pickerCtx, cancel := context.WithDeadline(context.Background(), time.UnixMilli(ref.GetExpiresUnixMs()))
			a.cancel = cancel
			service := appservice.DefaultService()
			h.workers.Add(1)
			go func() { defer h.workers.Done(); defer cancel(); h.finishPicker(pickerCtx, service, a) }()
		}
	}
	receipt := proto.CloneOf(a.receipt)
	receipt.Replayed = proto.Bool(replayed)
	out := new(pb.ExecuteResponse)
	if op == 207 {
		res := &pb.EnsureNotificationPermissionResponse{Receipt: receipt}
		if receipt.GetState() == pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_EXPIRED {
			res.Outcome = &pb.EnsureNotificationPermissionResponse_Expired{Expired: &pb.ActivityRequestExpired{ExpiredUnixMs: receipt.TerminalUnixMs}}
		} else {
			res.Outcome = &pb.EnsureNotificationPermissionResponse_Completed{Completed: permission()}
		}
		out.Result = &pb.ExecuteResponse_EnsureNotificationPermission{EnsureNotificationPermission: res}
	} else {
		res := &pb.PickProfileFileResponse{Receipt: receipt}
		switch receipt.GetState() {
		case pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_COMPLETED:
			res.Outcome = &pb.PickProfileFileResponse_Completed{Completed: a.file}
		case pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_CANCELLED:
			res.Outcome = &pb.PickProfileFileResponse_Cancelled{Cancelled: &pb.ActivityRequestCancelled{Reason: proto.String("user_cancelled")}}
		case pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_EXPIRED:
			res.Outcome = &pb.PickProfileFileResponse_Expired{Expired: &pb.ActivityRequestExpired{ExpiredUnixMs: receipt.TerminalUnixMs}}
		}
		out.Result = &pb.ExecuteResponse_PickProfileFile{PickProfileFile: res}
	}
	return out, nil
}
func (h *Coordinator) finishPicker(ctx context.Context, s *appservice.Service, a *activityRecord) {
	path, err := h.pick(ctx)
	var picked *pb.PickedProfileFile
	if err == nil && path != "" {
		var f *os.File
		st, statErr := os.Stat(path)
		if statErr != nil || !st.Mode().IsRegular() {
			err = errors.New("invalid profile file")
		} else {
			f, err = os.Open(path)
		}
		if err == nil {
			defer f.Close()
			var data []byte
			data, err = readBounded(f, appservice.MaxProfileTransferBytes)
			if err == nil {
				var l *pb.ProfileContentLease
				l, err = stage(ctx, s, data)
				picked = &pb.PickedProfileFile{SourceName: proto.String(filepath.Base(path)), ContentLease: l}
			}
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	a.cancel = nil
	a.file = picked
	a.receipt.UpdatedUnixMs = proto.Int64(time.Now().UnixMilli())
	a.receipt.TerminalUnixMs = a.receipt.UpdatedUnixMs
	switch {
	case err != nil:
		a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_FAILED.Enum()
		a.receipt.TerminalError = &pb.StructuredError{Code: pb.ErrorCode_ERROR_CODE_UNAVAILABLE, Origin: pb.ErrorOrigin_ERROR_ORIGIN_PLATFORM_HOST, Message: "file selection or staging failed"}
	case path == "":
		a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_CANCELLED.Enum()
	default:
		a.receipt.State = pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_COMPLETED.Enum()
	}
}
