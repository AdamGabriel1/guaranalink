package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func novoServidor(t *testing.T) (*servidor, http.Handler) {
	t.Helper()
	s := &servidor{store: NewStore()}
	return s, s.rotas()
}

func TestFluxoCompleto(t *testing.T) {
	_, h := novoServidor(t)

	req := httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://example.com/x"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar: status %d", rec.Code)
	}
	var l Link
	_ = json.Unmarshal(rec.Body.Bytes(), &l)

	for i := 0; i < 2; i++ {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/"+l.Codigo, nil))
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://example.com/x" {
			t.Fatalf("redirect: status %d, location %q", rec.Code, rec.Header().Get("Location"))
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/links/"+l.Codigo, nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	if l.Cliques != 2 {
		t.Fatalf("cliques esperado 2, veio %d", l.Cliques)
	}
}

func TestURLInvalida(t *testing.T) {
	_, h := novoServidor(t)
	for _, corpo := range []string{`{"url":"javascript:alert(1)"}`, `{"url":"ftp://x.com"}`, `{"url":""}`} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/links", strings.NewReader(corpo)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s deveria ser recusado, veio %d", corpo, rec.Code)
		}
	}
}

func TestExpiracao(t *testing.T) {
	st := NewStore()
	agora := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	st.agora = func() time.Time { return agora }
	l, _ := st.Criar("https://a.com", agora.Add(time.Hour))

	agora = agora.Add(2 * time.Hour)
	if _, err := st.Resolver(l.Codigo); err != ErrExpirado {
		t.Fatalf("esperava ErrExpirado, veio %v", err)
	}
}

func TestCodigoInexistente(t *testing.T) {
	_, h := novoServidor(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/naoexiste", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
}
