package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

// Link é um endereço encurtado.
type Link struct {
	Codigo   string    `json:"codigo"`
	URL      string    `json:"url"`
	Cliques  int       `json:"cliques"`
	CriadoEm time.Time `json:"criado_em"`
	ExpiraEm time.Time `json:"expira_em,omitempty"`
}

var (
	ErrNaoEncontrado = errors.New("link não encontrado")
	ErrExpirado      = errors.New("link expirado")
)

// Store guarda os links em memória, protegido por mutex.
type Store struct {
	mu    sync.Mutex
	links map[string]*Link
	agora func() time.Time
}

func NewStore() *Store {
	return &Store{links: map[string]*Link{}, agora: time.Now}
}

// Criar gera um código curto único e registra o link.
func (s *Store) Criar(url string, expiraEm time.Time) (*Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < 5; i++ {
		codigo, err := codigoAleatorio(6)
		if err != nil {
			return nil, err
		}
		if _, existe := s.links[codigo]; existe {
			continue
		}
		l := &Link{Codigo: codigo, URL: url, CriadoEm: s.agora().UTC(), ExpiraEm: expiraEm}
		s.links[codigo] = l
		cp := *l
		return &cp, nil
	}
	return nil, errors.New("não foi possível gerar código único")
}

// Resolver devolve a URL de destino e conta um clique.
func (s *Store) Resolver(codigo string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[codigo]
	if !ok {
		return "", ErrNaoEncontrado
	}
	if !l.ExpiraEm.IsZero() && s.agora().After(l.ExpiraEm) {
		return "", ErrExpirado
	}
	l.Cliques++
	return l.URL, nil
}

// Consultar devolve as estatísticas sem contar clique.
func (s *Store) Consultar(codigo string) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[codigo]
	if !ok {
		return Link{}, ErrNaoEncontrado
	}
	return *l, nil
}

func codigoAleatorio(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n], nil
}
