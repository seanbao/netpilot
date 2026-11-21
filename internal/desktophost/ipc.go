//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
	"google.golang.org/protobuf/encoding/protojson"
)

type Ready struct {
	tunCapability
	Version   int    `json:"version"`
	Transport string `json:"transport"`
	Address   string `json:"address"`
	TokenFile string `json:"token_file,omitempty"`
	DataDir   string `json:"data_dir"`
}

type Server struct {
	host      *Coordinator
	listener  net.Listener
	ready     Ready
	token     string
	tokenFile os.FileInfo
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	clients   map[net.Conn]struct{}
	wg        sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
}

func Start(opts Options) (*Server, error) {
	backend, canProxy := desktopProxyBackend()
	return startWithProxy(opts, backend, canProxy)
}

func startWithProxy(opts Options, backend proxyBackend, canProxy bool) (*Server, error) {
	o, err := paths(opts)
	if err != nil {
		return nil, err
	}
	h, err := openCoordinator(o, backend, canProxy)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{host: h, ctx: ctx, cancel: cancel, clients: make(map[net.Conn]struct{}), ready: Ready{Version: 1, DataDir: o.DataDir, tunCapability: h.engine.tunAdapter.Readiness()}}
	if o.Listen != "" {
		ap, parseErr := netip.ParseAddrPort(o.Listen)
		if parseErr != nil || ap.Addr() != netip.MustParseAddr("127.0.0.1") {
			err = errors.New("TCP IPC requires 127.0.0.1 and a numeric port")
		} else {
			s.listener, err = net.Listen("tcp4", o.Listen)
		}
		if err == nil {
			s.token = randomHex(32)
			s.tokenFile, err = writeToken(o.TokenFile, s.token)
			if s.tokenFile != nil {
				s.ready.TokenFile = o.TokenFile
			}
		}
		s.ready.Transport = "tcp"
	} else {
		s.listener, err = unixListener(o.Socket)
		s.ready.Transport = "unix"
	}
	if err == nil && o.ResumeSession {
		err = h.resumeElevation(ctx)
	}
	if err != nil {
		cancel()
		if s.listener != nil {
			s.listener.Close()
		}
		if s.tokenFile != nil {
			err = errors.Join(err, removeSameFile(s.ready.TokenFile, s.tokenFile))
		}
		return nil, errors.Join(err, h.Close())
	}
	s.ready.Address = s.listener.Addr().String()
	s.wg.Add(2)
	go s.accept()
	go s.monitor()
	return s, nil
}
func writeToken(path, token string) (os.FileInfo, error) {
	dir, err := openPrivateDir(filepath.Dir(path), false)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	name := filepath.Base(path)
	if f, err := dir.openPrivate(name, false); err == nil {
		old, err := readLimited(f, 65)
		f.Close()
		if err != nil || len(old) != 65 || old[64] != '\n' {
			return nil, errors.New("invalid stale token file")
		}
		for _, c := range old[:64] {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return nil, errors.New("invalid stale token file")
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return dir.publish(name, []byte(token+"\n"))
}
func (s *Server) Ready() Ready          { return s.ready }
func (s *Server) Done() <-chan struct{} { return s.ctx.Done() }
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.cancel()
		// A client can hold the engine mutex inside a slow transport close.
		// Restore the account settings before waiting for any client.
		_ = s.host.restoreSystemProxy(true) // Coordinator.Close retries any journal.
		s.closeErr = s.listener.Close()
		s.mu.Lock()
		for conn := range s.clients {
			_ = conn.Close()
		}
		s.mu.Unlock()
		s.wg.Wait()
		if s.ready.TokenFile != "" {
			s.closeErr = errors.Join(s.closeErr, removeSameFile(s.ready.TokenFile, s.tokenFile))
		}
		s.closeErr = errors.Join(s.closeErr, s.host.Close())
	})
	return s.closeErr
}
func (s *Server) accept() {
	defer s.wg.Done()
	defer s.cancel()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.ctx.Err() != nil || len(s.clients) >= 32 {
			conn.Close()
			s.mu.Unlock()
			continue
		}
		s.clients[conn] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go func() {
			defer s.wg.Done()
			defer func() { conn.Close(); s.mu.Lock(); delete(s.clients, conn); s.mu.Unlock() }()
			s.serve(conn)
		}()
	}
}
func (s *Server) monitor() {
	defer s.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	suspend := suspendDetector{read: suspendClocks}
	suspend.woke() // Establish the initial kernel clock offset.
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			h := s.host
			h.mu.Lock()
			wake := suspend.woke()
			if h.engine.in != nil {
				h.engine.refreshNetworkPlan(s.ctx, wake, observeNetwork)
				h.reportConnections(s.ctx)
				h.reportNativeObservations(s.ctx)
			} else {
				h.flushConnectionReports(s.ctx)
			}
			h.mu.Unlock()
		}
	}
}

// Each inspection socket carries a single request. A peer that closes it (or
// sends trailing data) abandons the operation. serve closes the connection
// after the reply, releasing the read even for a successful request.
func singleRequestContext(parent context.Context, c net.Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		var extra [1]byte
		_, _ = c.Read(extra[:])
		cancel()
	}()
	return ctx, cancel
}

func (s *Server) serve(c net.Conn) {
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if s.ready.Transport == "tcp" {
		var proof [65]byte
		if _, err := io.ReadFull(c, proof[:]); err != nil || subtle.ConstantTimeCompare(proof[:64], []byte(s.token)) != 1 || proof[64] != '\n' {
			return
		}
	} else if !sameUser(c) {
		return
	}
	var mode [1]byte
	if _, err := io.ReadFull(c, mode[:]); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	switch mode[0] {
	case 'Q':
		defer s.cancel()
		restored := s.host.restoreSystemProxy(true) == nil
		c.SetWriteDeadline(time.Now().Add(time.Second))
		if restored {
			_, _ = c.Write([]byte{1})
		}
	case 'E':
		s.events(c)
	case 'W':
		c.SetDeadline(time.Now().Add(4 * time.Second))
		data, err := readFrame(c, 256)
		var q struct {
			Owner string `json:"owner_epoch"`
		}
		if err != nil || json.Unmarshal(data, &q) != nil {
			return
		}
		h := s.host
		h.mu.Lock()
		active := !h.closed && h.elevation == elevationIdle && h.engine.in != nil && q.Owner != "" && q.Owner == h.engine.epoch
		if active {
			h.engine.refreshAfterPowerResume(s.ctx, observeNetwork)
			h.signal()
		}
		h.mu.Unlock()
		reply, _ := json.Marshal(active)
		_ = writeFrame(c, reply)
	case 'S', 'K', 'U', 'L':
		limit := uint32(512)
		if mode[0] == 'S' {
			limit = 32768
		}
		c.SetReadDeadline(time.Now().Add(4 * time.Second))
		data, err := readFrame(c, limit)
		if err != nil {
			return
		}
		ctx := s.ctx
		if mode[0] == 'S' {
			c.SetReadDeadline(time.Time{})
			reqCtx, reqCancel := singleRequestContext(ctx, c)
			defer reqCancel()
			ctx = reqCtx
		}
		reply, err := json.Marshal(s.host.runtimeInspection(ctx, mode[0], data))
		if err == nil {
			c.SetWriteDeadline(time.Now().Add(4 * time.Second))
			_ = writeFrame(c, reply)
		}
	case 'A', 'H':
		// An empty object reads the OS entry. A boolean requests a change
		// and returns its readback. A null reply means the operation failed.
		c.SetDeadline(time.Now().Add(10 * time.Second))
		data, err := readFrame(c, 512)
		if err != nil {
			return
		}
		var q *struct {
			Enabled *bool `json:"enabled"`
			Details bool  `json:"details"`
		}
		reply := []byte("null")
		if json.Unmarshal(data, &q) == nil && q != nil {
			if mode[0] == 'H' {
				state, err := s.host.protocolHandlers(q.Enabled)
				if q.Details && (err == nil || errors.Is(err, errProtocolInUse)) {
					reply, _ = json.Marshal(state)
				} else if err == nil {
					reply, _ = json.Marshal(state.allOwned())
				}
			} else if active, err := s.host.launchAtLogin(q.Enabled); err == nil {
				reply, _ = json.Marshal(active)
			}
		}
		_ = writeFrame(c, reply)
	case 'P':
		// Desktop-only settings share the same peer authentication as Control-V1.
		c.SetDeadline(time.Now().Add(10 * time.Second))
		data, err := readFrame(c, 512)
		if err != nil {
			return
		}
		var q struct {
			Owner            string `json:"owner_epoch"`
			Enabled          *bool  `json:"enabled"`
			ElevationHandoff *bool  `json:"elevation_handoff"`
			Acknowledged     bool   `json:"elevation_acknowledged"`
		}
		ok := false
		if json.Unmarshal(data, &q) == nil {
			switch {
			case (q.ElevationHandoff != nil) != q.Acknowledged && q.Enabled == nil:
				ctx, cancel := singleRequestContext(s.ctx, c)
				defer cancel()
				phase := elevationIdle
				if q.Acknowledged {
					phase = elevationAcknowledged
				} else if *q.ElevationHandoff {
					phase = elevationPrepared
				}
				ok = s.host.prepareElevation(ctx, q.Owner, phase) == nil
			case q.Enabled != nil && q.ElevationHandoff == nil && !q.Acknowledged:
				ok = s.host.setSystemProxy(s.ctx, q.Owner, *q.Enabled) == nil
			}
		}
		reply, _ := json.Marshal(ok)
		_ = writeFrame(c, reply)
	case 'T':
		deadline := time.Now().Add(10 * time.Second)
		c.SetDeadline(deadline)
		data, err := readFrame(c, 256)
		if err != nil {
			return
		}
		reply := map[string]any{"ok": false, "reason": "invalid_request"}
		if enabled, valid := tunRequest(data); valid {
			timed, stop := context.WithDeadline(s.ctx, deadline)
			defer stop()
			ctx, cancel := singleRequestContext(timed, c)
			defer cancel()
			active, err := s.host.setTUNEnabled(ctx, enabled)
			if ctx.Err() != nil {
				return // The single-request peer or its deadline has gone away.
			}
			if err != nil {
				reply["reason"] = err.Error()
			} else {
				reply = map[string]any{"ok": true, "tun_enabled": enabled, "tun_active": active, "restart_required": false}
			}
		}
		b, _ := json.Marshal(reply)
		_ = writeFrame(c, b)
	case 'C':
		for {
			data, err := readFrame(c, maxRequest)
			if err != nil {
				return
			}
			reply := s.host.Execute(s.ctx, data)
			c.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := writeFrame(c, reply); err != nil {
				return
			}
		}
	}
}

// Admit exactly one boolean field, including rejecting duplicate preferences.
func tunRequest(data []byte) (bool, bool) {
	if !json.Valid(data) {
		return false, false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	object, _ := d.Token()
	key, _ := d.Token()
	value, _ := d.Token()
	enabled, ok := value.(bool)
	return enabled, object == json.Delim('{') && key == "enabled" && ok && !d.More()
}

func readFrame(r io.Reader, limit uint32) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > limit {
		return nil, errors.New("invalid IPC frame length")
	}
	buf := make([]byte, int(n))
	_, err := io.ReadFull(r, buf)
	return buf, err
}
func writeFrame(w io.Writer, b []byte) error {
	if len(b) == 0 || len(b) > maxResponse {
		return fmt.Errorf("invalid IPC response size %d", len(b))
	}
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], uint32(len(b)))
	_, err := io.Copy(w, io.MultiReader(bytes.NewReader(head[:]), bytes.NewReader(b)))
	return err
}

type connectionSample struct {
	ID       string `json:"id"`
	Upload   int64  `json:"upload_bytes"`
	Download int64  `json:"download_bytes"`
}
type desktopEvent struct {
	tunCapability
	tunDNSStatus
	Type            string             `json:"type"`
	Status          json.RawMessage    `json:"status"`
	Mixed           string             `json:"mixed_proxy,omitempty"`
	TUN             bool               `json:"tun_active"`
	TUNEnabled      bool               `json:"tun_enabled"`
	ProxyAvailable  bool               `json:"system_proxy_available"`
	Owner           string             `json:"owner_epoch,omitempty"`
	SystemProxy     bool               `json:"system_proxy_active"`
	RestorePending  bool               `json:"system_proxy_restore_pending,omitempty"`
	Upload          int64              `json:"upload_bytes"`
	Download        int64              `json:"download_bytes"`
	Connections     []connectionSample `json:"connections"`
	ConnectionCount int                `json:"connection_count"`
}

func (h *Coordinator) event() (desktopEvent, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Subscribe before reading the device: a simultaneous DNS update must
	// either be in this snapshot or wake the next one.
	h.changeMu.Lock()
	changed := h.changed
	h.changeMu.Unlock()
	h.proxyMu.Lock()
	pending := h.engine.proxy.restorePending
	h.proxyMu.Unlock()
	event := desktopEvent{Type: "snapshot", tunCapability: h.engine.tunAdapter.Readiness(), TUNEnabled: h.engine.options.TUN, ProxyAvailable: h.canProxy, RestorePending: pending, Connections: []connectionSample{}}
	event.Status, _ = (protojson.MarshalOptions{UseProtoNames: true}).Marshal(h.status())
	if e := &h.engine; e.in != nil {
		event.Mixed = e.in.listener.Address()
		event.TUN = e.tun != nil
		if e.tun != nil {
			event.tunDNSStatus = e.tun.dnsStatus()
		}
		event.Owner = e.epoch
		event.SystemProxy = e.options.SystemProxy
		event.Upload, event.Download = statistic.DefaultManager.Total()
		statistic.DefaultManager.Range(func(t statistic.Tracker) bool {
			event.ConnectionCount++
			if len(event.Connections) < 128 {
				info := t.Info()
				event.Connections = append(event.Connections, connectionSample{t.ID(), info.UploadTotal.Load(), info.DownloadTotal.Load()})
			}
			return true
		})
	}
	return event, changed
}
func (s *Server) events(c net.Conn) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		e, changed := s.host.event()
		data, err := json.Marshal(e)
		if err != nil {
			return
		}
		c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if writeFrame(c, data) != nil {
			return
		}
		select {
		case <-s.ctx.Done():
			return
		case <-changed:
		case <-ticker.C:
		}
	}
}
