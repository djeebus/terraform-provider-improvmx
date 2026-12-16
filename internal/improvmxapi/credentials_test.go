package improvmxapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	rateLimitDelay = time.Millisecond

	client := NewClient("token")
	client.BaseURL = server.URL

	return client
}

func TestCreateSendsTheDashboardPayload(t *testing.T) {
	var got map[string]any

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/domains/example.com/credentials" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}

		if user, pass, _ := r.BasicAuth(); user != "api" || pass != "token" {
			t.Errorf("unexpected credentials %q:%q", user, pass)
		}

		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)

		_, _ = w.Write([]byte(`{"success":true}`))
	})

	if err := client.CreateSMTPCredential("example.com", "any-alias-1", "pw", false); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{"username": "any-alias-1", "password": "pw", "note": nil, "is_limited": false}
	for key, value := range want {
		if actual, ok := got[key]; !ok || actual != value {
			t.Errorf("payload[%q] = %v (present: %v), want %v", key, actual, ok, value)
		}
	}
}

func TestBadRequestFailsInsteadOfRetrying(t *testing.T) {
	var calls atomic.Int32

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"success":false,"errors":{"username":["invalid"]}}`))
	})

	err := client.CreateSMTPCredential("example.com", "x", "pw", true)

	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("want a 400 APIError, got %v", err)
	}

	if calls.Load() != 1 {
		t.Errorf("a 400 was sent %d times, want 1", calls.Load())
	}
}

func TestRateLimitIsRetriedThenGivesUp(t *testing.T) {
	var calls atomic.Int32

	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusTooManyRequests)

			return
		}

		_, _ = w.Write([]byte(`{"credentials":[{"username":"a","is_limited":false}]}`))
	})

	credentials, err := client.ListSMTPCredentials("example.com")
	if err != nil {
		t.Fatal(err)
	}

	if len(credentials) != 1 || credentials[0].IsLimited == nil || *credentials[0].IsLimited {
		t.Errorf("unexpected credentials %+v", credentials)
	}

	if calls.Load() != 3 {
		t.Errorf("made %d calls, want 3", calls.Load())
	}

	var always atomic.Int32

	stuck := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		always.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
	})

	if _, err := stuck.ListSMTPCredentials("example.com"); err == nil {
		t.Fatal("want an error after the retries run out")
	}

	if always.Load() != maxRateLimitRetries+1 {
		t.Errorf("made %d calls, want %d", always.Load(), maxRateLimitRetries+1)
	}
}

func TestDeleteOfAMissingCredentialIsFine(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	if err := client.DeleteSMTPCredential("example.com", "gone"); err != nil {
		t.Fatal(err)
	}
}

func TestUsernameIsEscapedInThePath(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/domains/example.com/credentials/a%2Fb" {
			t.Errorf("unexpected path %s", r.URL.EscapedPath())
		}
	})

	if err := client.UpdateSMTPCredentialPassword("example.com", "a/b", "pw"); err != nil {
		t.Fatal(err)
	}
}
