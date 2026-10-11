package statistic

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	"github.com/metacubex/mihomo/common/buf"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"

	"github.com/gofrs/uuid/v5"
)

var ErrUnderlayChanged = errors.New("underlay changed during dial")

// A cutover and tracker publication are ordered; socket I/O never holds this lock.
var underlay struct {
	sync.RWMutex
	generation atomic.Uint64
}

func UnderlayGeneration() uint64 { return underlay.generation.Load() }

func AdvanceUnderlayGeneration() uint64 {
	underlay.Lock()
	defer underlay.Unlock()
	return underlay.generation.Add(1)
}

func publishOnDialUnderlay(manager *Manager, tracker Tracker) bool {
	generation := tracker.Info().Metadata.UnderlayGeneration
	if generation != 0 {
		underlay.RLock()
		defer underlay.RUnlock()
		if generation != UnderlayGeneration() {
			return false
		}
	}
	manager.Join(tracker)
	return true
}

type Tracker interface {
	ID() string
	Close() error
	Info() *TrackerInfo
	C.Connection
}

type TrackerInfo struct {
	UUID            uuid.UUID        `json:"id"`
	Metadata        *C.Metadata      `json:"metadata"`
	UploadTotal     atomic.Int64     `json:"upload"`
	DownloadTotal   atomic.Int64     `json:"download"`
	Start           time.Time        `json:"start"`
	ClosedAt        *time.Time       `json:"closedAt,omitempty"`
	Chain           C.Chain          `json:"chains"`
	ProviderChain   C.Chain          `json:"providerChains"`
	Rule            string           `json:"rule"`
	RulePayload     string           `json:"rulePayload"`
	TransferWindows []TransferWindow `json:"transferWindows,omitempty"`
	transfer        *transferSampler
	monitorEpoch    uint64
}

type tcpTracker struct {
	C.Conn `json:"-"`
	*TrackerInfo
	manager *Manager

	traffic trackerTraffic
}

func (tt *tcpTracker) ID() string {
	return tt.UUID.String()
}

func (tt *tcpTracker) Info() *TrackerInfo {
	return tt.TrackerInfo
}

func (tt *tcpTracker) Read(b []byte) (int, error) {
	n, err := tt.Conn.Read(b)
	download := int64(n)
	tt.traffic.downloaded(download)
	tt.DownloadTotal.Add(download)
	return n, err
}

func (tt *tcpTracker) ReadBuffer(buffer *buf.Buffer) (err error) {
	err = tt.Conn.ReadBuffer(buffer)
	download := int64(buffer.Len())
	tt.traffic.downloaded(download)
	tt.DownloadTotal.Add(download)
	return
}

func (tt *tcpTracker) UnwrapReader() (io.Reader, []N.CountFunc) {
	return tt.Conn, []N.CountFunc{func(download int64) {
		tt.traffic.downloaded(download)
		tt.DownloadTotal.Add(download)
	}}
}

func (tt *tcpTracker) Write(b []byte) (int, error) {
	n, err := tt.Conn.Write(b)
	upload := int64(n)
	tt.traffic.uploaded(upload)
	tt.UploadTotal.Add(upload)
	return n, err
}

func (tt *tcpTracker) WriteBuffer(buffer *buf.Buffer) (err error) {
	upload := int64(buffer.Len())
	err = tt.Conn.WriteBuffer(buffer)
	tt.traffic.uploaded(upload)
	tt.UploadTotal.Add(upload)
	return
}

func (tt *tcpTracker) UnwrapWriter() (io.Writer, []N.CountFunc) {
	return tt.Conn, []N.CountFunc{func(upload int64) {
		tt.traffic.uploaded(upload)
		tt.UploadTotal.Add(upload)
	}}
}

func (tt *tcpTracker) Close() error {
	tt.manager.Leave(tt)
	return tt.Conn.Close()
}

func (tt *tcpTracker) Upstream() any {
	return tt.Conn
}

func NewTCPTracker(conn C.Conn, manager *Manager, metadata *C.Metadata, rule C.Rule, uploadTotal int64, downloadTotal int64, pushToManager bool) *tcpTracker {
	epoch := manager.monitor.epoch.Load()
	metadata.RemoteDst = conn.RemoteDestination()

	t := &tcpTracker{
		Conn:    conn,
		manager: manager,
		TrackerInfo: &TrackerInfo{
			UUID:          utils.NewUUIDV4(),
			Start:         time.Now(),
			Metadata:      cloneTrackerMetadata(metadata),
			Chain:         append(C.Chain(nil), conn.Chains()...),
			ProviderChain: append(C.Chain(nil), conn.ProviderChains()...),
			Rule:          "",
			UploadTotal:   atomic.NewInt64(uploadTotal),
			DownloadTotal: atomic.NewInt64(downloadTotal),
			monitorEpoch:  epoch,
		},
	}
	t.traffic = manager.trackTraffic(t.Chain, pushToManager, epoch)
	t.traffic.uploaded(uploadTotal)
	t.traffic.downloaded(downloadTotal)

	if rule != nil {
		t.TrackerInfo.Rule = rule.RuleType().String()
		t.TrackerInfo.RulePayload = rule.Payload()
	}

	t.transfer = newTransferSampler(t.Start, uploadTotal, downloadTotal)
	if !publishOnDialUnderlay(manager, t) {
		_ = conn.Close()
		return nil
	}
	return t
}

type udpTracker struct {
	C.PacketConn `json:"-"`
	*TrackerInfo
	manager     *Manager
	association C.PacketConn

	traffic trackerTraffic
}

func (ut *udpTracker) ID() string {
	return ut.UUID.String()
}

func (ut *udpTracker) Info() *TrackerInfo {
	return ut.TrackerInfo
}

func (ut *udpTracker) ReadFrom(b []byte) (int, net.Addr, error) {
	n, addr, err := ut.PacketConn.ReadFrom(b)
	download := int64(n)
	ut.traffic.downloaded(download)
	ut.DownloadTotal.Add(download)
	return n, addr, err
}

func (ut *udpTracker) WaitReadFrom() (data []byte, put func(), addr net.Addr, err error) {
	data, put, addr, err = ut.PacketConn.WaitReadFrom()
	download := int64(len(data))
	ut.traffic.downloaded(download)
	ut.DownloadTotal.Add(download)
	return
}

func (ut *udpTracker) WriteTo(b []byte, addr net.Addr) (int, error) {
	n, err := ut.PacketConn.WriteTo(b, addr)
	upload := int64(n)
	ut.traffic.uploaded(upload)
	ut.UploadTotal.Add(upload)
	return n, err
}

func (ut *udpTracker) Close() error {
	if ut.association != nil {
		return ut.association.Close()
	}
	ut.manager.Leave(ut)
	return ut.PacketConn.Close()
}

func (ut *udpTracker) Upstream() any {
	if ut.association != nil {
		return ut.association
	}
	return ut.PacketConn
}

func NewUDPTracker(conn C.PacketConn, manager *Manager, metadata *C.Metadata, rule C.Rule, uploadTotal int64, downloadTotal int64, pushToManager bool) *udpTracker {
	return newUDPTracker(conn, manager, metadata, rule, uploadTotal, downloadTotal, pushToManager, nil)
}

// NewScopedUDPTracker tracks one actual egress. Its association owns socket
// closure and calls Leave when this egress is retired.
func NewScopedUDPTracker(conn, association C.PacketConn, manager *Manager, metadata *C.Metadata, rule C.Rule) *udpTracker {
	return newUDPTracker(conn, manager, metadata, rule, 0, 0, true, association)
}

func newUDPTracker(conn C.PacketConn, manager *Manager, metadata *C.Metadata, rule C.Rule, uploadTotal int64, downloadTotal int64, pushToManager bool, association C.PacketConn) *udpTracker {
	epoch := manager.monitor.epoch.Load()
	metadata.RemoteDst = conn.RemoteDestination()

	ut := &udpTracker{
		PacketConn:  conn,
		manager:     manager,
		association: association,
		TrackerInfo: &TrackerInfo{
			UUID:          utils.NewUUIDV4(),
			Start:         time.Now(),
			Metadata:      cloneTrackerMetadata(metadata),
			Chain:         append(C.Chain(nil), conn.Chains()...),
			ProviderChain: append(C.Chain(nil), conn.ProviderChains()...),
			Rule:          "",
			UploadTotal:   atomic.NewInt64(uploadTotal),
			DownloadTotal: atomic.NewInt64(downloadTotal),
			monitorEpoch:  epoch,
		},
	}
	ut.traffic = manager.trackTraffic(ut.Chain, pushToManager, epoch)
	ut.traffic.uploaded(uploadTotal)
	ut.traffic.downloaded(downloadTotal)

	if rule != nil {
		ut.TrackerInfo.Rule = rule.RuleType().String()
		ut.TrackerInfo.RulePayload = rule.Payload()
	}

	ut.transfer = newTransferSampler(ut.Start, uploadTotal, downloadTotal)
	if !publishOnDialUnderlay(manager, ut) {
		// A scoped association owns its raw socket and closes it after unlocking.
		if association == nil {
			_ = conn.Close()
		}
		return nil
	}
	return ut
}
