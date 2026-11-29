package main

import (
	"errors"
	"testing"
	"time"
)

func novoStore(t *testing.T) *Store {
	t.Helper()
	st, err := AbrirStore(t.TempDir() + "/teste.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Fechar() })
	return st
}

func TestCriarGeraCodigoELeEstatisticas(t *testing.T) {
	st := novoStore(t)
	l, err := st.Criar("https://example.com", "", nil)
	if err != nil || len(l.Codigo) != 7 {
		t.Fatalf("criar: %v, código %q", err, l.Codigo)
	}
	got, err := st.Consultar(l.Codigo)
	if err != nil || got.URL != "https://example.com" || got.Cliques != 0 {
		t.Fatalf("consultar: %+v, %v", got, err)
	}
}

func TestCodigoPersonalizadoDuplicado(t *testing.T) {
	st := novoStore(t)
	if _, err := st.Criar("https://a.com", "minha", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Criar("https://b.com", "minha", nil); !errors.Is(err, ErrCodigoEmUso) {
		t.Fatalf("esperava ErrCodigoEmUso, veio %v", err)
	}
}

func TestResolverContaCliquesEPersiste(t *testing.T) {
	caminho := t.TempDir() + "/p.db"
	st, _ := AbrirStore(caminho)
	st.Criar("https://x.com", "abc", nil)
	for i := 0; i < 3; i++ {
		if _, err := st.Resolver("abc"); err != nil {
			t.Fatal(err)
		}
	}
	st.Fechar()

	st2, err := AbrirStore(caminho) // reabre: os dados precisam sobreviver
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Fechar()
	got, _ := st2.Consultar("abc")
	if got.Cliques != 3 {
		t.Fatalf("cliques após reabrir: %d, esperado 3", got.Cliques)
	}
}

func TestExpiracao(t *testing.T) {
	st := novoStore(t)
	agora := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	st.agora = func() time.Time { return agora }
	exp := agora.Add(time.Hour)
	st.Criar("https://a.com", "exp", &exp)

	agora = agora.Add(2 * time.Hour)
	if _, err := st.Resolver("exp"); !errors.Is(err, ErrExpirado) {
		t.Fatalf("esperava ErrExpirado, veio %v", err)
	}
}

func TestRemoverEListar(t *testing.T) {
	st := novoStore(t)
	st.Criar("https://a.com", "um", nil)
	st.Criar("https://b.com", "dois", nil)
	links, _ := st.Listar(10)
	if len(links) != 2 {
		t.Fatalf("listar: %d links", len(links))
	}
	if err := st.Remover("um"); err != nil {
		t.Fatal(err)
	}
	if err := st.Remover("um"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("remover inexistente: %v", err)
	}
}
