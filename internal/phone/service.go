package phone

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/netutil"
)

const (
	port            = "47826"
	lifetime        = 2 * time.Minute
	consentWindow   = time.Minute
	onlineWindow    = 35 * time.Second
	temporaryWindow = time.Minute
)

type Device struct {
	Access
	ID, Name                    string
	Paired                      time.Time
	Trusted, Online, Authorized bool
}
type Request struct{ ID, Name, Check, IP string }
type View struct {
	Address netip.Addr
	Code    string
	Until   time.Time
	Pending Request
	Devices []Device
	Warning string
}
type pending struct {
	Request
	until time.Time
	ctx   context.Context
	reply chan result
}
type result struct {
	Access
	Token    string `json:"token,omitempty"`
	Remember bool   `json:"remember"`
	Desktop  string `json:"desktop"`
	Version  string `json:"version"`
}

type Service struct {
	control                controls
	mu                     sync.Mutex
	path, desktop, version string
	data                   persisted
	listen                 net.Listener
	address                netip.Addr
	timer                  *time.Timer
	code                   string
	until                  time.Time
	badCodes               int
	pending                *pending
	closed                 bool
	warning                string
	changed                func()
	read                   func(context.Context, string) (any, bool)
}

// Open is silent until a user opens the pairing sheet, unless they previously
// opted into reconnection. The callback must enqueue on the UI thread.
func Open(path, version string, changed func(), read func(context.Context, string) (any, bool)) (*Service, error) {
	p, err := load(path)
	if err != nil {
		return nil, err
	}
	name, _ := os.Hostname()
	if name == "" {
		name = "MYade"
	}
	s := &Service{path: path, desktop: name, version: version, data: p, changed: changed, read: read}
	s.mu.Lock()
	s.reconcileLocked()
	s.mu.Unlock()
	return s, nil
}

func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.rejectLocked()
	s.stopLocked()
}

func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Address: s.address, Code: s.code, Until: s.until, Warning: s.warning}
	if s.pending != nil {
		v.Pending = s.pending.Request
	}
	for _, d := range s.data.Devices {
		v.Devices = append(v.Devices, Device{Access: d.Access, ID: d.ID, Name: d.Name, Paired: d.Paired, Trusted: d.Trust != "", Authorized: d.Trust != "" || d.session != "", Online: time.Since(d.seen) < onlineWindow})
	}
	return v
}

// Bind only a selected private IPv4, never all interfaces or a public address.
func Addresses() []netip.Addr {
	var preferred, other []netip.Addr
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			p, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			ip := p.Addr()
			if !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			name := strings.ToLower(i.Name)
			if strings.Contains(name, "virtual") || strings.Contains(name, "vethernet") || strings.Contains(name, "vmware") || strings.Contains(name, "wsl") || strings.Contains(name, "docker") {
				other = append(other, ip)
			} else {
				preferred = append(preferred, ip)
			}
		}
	}
	return append(preferred, other...)
}

func (s *Service) startLocked(ip netip.Addr) error {
	if s.closed || !ip.Is4() || !ip.IsPrivate() {
		return errors.New("未找到局域网，请连接同一 Wi-Fi 后重试")
	}
	if s.listen != nil && s.address == ip {
		return nil
	}
	cert, err := s.data.identity()
	if err != nil {
		return errors.New("无法创建设备凭据")
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), port))
	if err != nil {
		return errors.New("无法监听当前局域网地址，请检查网络和端口 47826")
	}
	s.stopLocked()
	s.address = ip
	s.warning = ""
	// Cap both slow clients and outstanding TLS handshakes. No redirects,
	// static file handlers, remote command execution or system permission changes.
	s.listen = netutil.LimitListener(ln, 16)
	server := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	server.SetKeepAlivesEnabled(false)
	listener := s.listen
	go func() {
		_ = server.Serve(tls.NewListener(listener, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}))
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.listen == listener && !s.closed {
			s.stopLocked()
			s.code = ""
			s.rejectLocked()
			s.warning = "连接已暂停，请检查局域网"
			s.reconcileLocked()
			s.changed()
		}
	}()
	return nil
}
func (s *Service) stopLocked() {
	if s.listen != nil {
		_ = s.listen.Close()
		s.listen = nil
	}
	s.address = netip.Addr{}
}

func (s *Service) Begin(ip netip.Addr) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil {
		return errors.New("请先处理当前的连接请求")
	}
	if len(s.data.Devices) >= 100 {
		return errors.New("请先删除不再使用的设备记录")
	}
	if s.listen != nil && ip != s.address {
		for _, d := range s.data.Devices {
			if time.Since(d.seen) < onlineWindow {
				return errors.New("切换网络前，请先断开在线设备")
			}
		}
	}
	if err := s.startLocked(ip); err != nil {
		return err
	}
	hash := sha256.Sum256(s.data.Certificate)
	raw := make([]byte, 18)
	copy(raw, ip.AsSlice())
	copy(raw[4:], hash[:10])
	rand.Read(raw[14:])
	s.code = base64.RawURLEncoding.EncodeToString(raw)
	s.until = time.Now().Add(lifetime)
	s.badCodes = 0
	s.warning = ""
	s.reconcileLocked()
	return nil
}
func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code = ""
	s.rejectLocked()
	s.reconcileLocked()
}
func (s *Service) rejectLocked() {
	if s.pending != nil {
		s.pending.reply <- result{}
		s.pending = nil
	}
}
func random(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Service) Decide(id string, approve, remember bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.reconcileLocked()
	p := s.pending
	if p == nil || id != p.ID {
		return errors.New("请求已失效，请重新配对")
	}
	if !approve {
		s.rejectLocked()
		return nil
	}
	if s.closed || time.Now().After(p.until) || p.ctx.Err() != nil {
		s.rejectLocked()
		return errors.New("请求已失效，请重新配对")
	}
	now := time.Now()
	token := random(32)
	d := record{ID: random(16), Name: p.Name, Paired: now, seen: now}
	if remember {
		d.Trust = digest(token)
	} else {
		d.session = digest(token)
	}
	previous := s.data
	s.data.Address = s.address
	s.data.Devices = append([]record{d}, s.data.Devices...)
	if err := s.saveLocked(); err != nil {
		s.data = previous
		s.rejectLocked()
		return errors.New("无法保存配对记录，未授权")
	}
	p.reply <- result{Token: token, Remember: remember, Desktop: s.desktop, Version: s.version}
	s.pending = nil
	return nil
}

func (s *Service) Revoke(id string, remove bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revokeLocked(id, remove)
}
func (s *Service) revokeLocked(id string, remove bool) error {
	i := slices.IndexFunc(s.data.Devices, func(d record) bool { return d.ID == id })
	if i < 0 {
		return errors.New("设备不存在")
	}
	old := s.data.Devices
	s.data.Devices = slices.Clone(old)
	if remove {
		s.data.Devices = slices.Delete(s.data.Devices, i, i+1)
	} else {
		d := &s.data.Devices[i]
		d.Access = Access{}
		d.generation++
		d.Trust = ""
		d.session = ""
		d.seen = time.Time{}
	}
	if err := s.saveLocked(); err != nil {
		s.data.Devices = old
		return errors.New("未能保存，授权未更改，请重试")
	}
	s.reconcileLocked()
	return nil
}

// One timer targets the next actual transition. Heartbeats never write to
// disk or invalidate the UI while a phone stays online.
func (s *Service) reconcileLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.closed {
		return
	}
	now := time.Now()
	var next time.Time
	at := func(t time.Time) {
		if t.After(now) && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	if s.code != "" {
		if !s.until.After(now) {
			s.code = ""
		} else {
			at(s.until)
		}
	}
	if s.pending != nil {
		if !s.pending.until.After(now) {
			s.rejectLocked()
		} else {
			at(s.pending.until)
		}
	}
	active := s.code != "" || s.pending != nil
	for i := range s.data.Devices {
		d := &s.data.Devices[i]
		if d.session != "" {
			if !d.seen.Add(temporaryWindow).After(now) {
				d.session = ""
				d.Access = Access{}
				d.generation++
			} else {
				at(d.seen.Add(temporaryWindow))
			}
		}
		at(d.seen.Add(onlineWindow))
		active = active || d.Trust != "" || d.session != ""
	}
	if !active {
		s.stopLocked()
		s.warning = ""
	} else if s.listen == nil {
		if err := s.startLocked(s.data.Address); err != nil {
			s.warning = "等待原局域网连接，可重新扫码配对"
			at(now.Add(30 * time.Second))
		}
	}
	if !next.IsZero() {
		s.timer = time.AfterFunc(time.Until(next), func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.closed {
				s.reconcileLocked()
				s.changed()
			}
		})
	}
}
