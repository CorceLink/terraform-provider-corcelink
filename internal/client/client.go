// Package client parle à l'API CorceLink v1 : clé en en-tête, clé d'idempotence sur chaque écriture, nouvel essai sur
// 429 et 503 (Retry-After), erreurs au format problem+json rendues lisibles, suivi des opérations longues.
package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultEndpoint est l'adresse de l'API en production.
const DefaultEndpoint = "https://api.corcelink.fr/v1"

// Client de l'API.
type Client struct {
	Endpoint  string
	APIKey    string
	UserAgent string
	HTTP      *http.Client
	// Pause entre deux lectures d'une ressource qui change d'état ; Sleep remplaçable dans les tests.
	Poll  time.Duration
	Sleep func(time.Duration)
	// Nouveaux essais au plus sur 429 et 503.
	Retries int
}

// New prépare un client.
func New(endpoint, apiKey, version string) *Client {
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	return &Client{
		Endpoint:  strings.TrimRight(endpoint, "/"),
		APIKey:    apiKey,
		UserAgent: "terraform-provider-corcelink/" + version,
		HTTP:      &http.Client{Timeout: 60 * time.Second, CheckRedirect: NoRedirect},
		Poll:      3 * time.Second,
		Sleep:     time.Sleep,
		Retries:   8,
	}
}

// NoRedirect : une redirection n'est jamais suivie (API 1.42.1). Suivre un 302 ou un 303 changerait un POST en GET sur
// une autre adresse : la réponse lue ne serait plus celle de la création. Do la rend en erreur unexpected_redirect.
func NoRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// FieldError est une erreur de champ d'une réponse 422.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// APIError est une réponse d'erreur de l'API (problem+json).
type APIError struct {
	Status    int          `json:"status"`
	Code      string       `json:"code"`
	Title     string       `json:"title"`
	Detail    string       `json:"detail"`
	RequestID string       `json:"request_id"`
	Errors    []FieldError `json:"errors"`
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "API CorceLink : %d %s", e.Status, e.Code)
	if e.Detail != "" {
		b.WriteString(" : " + e.Detail)
	} else if e.Title != "" {
		b.WriteString(" : " + e.Title)
	}
	for _, f := range e.Errors {
		fmt.Fprintf(&b, " [%s : %s", f.Field, f.Code)
		if f.Message != "" {
			b.WriteString(", " + f.Message)
		}
		b.WriteString("]")
	}
	if e.RequestID != "" {
		b.WriteString(" (requête " + e.RequestID + ")")
	}
	return b.String()
}

// IsNotFound dit si l'erreur est un 404.
func IsNotFound(err error) bool {
	if e, ok := err.(*APIError); ok {
		return e.Status == http.StatusNotFound
	}
	return false
}

func idempotencyKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "tf-" + hex.EncodeToString(b)
}

// Do envoie une requête et décode la réponse JSON dans out (si non nil). Les écritures portent une clé
// d'idempotence, la même pour chaque nouvel essai : une création n'est jamais faite deux fois.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	var payload []byte
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return err
		}
	}
	key := ""
	if method == http.MethodPost || method == http.MethodPatch || method == http.MethodPut {
		key = idempotencyKey()
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.Endpoint+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.UserAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		if (res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable) && attempt < c.Retries {
			wait := 2 * time.Second << uint(min(attempt, 5))
			if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s > 0 {
				wait = time.Duration(s) * time.Second
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			c.Sleep(wait)
			continue
		}
		if res.StatusCode >= 300 && res.StatusCode < 400 && res.StatusCode != http.StatusNotModified {
			// 1.42.1 : l'API ne redirige jamais (304 n'est pas une redirection) ; une redirection vient d'une mauvaise
			// adresse (endpoint) ou d'un relais
			return &APIError{Status: res.StatusCode, Code: "unexpected_redirect", RequestID: res.Header.Get("X-Request-Id"),
				Detail: fmt.Sprintf("redirection vers %q non suivie : vérifiez l'adresse de l'API (%s)", res.Header.Get("Location"), c.Endpoint)}
		}
		if res.StatusCode >= 400 {
			e := &APIError{Status: res.StatusCode}
			if json.Unmarshal(body, e) != nil || e.Code == "" {
				e.Code = http.StatusText(res.StatusCode)
				e.Detail = strings.TrimSpace(string(body))
			}
			e.Status = res.StatusCode
			return e
		}
		if out != nil && len(body) > 0 {
			return json.Unmarshal(body, out)
		}
		return nil
	}
}

// Operation est une opération longue (création ou suppression d'un réseau privé…).
type Operation struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Resource struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"resource"`
	Error *struct {
		Code   string `json:"code"`
		Title  string `json:"title"`
		Detail string `json:"detail"`
	} `json:"error"`
}

// WaitOperation lit l'opération jusqu'à ce qu'elle se termine (succeeded) ou échoue.
func (c *Client) WaitOperation(ctx context.Context, id string, timeout time.Duration) (*Operation, error) {
	end := time.Now().Add(timeout)
	for {
		var op Operation
		if err := c.Do(ctx, http.MethodGet, "/operations/"+id, nil, &op); err != nil {
			return nil, err
		}
		switch op.Status {
		case "succeeded":
			return &op, nil
		case "failed":
			msg := op.Status
			if op.Error != nil {
				msg = op.Error.Code + " : " + op.Error.Detail
			}
			return &op, fmt.Errorf("opération %s (%s) : %s", op.ID, op.Type, msg)
		}
		if time.Now().After(end) {
			return &op, fmt.Errorf("opération %s (%s) toujours %s après %s", op.ID, op.Type, op.Status, timeout)
		}
		c.Sleep(c.Poll)
	}
}

// WaitFor relit une ressource (get) jusqu'à ce que done dise oui, ou que le délai passe.
func (c *Client) WaitFor(ctx context.Context, timeout time.Duration, get func() (bool, error)) error {
	end := time.Now().Add(timeout)
	for {
		ok, err := get()
		if err != nil || ok {
			return err
		}
		if time.Now().After(end) {
			return fmt.Errorf("délai de %s dépassé", timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		c.Sleep(c.Poll)
	}
}
