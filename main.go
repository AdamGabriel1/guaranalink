// guaranalink: encurtador de URLs com contagem de cliques e expiração.
//
//	POST /api/links            {"url": "...", "expira_em_horas": 24}
//	GET  /api/links/{codigo}   estatísticas
//	GET  /{codigo}             redireciona e conta o clique
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"net/url"
	"time"
)

type servidor struct{ store *Store }

func (s *servidor) rotas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/links", s.criar)
	mux.HandleFunc("GET /api/links/{codigo}", s.estatisticas)
	mux.HandleFunc("GET /{codigo}", s.redirecionar)
	return mux
}

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func erro(w http.ResponseWriter, status int, msg string) {
	responder(w, status, map[string]string{"erro": msg})
}

// urlValida aceita apenas http e https com host.
func urlValida(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *servidor) criar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL           string  `json:"url"`
		ExpiraEmHoras float64 `json:"expira_em_horas"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		erro(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if !urlValida(in.URL) {
		erro(w, http.StatusBadRequest, "URL deve começar com http:// ou https://")
		return
	}
	var expira time.Time
	if in.ExpiraEmHoras > 0 {
		expira = time.Now().Add(time.Duration(in.ExpiraEmHoras * float64(time.Hour)))
	}
	l, err := s.store.Criar(in.URL, expira)
	if err != nil {
		erro(w, http.StatusInternalServerError, err.Error())
		return
	}
	responder(w, http.StatusCreated, l)
}

func (s *servidor) estatisticas(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.Consultar(r.PathValue("codigo"))
	if errors.Is(err, ErrNaoEncontrado) {
		erro(w, http.StatusNotFound, err.Error())
		return
	}
	responder(w, http.StatusOK, l)
}

func (s *servidor) redirecionar(w http.ResponseWriter, r *http.Request) {
	destino, err := s.store.Resolver(r.PathValue("codigo"))
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		erro(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrExpirado):
		erro(w, http.StatusGone, err.Error())
	case err != nil:
		erro(w, http.StatusInternalServerError, err.Error())
	default:
		http.Redirect(w, r, destino, http.StatusFound)
	}
}

func main() {
	addr := flag.String("addr", ":8080", "endereço de escuta")
	flag.Parse()
	log.Printf("guaranalink em %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, (&servidor{store: NewStore()}).rotas()))
}
