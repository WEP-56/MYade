package phone

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func reply(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// No cookies, browser origins, wildcard CORS, unencrypted HTTP, URL
// credentials, files, direct agent RPCs or arbitrary method forwarding.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	remote, err := netip.ParseAddrPort(r.RemoteAddr)
	if r.TLS == nil || err != nil || (!remote.Addr().IsPrivate() && !remote.Addr().IsLoopback()) || r.Header.Get("Origin") != "" {
		w.WriteHeader(403)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/pair":
		s.pair(w, r, remote.Addr().String())
		return
	case "POST /v1/ping", "POST /v1/disconnect", "GET /v1/snapshot", "GET /v1/chat", "POST /v1/chat/send", "POST /v1/chat/resolve":
	default:
		w.WriteHeader(404)
		return
	}
	header := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || len(token) != 43 {
		w.WriteHeader(401)
		return
	}
	hash := digest(token)
	s.mu.Lock()
	d := s.findLocked(hash)
	if d == nil {
		s.mu.Unlock()
		w.WriteHeader(401)
		return
	}
	if r.URL.Path == "/v1/disconnect" {
		err := s.revokeLocked(d.ID, false)
		s.mu.Unlock()
		if err != nil {
			w.WriteHeader(500)
			return
		}
		s.changed()
		reply(w, struct{}{})
		return
	}
	wasOnline := time.Since(d.seen) < onlineWindow
	d.seen = time.Now()
	generation := d.generation
	info := result{Access: d.Access, Desktop: s.desktop, Version: s.version, Remember: d.Trust != ""}
	if !wasOnline {
		s.reconcileLocked()
	}
	s.mu.Unlock()
	if !wasOnline {
		s.changed()
	}
	if r.URL.Path == "/v1/chat/send" || r.URL.Path == "/v1/chat/resolve" {
		s.writeAction(w, r, hash, generation, info.Access)
		return
	}
	if r.URL.Path == "/v1/ping" {
		reply(w, info)
		return
	}
	id := ""
	if r.URL.Path == "/v1/chat" {
		id = r.URL.Query().Get("id")
		if len(id) == 0 || len(id) > 128 {
			w.WriteHeader(404)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	body, found := s.read(context.WithValue(ctx, accessKey{}, info.Access), id)
	if ctx.Err() != nil {
		w.WriteHeader(503)
		return
	}
	// A revoke can race the desktop snapshot. Check again after the UI hand-off.
	s.mu.Lock()
	current := s.findLocked(hash)
	revoked := current == nil
	valid := !revoked && current.generation == generation && current.Access == info.Access
	s.mu.Unlock()
	if revoked {
		w.WriteHeader(401)
		return
	}
	if !valid {
		w.WriteHeader(409)
		return
	}
	if !found {
		w.WriteHeader(404)
		return
	}
	reply(w, body)
}
func (s *Service) findLocked(hash string) *record {
	if s.closed {
		return nil
	}
	for i := range s.data.Devices {
		d := &s.data.Devices[i]
		if subtle.ConstantTimeCompare([]byte(d.Trust), []byte(hash)) == 1 ||
			(time.Since(d.seen) < temporaryWindow && subtle.ConstantTimeCompare([]byte(d.session), []byte(hash)) == 1) {
			return d
		}
	}
	return nil
}

func (s *Service) pair(w http.ResponseWriter, r *http.Request, ip string) {
	var body struct{ Code, Name, Check string }
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&body) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		w.WriteHeader(400)
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || utf8.RuneCountInString(body.Name) > 48 || strings.IndexFunc(body.Name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 ||
		len(body.Check) != 6 || strings.Trim(body.Check, "0123456789") != "" {
		w.WriteHeader(400)
		return
	}
	s.mu.Lock()
	if s.pending != nil {
		s.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	if s.badCodes >= 8 {
		s.mu.Unlock()
		w.WriteHeader(429)
		return
	}
	if s.closed || s.code == "" || time.Now().After(s.until) {
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	if subtle.ConstantTimeCompare([]byte(s.code), []byte(body.Code)) != 1 {
		s.badCodes++
		if s.badCodes >= 8 {
			s.code = ""
			s.reconcileLocked()
			s.changed()
		}
		s.mu.Unlock()
		w.WriteHeader(403)
		return
	}
	p := &pending{Request: Request{ID: random(16), Name: body.Name, Check: body.Check, IP: ip}, until: time.Now().Add(consentWindow), ctx: r.Context(), reply: make(chan result, 1)}
	s.pending = p
	s.code = ""
	s.reconcileLocked()
	s.mu.Unlock()
	s.changed()
	select {
	case res := <-p.reply:
		if res.Token == "" {
			w.WriteHeader(403)
			return
		}
		reply(w, res)
	case <-r.Context().Done():
		s.mu.Lock()
		if s.pending == p {
			s.pending = nil
			s.reconcileLocked()
		}
		s.mu.Unlock()
		s.changed()
	}
}
