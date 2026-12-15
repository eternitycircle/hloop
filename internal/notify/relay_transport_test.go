package notify

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidateRelayConnectURL(t *testing.T) {
	// https always allowed.
	if err := ValidateRelayConnectURL("https://relay.example.com", false); err != nil {
		t.Fatalf("expected https to pass: %v", err)
	}
	// http loopback allowed.
	for _, u := range []string{"http://127.0.0.1:8787", "http://localhost:8787", "http://[::1]:8787"} {
		if err := ValidateRelayConnectURL(u, false); err != nil {
			t.Fatalf("expected loopback %s to pass: %v", u, err)
		}
	}
	// http non-loopback rejected by default.
	if err := ValidateRelayConnectURL("http://relay.example.com:8787", false); err == nil {
		t.Fatal("expected non-loopback http URL to be rejected without --allow-insecure-http")
	}
	// http non-loopback allowed when --allow-insecure-http is true.
	if err := ValidateRelayConnectURL("http://relay.example.com:8787", true); err != nil {
		t.Fatalf("expected non-loopback http URL to pass with allowInsecureHTTP: %v", err)
	}
}

func TestIsLoopbackListenAddr(t *testing.T) {
	for _, a := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787"} {
		if !IsLoopbackAddr(a) {
			t.Fatalf("expected %q to be loopback", a)
		}
	}
	for _, a := range []string{":8787", "0.0.0.0:8787", "10.0.0.5:8787"} {
		if IsLoopbackAddr(a) {
			t.Fatalf("expected %q NOT to be loopback", a)
		}
	}
}

func TestRelayAuthThrottleIgnoresXFFAndRecovers(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	cur := now
	rs := NewRelayServer("good-token")
	rs.Now = func() time.Time { return cur }
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// 10 failed auth attempts with spoofed X-Forwarded-For headers must still throttle the real client IP.
	for i := 0; i < 10; i++ {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		req.Header.Set("X-Forwarded-For", "203.0.113."+string(rune('1'+i)))
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, resp.StatusCode)
		}
	}

	// 11th attempt must return 429 Too Many Requests even with a different X-Forwarded-For.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	req.Header.Set("X-Forwarded-For", "198.51.100.99")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 10 failures, got %d", resp.StatusCode)
	}

	// Advance past the 5-minute window -> recovers (401 again, not 429).
	cur = cur.Add(6 * time.Minute)
	req2, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
	req2.Header.Set("Authorization", "Bearer wrong")
	resp2, err := srv.Client().Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected recovery to 401 after 5m window, got %d", resp2.StatusCode)
	}
}

func TestRelayTrustedProxyAndAuthBeforeDecode(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	rs := NewRelayServer("good-token")
	rs.TrustedProxies = proxies
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// Unauthenticated /v1/reply with malformed JSON must return 401 (not 400).
	reqBad, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U1", http.NoBody)
	reqBad.Header.Set("Authorization", "Bearer wrong")
	respBad, err := srv.Client().Do(reqBad)
	if err != nil {
		t.Fatal(err)
	}
	respBad.Body.Close()
	if respBad.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 before body decode, got %d", respBad.StatusCode)
	}

	// 10 failures from client 203.0.113.5 behind trusted proxy (multi-hop XFF) throttle 203.0.113.5...
	for i := 0; i < 10; i++ {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		req.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.5, 10.0.0.2")
		resp, _ := srv.Client().Do(req)
		if resp != nil {
			resp.Body.Close()
		}
	}
	reqThrot, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
	reqThrot.Header.Set("Authorization", "Bearer wrong")
	reqThrot.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.2")
	respThrot, _ := srv.Client().Do(reqThrot)
	respThrot.Body.Close()
	if respThrot.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 for throttled client behind proxy, got %d", respThrot.StatusCode)
	}

	// ...but a DIFFERENT client (203.0.113.9) behind the same proxy is NOT throttled.
	reqOther, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U1", nil)
	reqOther.Header.Set("Authorization", "Bearer wrong")
	reqOther.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.2")
	respOther, _ := srv.Client().Do(reqOther)
	respOther.Body.Close()
	if respOther.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 (not 429) for other client behind proxy, got %d", respOther.StatusCode)
	}
}
