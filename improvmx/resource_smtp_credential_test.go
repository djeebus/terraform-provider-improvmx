package improvmx

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestSMTPCredentialSchemaReplacesOnIdentityChange(t *testing.T) {
	s := resourceSMTPCredential().Schema

	for _, name := range []string{"domain", "username", "is_limited"} {
		if !s[name].ForceNew {
			t.Errorf("%s must be ForceNew: the API can only change the password in place", name)
		}
	}

	if s["password"].ForceNew {
		t.Error("password must update in place")
	}

	if !s["is_limited"].Default.(bool) {
		t.Error("credentials must stay limited unless asked otherwise")
	}
}

func TestSMTPCredentialLifecycle(t *testing.T) {
	var created map[string]any

	listed := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &created)
			listed = true
			_, _ = w.Write([]byte(`{"success":true}`))
		case http.MethodGet:
			if listed {
				_, _ = w.Write([]byte(`{"credentials":[{"username":"any-alias-1","is_limited":false}]}`))
			} else {
				_, _ = w.Write([]byte(`{"credentials":[]}`))
			}
		case http.MethodDelete:
			listed = false
		}
	}))
	defer server.Close()

	meta := &Meta{Token: "token", baseURL: server.URL}
	r := resourceSMTPCredential()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{
		"domain":     "example.com",
		"username":   "any-alias-1",
		"password":   "pw",
		"is_limited": false,
	})

	if err := r.Create(d, meta); err != nil {
		t.Fatal(err)
	}

	if d.Id() != "example.com/any-alias-1" {
		t.Errorf("id = %q", d.Id())
	}

	if created["is_limited"] != false {
		t.Errorf("create sent is_limited=%v, want false", created["is_limited"])
	}

	if d.Get("is_limited").(bool) {
		t.Error("read must keep the credential unlimited")
	}

	if err := r.Delete(d, meta); err != nil {
		t.Fatal(err)
	}

	// Gone from ImprovMX: read drops it from state so the next plan recreates it.
	if err := r.Read(d, meta); err != nil {
		t.Fatal(err)
	}

	if d.Id() != "" {
		t.Errorf("a missing credential should clear the id, got %q", d.Id())
	}
}

func TestSMTPCredentialImportID(t *testing.T) {
	r := resourceSMTPCredential()

	d := r.TestResourceData()
	d.SetId("example.com/any-alias-1")

	got, err := resourceSMTPCredentialImport(d, nil)
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Get("domain") != "example.com" || got[0].Get("username") != "any-alias-1" {
		t.Errorf("unexpected import %v/%v", got[0].Get("domain"), got[0].Get("username"))
	}

	bad := r.TestResourceData()
	bad.SetId("nonsense")

	if _, err := resourceSMTPCredentialImport(bad, nil); err == nil {
		t.Error("an import ID without a slash must be rejected")
	}
}
