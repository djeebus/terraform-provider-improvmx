package improvmx

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceSMTPCredential() *schema.Resource {
	return &schema.Resource{
		Create: resourceSMTPCredentialCreate,
		Read:   resourceSMTPCredentialRead,
		Update: resourceSMTPCredentialUpdate,
		Delete: resourceSMTPCredentialDelete,
		Importer: &schema.ResourceImporter{
			State: resourceSMTPCredentialImport,
		},

		// Everything but the password identifies the credential at ImprovMX, and the API can
		// only change the password in place, so the rest replaces it.
		Schema: map[string]*schema.Schema{
			"domain": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"username": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"password": {
				Type:      schema.TypeString,
				Required:  true,
				Sensitive: true,
			},
			"is_limited": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  true,
				ForceNew: true,
				Description: "Whether the credential can send only as its own alias " +
					"(<username>@<domain>). Set to false for an \"any alias\" credential, " +
					"which can send as any address on the domain.",
			},
		},
	}
}

func smtpCredentialID(domain, username string) string {
	return domain + "/" + username
}

func resourceSMTPCredentialCreate(d *schema.ResourceData, meta interface{}) error {
	m := meta.(*Meta)
	domain, username := d.Get("domain").(string), d.Get("username").(string)

	err := m.Client().CreateSMTPCredential(domain, username, d.Get("password").(string), d.Get("is_limited").(bool))
	if err != nil {
		return fmt.Errorf("could not create SMTP credential %s@%s: %w", username, domain, err)
	}

	d.SetId(smtpCredentialID(domain, username))

	return resourceSMTPCredentialRead(d, meta)
}

func resourceSMTPCredentialRead(d *schema.ResourceData, meta interface{}) error {
	m := meta.(*Meta)
	domain, username := d.Get("domain").(string), d.Get("username").(string)

	credentials, err := m.Client().ListSMTPCredentials(domain)
	if err != nil {
		return fmt.Errorf("could not list SMTP credentials of %s: %w", domain, err)
	}

	for _, credential := range credentials {
		if credential.Username != username {
			continue
		}

		d.SetId(smtpCredentialID(domain, username))

		// The API may not say; then the configured value stands.
		if credential.IsLimited != nil {
			d.Set("is_limited", *credential.IsLimited)
		}

		return nil
	}

	// Deleted outside terraform: let the next plan create it again.
	d.SetId("")

	return nil
}

func resourceSMTPCredentialUpdate(d *schema.ResourceData, meta interface{}) error {
	m := meta.(*Meta)
	domain, username := d.Get("domain").(string), d.Get("username").(string)

	// Only the password can change here: the rest is ForceNew.
	if err := m.Client().UpdateSMTPCredentialPassword(domain, username, d.Get("password").(string)); err != nil {
		return fmt.Errorf("could not update the password of SMTP credential %s@%s: %w", username, domain, err)
	}

	return resourceSMTPCredentialRead(d, meta)
}

func resourceSMTPCredentialDelete(d *schema.ResourceData, meta interface{}) error {
	m := meta.(*Meta)
	domain, username := d.Get("domain").(string), d.Get("username").(string)

	if err := m.Client().DeleteSMTPCredential(domain, username); err != nil {
		return fmt.Errorf("could not delete SMTP credential %s@%s: %w", username, domain, err)
	}

	return nil
}

// resourceSMTPCredentialImport takes "<domain>/<username>". The password is not readable, so
// the first plan after an import sets it.
func resourceSMTPCredentialImport(d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
	domain, username, ok := strings.Cut(d.Id(), "/")
	if !ok || domain == "" || username == "" {
		return nil, fmt.Errorf("expected an import ID of <domain>/<username>, got %q", d.Id())
	}

	d.Set("domain", domain)
	d.Set("username", username)

	return []*schema.ResourceData{d}, nil
}
