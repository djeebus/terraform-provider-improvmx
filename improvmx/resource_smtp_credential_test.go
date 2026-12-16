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

	for _, name := range []string{"domain", "username", "any_alias"} {
		if !s[name].ForceNew {
			t.Errorf("%s must be ForceNew: the API can only change the password in place", name)
		}
	}

	if s["password"].ForceNew {
		t.Error("password must update in place")
	}

	if s["any_alias"].Default.(bool) {
		t.Error("a credential must be limited to its own alias unless any_alias is set")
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
		"domain":    "example.com",
		"username":  "any-alias-1",
		"password":  "pw",
		"any_alias": true,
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

	if !d.Get("any_alias").(bool) {
		t.Error("read must keep the credential an any-alias one")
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

func TestSMTPCredentialIsLimitedUnlessAnyAlias(t *testing.T) {
	var created map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &created)
		}

		_, _ = w.Write([]byte(`{"credentials":[{"username":"smtp-relay"}]}`))
	}))
	defer server.Close()

	r := resourceSMTPCredential()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{
		"domain":   "example.com",
		"username": "smtp-relay",
		"password": "pw",
	})

	if err := r.Create(d, &Meta{Token: "token", baseURL: server.URL}); err != nil {
		t.Fatal(err)
	}

	if created["is_limited"] != true {
		t.Errorf("create sent is_limited=%v, want true", created["is_limited"])
	}

	if d.Get("any_alias").(bool) {
		t.Error("any_alias must stay false when the API does not say")
	}
}
