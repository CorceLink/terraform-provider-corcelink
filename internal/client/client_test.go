package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDoRetriesWithSameIdempotencyKey(t *testing.T) {
	var keys []string
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if r.Header.Get("Authorization") != "Bearer cle-essai" {
			t.Errorf("clé absente : %q", r.Header.Get("Authorization"))
		}
		if calls < 3 {
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"status":503,"code":"cloud_capacity_soon","detail":"Réessayez dans 3 minutes."}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"name":"web"`) {
			t.Errorf("corps : %s", body)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"prj-4c1e9a20","name":"web"}`)
	}))
	defer srv.Close()
	c := New(srv.URL, "cle-essai", "test")
	var waits []time.Duration
	c.Sleep = func(d time.Duration) { waits = append(waits, d) }
	var out struct {
		ID string `json:"id"`
	}
	if err := c.Do(context.Background(), http.MethodPost, "/cloud/projects", map[string]any{"name": "web"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != "prj-4c1e9a20" || calls != 3 {
		t.Fatalf("résultat %+v après %d appels", out, calls)
	}
	if keys[0] == "" || keys[0] != keys[1] || keys[1] != keys[2] || !strings.HasPrefix(keys[0], "tf-") {
		t.Fatalf("clés d'idempotence : %v", keys)
	}
	if len(waits) != 2 || waits[0] != time.Second {
		t.Fatalf("pauses : %v (Retry-After lu)", waits)
	}
}

func TestDoProblemError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 422, "code": "validation_failed", "detail": "Le détail figure dans errors.", "request_id": "req-01",
			"errors": []map[string]string{{"field": "type", "code": "rejected", "message": "cette famille est sur demande"}}})
	}))
	defer srv.Close()
	c := New(srv.URL, "k", "test")
	err := c.Do(context.Background(), http.MethodPost, "/cloud/instances", map[string]any{}, nil)
	e, ok := err.(*APIError)
	if !ok || e.Status != 422 || e.Code != "validation_failed" || len(e.Errors) != 1 {
		t.Fatalf("erreur : %#v", err)
	}
	msg := err.Error()
	for _, want := range []string{"422 validation_failed", "[type : rejected, cette famille est sur demande]", "(requête req-01)"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q sans %q", msg, want)
		}
	}
	if IsNotFound(err) {
		t.Error("pas un 404")
	}
}

func TestDoNotFoundAndGetHasNoKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "" {
			t.Error("une lecture ne porte pas de clé d'idempotence")
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"status":404,"code":"not_found"}`)
	}))
	defer srv.Close()
	err := New(srv.URL, "k", "test").Do(context.Background(), http.MethodGet, "/cloud/projects/prj-0", nil, nil)
	if !IsNotFound(err) {
		t.Fatalf("404 attendu : %v", err)
	}
}

func TestWaitOperation(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		st := "running"
		if n >= 3 {
			st = "succeeded"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "op-1", "type": "private_network.create", "status": st, "resource": map[string]string{"type": "private_network", "id": "pn-4f2a9c1e"}})
	}))
	defer srv.Close()
	c := New(srv.URL, "k", "test")
	c.Sleep = func(time.Duration) {}
	op, err := c.WaitOperation(context.Background(), "op-1", time.Minute)
	if err != nil || op.Resource.ID != "pn-4f2a9c1e" || n != 3 {
		t.Fatalf("%+v %v %d", op, err, n)
	}
}

func TestWaitOperationFailed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "op-2", "type": "private_network.delete", "status": "failed", "error": map[string]string{"code": "cloud_state", "detail": "réseau avec des membres"}})
	}))
	defer srv.Close()
	c := New(srv.URL, "k", "test")
	c.Sleep = func(time.Duration) {}
	_, err := c.WaitOperation(context.Background(), "op-2", time.Minute)
	if err == nil || !strings.Contains(err.Error(), "cloud_state : réseau avec des membres") {
		t.Fatalf("échec attendu : %v", err)
	}
}

// API 1.42.1 : un 202 avec Location (création d'instance) se lit tel quel, sans requête vers Location.
func TestDoReads202WithoutFollowingLocation(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		if r.Method != http.MethodPost || r.URL.Path != "/cloud/instances" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		w.Header().Set("Location", "/v1/cloud/instances/ins-7e4a987e")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"id":"ins-7e4a987e","name":"web-1","status":"provisioning"}`)
	}))
	defer srv.Close()
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := New(srv.URL, "k", "test").Do(context.Background(), http.MethodPost, "/cloud/instances", map[string]any{"name": "web-1"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != "ins-7e4a987e" || out.Status != "provisioning" {
		t.Fatalf("corps lu : %+v", out)
	}
	if len(seen) != 1 || seen[0] != "POST /cloud/instances" {
		t.Fatalf("requêtes reçues : %v (une seule attendue, jamais vers Location)", seen)
	}
}

// Une redirection n'est jamais suivie (302 et 303 changeaient le POST en GET de Location, comme l'API jusqu'à la 3.67.0) :
// erreur unexpected_redirect avec l'adresse proposée, une seule requête envoyée.
func TestDoRefusesRedirects(t *testing.T) {
	for _, st := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		var seen []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.Method+" "+r.URL.Path)
			if r.URL.Path == "/v1/cloud/instances/ins-7e4a987e" {
				_, _ = io.WriteString(w, `{"id":"ins-7e4a987e","status":"provisioning"}`)
				return
			}
			w.Header().Set("Location", "/v1/cloud/instances/ins-7e4a987e")
			w.Header().Set("X-Request-Id", "req-01JZ0000000000AB")
			w.WriteHeader(st)
		}))
		var out map[string]any
		err := New(srv.URL, "k", "test").Do(context.Background(), http.MethodPost, "/cloud/instances", map[string]any{"name": "web-1"}, &out)
		e, ok := err.(*APIError)
		if !ok || e.Status != st || e.Code != "unexpected_redirect" || e.RequestID != "req-01JZ0000000000AB" || !strings.Contains(e.Detail, `"/v1/cloud/instances/ins-7e4a987e"`) {
			t.Fatalf("%d : erreur %#v", st, err)
		}
		if len(seen) != 1 || seen[0] != "POST /cloud/instances" || out != nil {
			t.Fatalf("%d : requêtes reçues %v, corps %v (la redirection ne doit pas être suivie)", st, seen, out)
		}
		srv.Close()
	}
}

// 304 (If-None-Match) n'est pas une redirection : pas d'erreur, corps laissé vide.
func TestDoNotModifiedIsNotARedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()
	var out map[string]any
	if err := New(srv.URL, "k", "test").Do(context.Background(), http.MethodGet, "/cloud/instances/ins-7e4a987e", nil, &out); err != nil || out != nil {
		t.Fatalf("%v %v", out, err)
	}
}
