package improvmxapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// SMTPCredential is one SMTP login of a domain. A limited credential sends only as its own
// alias (<username>@<domain>); an unlimited one, the dashboard's "send as any alias", sends
// as any address on the domain.
type SMTPCredential struct {
	Username string `json:"username"`
	Created  int64  `json:"created"`
	Usage    int    `json:"usage"`
	// IsLimited is nil when the API did not report it.
	IsLimited *bool `json:"is_limited"`
}

// APIError is a non-2xx answer from ImprovMX.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("ImprovMX answered HTTP %d: %s", e.StatusCode, e.Body)
}

// IsNotFound reports whether err is a 404 from ImprovMX.
func IsNotFound(err error) bool {
	apiErr, ok := err.(*APIError)

	return ok && apiErr.StatusCode == http.StatusNotFound
}

const maxRateLimitRetries = 5

// rateLimitDelay is how long to wait after a 429 that carries no Retry-After header.
var rateLimitDelay = 10 * time.Second

// do sends one request and returns the body of a 2xx answer. A 429 is retried a few times,
// after the Retry-After the server asks for; every other failure, and the last 429, is
// returned as an *APIError, so a bad request fails instead of being retried forever.
func (client *Client) do(method, path string, payload any) ([]byte, error) {
	var body []byte

	if payload != nil {
		var err error
		if body, err = json.Marshal(payload); err != nil {
			return nil, err
		}
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(method, client.BaseURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}

		req.SetBasicAuth("api", client.AccessToken)
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}

		answer, err := io.ReadAll(resp.Body)
		resp.Body.Close()

		if err != nil {
			return nil, err
		}

		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRateLimitRetries {
			delay := rateLimitDelay
			if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds >= 0 {
				delay = time.Duration(seconds) * time.Second
			}

			time.Sleep(delay)

			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, &APIError{StatusCode: resp.StatusCode, Body: string(answer)}
		}

		return answer, nil
	}
}

func credentialsPath(domain string, username ...string) string {
	path := "/domains/" + url.PathEscape(domain) + "/credentials"
	if len(username) > 0 {
		path += "/" + url.PathEscape(username[0])
	}

	return path
}

// ListSMTPCredentials is https://improvmx.com/api/#smtp-credentials-list.
func (client *Client) ListSMTPCredentials(domain string) ([]SMTPCredential, error) {
	answer, err := client.do(http.MethodGet, credentialsPath(domain), nil)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Credentials []SMTPCredential `json:"credentials"`
	}

	if err := json.Unmarshal(answer, &parsed); err != nil {
		return nil, fmt.Errorf("could not read ImprovMX's credential list: %w", err)
	}

	return parsed.Credentials, nil
}

// CreateSMTPCredential adds a credential. isLimited false makes it an "any alias" one.
// The body is what the dashboard sends.
func (client *Client) CreateSMTPCredential(domain, username, password string, isLimited bool) error {
	_, err := client.do(http.MethodPost, credentialsPath(domain), map[string]any{
		"username":   username,
		"password":   password,
		"note":       nil,
		"is_limited": isLimited,
	})

	return err
}

// UpdateSMTPCredentialPassword changes the password of an existing credential.
func (client *Client) UpdateSMTPCredentialPassword(domain, username, password string) error {
	_, err := client.do(http.MethodPut, credentialsPath(domain, username), map[string]string{"password": password})

	return err
}

// DeleteSMTPCredential removes a credential. One that is already gone is not an error.
func (client *Client) DeleteSMTPCredential(domain, username string) error {
	_, err := client.do(http.MethodDelete, credentialsPath(domain, username), nil)
	if IsNotFound(err) {
		return nil
	}

	return err
}
