package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func novoServidor(t *testing.T, token string) http.Handler {
	t.Helper()
	st, err := AbrirStore(t.TempDir() + "/api.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Fechar() })
	return (&Servidor{Store: st, BaseURL: "http://x.test", Token: token}).Rotas()
}

func TestFluxoCompleto(t *testing.T) {
	h := novoServidor(t, "segredo")

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://example.com/x","codigo":"exemplo"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("criar: status %d (%s)", rec.Code, rec.Body)
	}
	var criado struct {
		Curto string `json:"curto"`
	}
	json.Unmarshal(rec.Body.Bytes(), &criado)
	if criado.Curto != "http://x.test/exemplo" {
		t.Fatalf("curto: %q", criado.Curto)
	}

	for i := 0; i < 2; i++ {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/exemplo", nil))
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://example.com/x" {
			t.Fatalf("redirect: status %d, location %q", rec.Code, rec.Header().Get("Location"))
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/links/exemplo", nil))
	var l struct {
		Cliques int `json:"cliques"`
	}
	json.Unmarshal(rec.Body.Bytes(), &l)
	if l.Cliques != 2 {
		t.Fatalf("cliques esperado 2, veio %d", l.Cliques)
	}
}

func TestEntradasInvalidas(t *testing.T) {
	h := novoServidor(t, "")
	for _, corpo := range []string{
		`{"url":"javascript:alert(1)"}`,
		`{"url":"ftp://x.com"}`,
		`{"url":""}`,
		`{"url":"https://ok.com","codigo":"a b"}`,
		`not json`,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/links", strings.NewReader(corpo)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s deveria ser 400, veio %d", corpo, rec.Code)
		}
	}
}

func TestCodigoDuplicadoRetorna409(t *testing.T) {
	h := novoServidor(t, "")
	for i, want := range []int{http.StatusCreated, http.StatusConflict} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://a.com","codigo":"dup1"}`)))
		if rec.Code != want {
			t.Fatalf("tentativa %d: status %d, esperado %d", i, rec.Code, want)
		}
	}
}

func TestRemoverExigeToken(t *testing.T) {
	h := novoServidor(t, "segredo")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://a.com","codigo":"apagar"}`)))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("DELETE", "/api/links/apagar", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: %d", rec.Code)
	}

	req := httptest.NewRequest("DELETE", "/api/links/apagar", nil)
	req.Header.Set("Authorization", "Bearer segredo")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("com token: %d", rec.Code)
	}
}

func TestRemoverDesativadoSemToken(t *testing.T) {
	h := novoServidor(t, "")
	req := httptest.NewRequest("DELETE", "/api/links/qualquer", nil)
	req.Header.Set("Authorization", "Bearer ")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("remoção deveria estar desativada, veio %d", rec.Code)
	}
}

func TestCodigoInexistenteEHealth(t *testing.T) {
	h := novoServidor(t, "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/naoexiste", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperava 404, veio %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("healthz: %d", rec.Code)
	}
}
