package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Servidor expõe a API HTTP e o redirecionamento.
type Servidor struct {
	Store      *Store
	BaseURL    string // usada para montar o link curto devolvido pela API
	Token      string // se vazio, a rota de remoção fica desativada
	TamanhoMax int64
}

var codigoValido = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

func (s *Servidor) Rotas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { responder(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("POST /api/links", s.criar)
	mux.HandleFunc("GET /api/links", s.listar)
	mux.HandleFunc("GET /api/links/{codigo}", s.estatisticas)
	mux.HandleFunc("DELETE /api/links/{codigo}", s.remover)
	mux.HandleFunc("GET /{codigo}", s.redirecionar)
	return registrarLog(mux)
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

type respostaLink struct {
	*Link
	Curto string `json:"curto"`
}

func (s *Servidor) comCurto(l *Link) respostaLink {
	return respostaLink{Link: l, Curto: strings.TrimRight(s.BaseURL, "/") + "/" + l.Codigo}
}

func (s *Servidor) criar(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL           string  `json:"url"`
		Codigo        string  `json:"codigo"`
		ExpiraEmHoras float64 `json:"expira_em_horas"`
	}
	max := s.TamanhoMax
	if max == 0 {
		max = 1 << 14
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, max)).Decode(&in); err != nil {
		erro(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	if !urlValida(in.URL) {
		erro(w, http.StatusBadRequest, "URL deve começar com http:// ou https://")
		return
	}
	if in.Codigo != "" && !codigoValido.MatchString(in.Codigo) {
		erro(w, http.StatusBadRequest, "código deve ter de 3 a 32 caracteres: letras, números, - e _")
		return
	}
	var expira *time.Time
	if in.ExpiraEmHoras > 0 {
		t := time.Now().Add(time.Duration(in.ExpiraEmHoras * float64(time.Hour)))
		expira = &t
	}
	l, err := s.Store.Criar(in.URL, in.Codigo, expira)
	switch {
	case errors.Is(err, ErrCodigoEmUso):
		erro(w, http.StatusConflict, err.Error())
	case err != nil:
		log.Printf("erro ao criar link: %v", err)
		erro(w, http.StatusInternalServerError, "erro interno")
	default:
		responder(w, http.StatusCreated, s.comCurto(l))
	}
}

func (s *Servidor) listar(w http.ResponseWriter, r *http.Request) {
	links, err := s.Store.Listar(100)
	if err != nil {
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	out := make([]respostaLink, 0, len(links))
	for i := range links {
		out = append(out, s.comCurto(&links[i]))
	}
	responder(w, http.StatusOK, out)
}

func (s *Servidor) estatisticas(w http.ResponseWriter, r *http.Request) {
	l, err := s.Store.Consultar(r.PathValue("codigo"))
	if errors.Is(err, ErrNaoEncontrado) {
		erro(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	responder(w, http.StatusOK, s.comCurto(l))
}

func (s *Servidor) remover(w http.ResponseWriter, r *http.Request) {
	if s.Token == "" || r.Header.Get("Authorization") != "Bearer "+s.Token {
		erro(w, http.StatusUnauthorized, "token ausente ou inválido")
		return
	}
	err := s.Store.Remover(r.PathValue("codigo"))
	if errors.Is(err, ErrNaoEncontrado) {
		erro(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Servidor) redirecionar(w http.ResponseWriter, r *http.Request) {
	destino, err := s.Store.Resolver(r.PathValue("codigo"))
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		erro(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrExpirado):
		erro(w, http.StatusGone, err.Error())
	case err != nil:
		erro(w, http.StatusInternalServerError, "erro interno")
	default:
		http.Redirect(w, r, destino, http.StatusFound)
	}
}

// registrarLog grava método, caminho, status e duração de cada requisição.
func registrarLog(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		rw := &gravadorStatus{ResponseWriter: w, status: 200}
		h.ServeHTTP(rw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, rw.status, time.Since(inicio).Round(time.Microsecond))
	})
}

type gravadorStatus struct {
	http.ResponseWriter
	status int
}

func (g *gravadorStatus) WriteHeader(code int) {
	g.status = code
	g.ResponseWriter.WriteHeader(code)
}

// Desligar encerra o servidor esperando as requisições em andamento.
func Desligar(srv *http.Server, espera time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), espera)
	defer cancel()
	return srv.Shutdown(ctx)
}
