package notify

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRelayOwnershipPerUserAndSingleUse(t *testing.T) {
	rs := NewRelayServer("inbound-secret")
	rs.UserTokens = map[string]string{
		"slack:U_A": "tok-a",
		"slack:U_B": "tok-b",
	}
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// Start inbound request for User B with a client-supplied ID (must be ignored).
	inboundDone := make(chan RelayResponse, 1)
	inboundErr := make(chan error, 1)
	go func() {
		body, _ := json.Marshal(RelayRequest{ID: "forged-id", UserID: "slack:U_B", Channel: "slack", Text: "/status"})
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/inbound", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer inbound-secret")
		req.Header.Set("Content-Type", "application/json")
		resp, err := srv.Client().Do(req)
		if err != nil {
			inboundErr <- err
			return
		}
		defer resp.Body.Close()
		var rr RelayResponse
		if err := json.NewDecoder(resp.Body).Decode(&rr); err != nil {
			inboundErr <- err
			return
		}
		inboundDone <- rr
	}()

	// User B polls and receives the request with a server-generated >=32-hex-char ID.
	pollReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U_B", nil)
	pollReq.Header.Set("Authorization", "Bearer tok-b")
	pollResp, err := srv.Client().Do(pollReq)
	if err != nil {
		t.Fatalf("poll B: %v", err)
	}
	defer pollResp.Body.Close()
	if pollResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 polling B, got %d", pollResp.StatusCode)
	}
	var gotReq RelayRequest
	if err := json.NewDecoder(pollResp.Body).Decode(&gotReq); err != nil {
		t.Fatal(err)
	}
	if gotReq.ID == "forged-id" || len(gotReq.ID) < 32 {
		t.Fatalf("expected server-generated >=32-char hex ID (ignoring forged-id), got %q", gotReq.ID)
	}
	if _, err := hex.DecodeString(gotReq.ID); err != nil {
		t.Fatalf("expected hex ID, got %q: %v", gotReq.ID, err)
	}

	// User A (valid token for A) attempts to reply to B's pending request -> must get 404.
	aBody, _ := json.Marshal(RelayResponse{ID: gotReq.ID, Text: "spoofed by A"})
	aReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U_A", bytes.NewReader(aBody))
	aReq.Header.Set("Authorization", "Bearer tok-a")
	aReq.Header.Set("Content-Type", "application/json")
	aResp, err := srv.Client().Do(aReq)
	if err != nil {
		t.Fatal(err)
	}
	aResp.Body.Close()
	if aResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 when A replies to B's request, got %d", aResp.StatusCode)
	}

	// Verify B's inbound call did NOT receive A's text.
	select {
	case rr := <-inboundDone:
		t.Fatalf("inbound call unexpectedly received reply from A: %+v", rr)
	case <-time.After(50 * time.Millisecond):
	}

	// User B replies to its own request -> must succeed (200).
	bBody, _ := json.Marshal(RelayResponse{ID: gotReq.ID, Text: "legit from B"})
	bReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U_B", bytes.NewReader(bBody))
	bReq.Header.Set("Authorization", "Bearer tok-b")
	bReq.Header.Set("Content-Type", "application/json")
	bResp, err := srv.Client().Do(bReq)
	if err != nil {
		t.Fatal(err)
	}
	bResp.Body.Close()
	if bResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 when B replies to own request, got %d", bResp.StatusCode)
	}

	select {
	case err := <-inboundErr:
		t.Fatalf("inbound error: %v", err)
	case rr := <-inboundDone:
		if rr.Text != "legit from B" {
			t.Fatalf("expected 'legit from B', got %q", rr.Text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for inbound response")
	}

	// Second reply to the same ID -> must return 404 (single-use).
	bReq2, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U_B", bytes.NewReader(bBody))
	bReq2.Header.Set("Authorization", "Bearer tok-b")
	bReq2.Header.Set("Content-Type", "application/json")
	bResp2, err := srv.Client().Do(bReq2)
	if err != nil {
		t.Fatal(err)
	}
	bResp2.Body.Close()
	if bResp2.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on second reply to same ID, got %d", bResp2.StatusCode)
	}
}

func TestRelayOwnershipSharedTokenAndRandomIDs(t *testing.T) {
	rs := NewRelayServer("shared-secret")
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// Send two inbound requests for B and verify distinct random IDs and ownership check in shared-token mode.
	ids := make([]string, 0, 2)
	for i := 0; i < 2; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			body, _ := json.Marshal(RelayRequest{ID: "client-id", UserID: "slack:U_B", Channel: "slack", Text: "/status"})
			req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/inbound", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer shared-secret")
			req.Header.Set("Content-Type", "application/json")
			resp, err := srv.Client().Do(req)
			if err == nil {
				resp.Body.Close()
			}
		}()

		pollReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U_B", nil)
		pollReq.Header.Set("Authorization", "Bearer shared-secret")
		pollResp, err := srv.Client().Do(pollReq)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		var got RelayRequest
		_ = json.NewDecoder(pollResp.Body).Decode(&got)
		pollResp.Body.Close()

		if len(got.ID) < 32 || strings.HasPrefix(got.ID, "r") && len(got.ID) < 10 {
			cancel()
			t.Fatalf("expected >=32-char random hex ID, got %q", got.ID)
		}
		ids = append(ids, got.ID)

		// In shared-token mode, replying as slack:U_A for B's request must still get 404.
		aBody, _ := json.Marshal(RelayResponse{ID: got.ID, Text: "spoofed"})
		aReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U_A", bytes.NewReader(aBody))
		aReq.Header.Set("Authorization", "Bearer shared-secret")
		aReq.Header.Set("Content-Type", "application/json")
		aResp, err := srv.Client().Do(aReq)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		aResp.Body.Close()
		if aResp.StatusCode != http.StatusNotFound {
			cancel()
			t.Fatalf("shared-token mode: expected 404 when A replies to B's request, got %d", aResp.StatusCode)
		}

		// Replying as B succeeds.
		bBody, _ := json.Marshal(RelayResponse{ID: got.ID, Text: "ok"})
		bReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/reply?user=slack:U_B", bytes.NewReader(bBody))
		bReq.Header.Set("Authorization", "Bearer shared-secret")
		bReq.Header.Set("Content-Type", "application/json")
		bResp, _ := srv.Client().Do(bReq)
		if bResp != nil {
			bResp.Body.Close()
		}
		cancel()
	}

	if ids[0] == ids[1] {
		t.Fatalf("expected two distinct request IDs, both were %q", ids[0])
	}
}
