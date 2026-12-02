package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	rec := do(t, NewServer(&Store{}), "GET", "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestCreateAndListNotes(t *testing.T) {
	h := NewServer(&Store{})

	rec := do(t, h, "POST", "/notes", `{"text":"buy milk"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", rec.Code)
	}
	var created Note
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID != 1 || created.Text != "buy milk" {
		t.Fatalf("created = %+v", created)
	}

	rec = do(t, h, "GET", "/notes", "")
	var notes []Note
	if err := json.Unmarshal(rec.Body.Bytes(), &notes); err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Text != "buy milk" {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestCreateNoteRejectsBadInput(t *testing.T) {
	h := NewServer(&Store{})
	for _, body := range []string{``, `not json`, `{"text":"   "}`} {
		if rec := do(t, h, "POST", "/notes", body); rec.Code != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", body, rec.Code)
		}
	}
}
