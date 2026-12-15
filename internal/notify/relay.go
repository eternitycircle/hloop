package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// RelayRequest is an inbound command routed from a shared workspace bot
// (Slack/Discord/Teams) to a specific user's connected hloop instance.
type RelayRequest struct {
	ID      string `json:"id"`
	UserID  string `json:"user_id"` // immutable identity key, e.g. "slack:U012AB3CD"
	Channel string `json:"channel"` // "slack", "discord", "teams"
	Text    string `json:"text"`
}

// RelayResponse is the reply returned by the user's hloop instance.
type RelayResponse struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type pendingRelay struct {
	req  RelayRequest
	resp chan RelayResponse
}

type inFlightEntry struct {
	owner string
	ch    chan RelayResponse
}

// RelayServer is a lightweight, zero-dependency HTTP router that lets one
// workspace bot serve multiple developers' separate hloop instances.
// Each user's laptop connects outbound via long-poll (works behind NAT/firewalls)
// and only ever receives messages addressed to their own immutable UserID.
type RelayServer struct {
	Token          string            // Bearer token for /v1/inbound (and fallback for /v1/poll if UserTokens is empty)
	UserTokens     map[string]string // optional per-user Bearer tokens: userID -> token (prevents cross-user polling)
	TrustedProxies []*net.IPNet      // optional proxy CIDRs whose X-Forwarded-For header is trusted
	Now            func() time.Time  // clock override for tests

	mu        sync.Mutex
	queues    map[string]chan pendingRelay
	inFlight  map[string]inFlightEntry
	authFails map[string][]time.Time // remote IP -> recent failed auth timestamps
}

func NewRelayServer(token string) *RelayServer {
	return &RelayServer{
		Token:     token,
		Now:       time.Now,
		queues:    make(map[string]chan pendingRelay),
		inFlight:  make(map[string]inFlightEntry),
		authFails: make(map[string][]time.Time),
	}
}

const (
	relayAuthMaxFailures = 10
	relayAuthWindow      = 5 * time.Minute
)

func (s *RelayServer) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// ParseTrustedProxies parses a comma-separated list of CIDRs (or bare IPs).
func ParseTrustedProxies(raw string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !strings.Contains(p, "/") {
			ip := net.ParseIP(p)
			if ip == nil {
				return nil, fmt.Errorf("invalid trusted proxy IP/CIDR %q", p)
			}
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, ipnet, err := net.ParseCIDR(p)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", p, err)
		}
		out = append(out, ipnet)
	}
	return out, nil
}

func (s *RelayServer) isTrustedProxyIP(ipStr string) bool {
	if len(s.TrustedProxies) == 0 {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, cidr := range s.TrustedProxies {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *RelayServer) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.isTrustedProxyIP(host) {
		return host
	}
	xff := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if xff == "" {
		return host
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		cand := strings.TrimSpace(parts[i])
		if cand == "" {
			continue
		}
		if !s.isTrustedProxyIP(cand) {
			return cand
		}
	}
	return host
}

func (s *RelayServer) isThrottled(r *http.Request) bool {
	ip := s.clientIP(r)
	cutoff := s.now().Add(-relayAuthWindow)
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.authFails[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(s.authFails, ip)
	} else {
		s.authFails[ip] = kept
	}
	return len(kept) >= relayAuthMaxFailures
}

func (s *RelayServer) recordAuthFailure(r *http.Request) {
	ip := s.clientIP(r)
	now := s.now()
	cutoff := now.Add(-relayAuthWindow)
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.authFails[ip]
	kept := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(s.authFails) > 1000 {
		for k, v := range s.authFails {
			if len(v) == 0 || !v[len(v)-1].After(cutoff) {
				delete(s.authFails, k)
			}
		}
	}
	s.authFails[ip] = append(kept, now)
}

// IsLoopbackAddr reports whether a host:port listen address binds only to loopback.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ValidateRelayConnectURL rejects plain http:// URLs unless the host is
// loopback or allowInsecureHTTP is true.
func ValidateRelayConnectURL(rawURL string, allowInsecureHTTP bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid relay URL %q", rawURL)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if allowInsecureHTTP || IsLoopbackAddr(u.Host) {
			return nil
		}
		return fmt.Errorf("refusing plain http:// relay URL %q (use https://, a loopback address, or --allow-insecure-http)", rawURL)
	default:
		return fmt.Errorf("unsupported relay URL scheme %q (use https://)", u.Scheme)
	}
}

func newRelayRequestID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *RelayServer) authOK(r *http.Request) bool {
	if s.Token == "" {
		return false
	}
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) == 1
}

// authUser authenticates a /v1/poll or /v1/reply request for a specific userID.
// When UserTokens is configured, the caller must present the token assigned to
// that exact userID so one developer can never poll another developer's queue.
func (s *RelayServer) authUser(r *http.Request, userID string) bool {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(s.UserTokens) > 0 {
		want, ok := s.UserTokens[userID]
		if !ok || want == "" {
			return false
		}
		return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
	}
	return s.authOK(r)
}

func (s *RelayServer) queueFor(userID string) chan pendingRelay {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.queues[userID]
	if !ok {
		ch = make(chan pendingRelay, 16)
		s.queues[userID] = ch
	}
	return ch
}

// Handler returns the http.Handler for the relay server.
// Routes:
//   GET  /healthz             - health check
//   POST /v1/inbound          - workspace bot posts a user command; waits for reply
//   GET  /v1/poll?user=<id>   - developer's hloop long-polls for commands for <id>
//   POST /v1/reply            - developer's hloop posts back the reply for a request ID
func (s *RelayServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/v1/inbound", s.handleInbound)
	mux.HandleFunc("/v1/poll", s.handlePoll)
	mux.HandleFunc("/v1/reply", s.handleReply)
	return mux
}

func (s *RelayServer) handleInbound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.isThrottled(r) {
		http.Error(w, "too many failed authentication attempts", http.StatusTooManyRequests)
		return
	}
	if !s.authOK(r) {
		s.recordAuthFailure(r)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req RelayRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	req.UserID = strings.TrimSpace(req.UserID)
	if req.UserID == "" || strings.TrimSpace(req.Text) == "" {
		http.Error(w, "user_id and text required", http.StatusBadRequest)
		return
	}
	if len(s.UserTokens) > 0 {
		if _, ok := s.UserTokens[req.UserID]; !ok {
			http.Error(w, "unknown user", http.StatusNotFound)
			return
		}
	}
	reqID, err := newRelayRequestID()
	if err != nil {
		http.Error(w, "id generation failed", http.StatusInternalServerError)
		return
	}
	req.ID = reqID
	respCh := make(chan RelayResponse, 1)
	s.mu.Lock()
	s.inFlight[req.ID] = inFlightEntry{owner: req.UserID, ch: respCh}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.inFlight, req.ID)
		s.mu.Unlock()
	}()

	q := s.queueFor(req.UserID)
	select {
	case q <- pendingRelay{req: req, resp: respCh}:
	default:
		http.Error(w, "user queue full", http.StatusServiceUnavailable)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	select {
	case rep := <-respCh:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	case <-ctx.Done():
		http.Error(w, "user hloop instance offline or timed out", http.StatusGatewayTimeout)
	}
}

func (s *RelayServer) handlePoll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.isThrottled(r) {
		http.Error(w, "too many failed authentication attempts", http.StatusTooManyRequests)
		return
	}
	uid := strings.TrimSpace(r.URL.Query().Get("user"))
	if uid == "" {
		http.Error(w, "user query param required", http.StatusBadRequest)
		return
	}
	if !s.authUser(r, uid) {
		s.recordAuthFailure(r)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	q := s.queueFor(uid)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	select {
	case item := <-q:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(item.req)
	case <-ctx.Done():
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *RelayServer) handleReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.isThrottled(r) {
		http.Error(w, "too many failed authentication attempts", http.StatusTooManyRequests)
		return
	}
	uid := strings.TrimSpace(r.URL.Query().Get("user"))
	if uid == "" {
		http.Error(w, "user query param required", http.StatusBadRequest)
		return
	}
	if !s.authUser(r, uid) {
		s.recordAuthFailure(r)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var rep RelayResponse
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&rep); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	entry, ok := s.inFlight[rep.ID]
	if !ok || entry.owner != uid {
		s.mu.Unlock()
		http.Error(w, "unknown or expired request id", http.StatusNotFound)
		return
	}
	delete(s.inFlight, rep.ID)
	s.mu.Unlock()
	select {
	case entry.ch <- rep:
	default:
	}
	w.WriteHeader(http.StatusOK)
}

// RelayClient connects a developer's local hloop instance outbound to a RelayServer
// and executes incoming commands for UserID via handler.
type RelayClient struct {
	BaseURL string
	Token   string
	UserID  string
	HTTP    *http.Client
	Handler func(ctx context.Context, req RelayRequest) string
}

// PollOnce performs one long-poll cycle against the relay server.
func (c *RelayClient) PollOnce(ctx context.Context) (bool, error) {
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 35 * time.Second}
	}
	u := fmt.Sprintf("%s/v1/poll?user=%s", strings.TrimRight(c.BaseURL, "/"), url.QueryEscape(c.UserID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("relay poll HTTP %d", resp.StatusCode)
	}
	var rreq RelayRequest
	if err := json.NewDecoder(resp.Body).Decode(&rreq); err != nil {
		return false, err
	}
	if rreq.UserID != c.UserID {
		return false, fmt.Errorf("relay user_id mismatch: got %q, want %q", rreq.UserID, c.UserID)
	}
	replyText := c.Handler(ctx, rreq)
	b, _ := json.Marshal(RelayResponse{ID: rreq.ID, Text: replyText})
	replyURL := fmt.Sprintf("%s/v1/reply?user=%s", strings.TrimRight(c.BaseURL, "/"), url.QueryEscape(c.UserID))
	postReq, err := http.NewRequestWithContext(ctx, http.MethodPost, replyURL, bytes.NewReader(b))
	if err != nil {
		return true, err
	}
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Authorization", "Bearer "+c.Token)
	postResp, err := client.Do(postReq)
	if err != nil {
		return true, err
	}
	defer postResp.Body.Close()
	_, _ = io.Copy(io.Discard, postResp.Body)
	return true, nil
}
