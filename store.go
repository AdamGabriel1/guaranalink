package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Link é um endereço encurtado.
type Link struct {
	Codigo   string     `json:"codigo"`
	URL      string     `json:"url"`
	Cliques  int        `json:"cliques"`
	CriadoEm time.Time  `json:"criado_em"`
	ExpiraEm *time.Time `json:"expira_em,omitempty"`
}

var (
	ErrNaoEncontrado = errors.New("link não encontrado")
	ErrExpirado      = errors.New("link expirado")
	ErrCodigoEmUso   = errors.New("código já existe")
)

const alfabeto = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// Store persiste os links em SQLite.
type Store struct {
	db    *sql.DB
	agora func() time.Time
}

// AbrirStore abre (ou cria) o banco em path. Use ":memory:" para testes.
func AbrirStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite serializa escritas; uma conexão evita "database is locked".
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;
		CREATE TABLE IF NOT EXISTS links (
			codigo    TEXT PRIMARY KEY,
			url       TEXT NOT NULL,
			cliques   INTEGER NOT NULL DEFAULT 0,
			criado_em INTEGER NOT NULL,
			expira_em INTEGER
		);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparar banco: %w", err)
	}
	return &Store{db: db, agora: time.Now}, nil
}

func (s *Store) Fechar() error { return s.db.Close() }

// Criar gera um código curto e registra o link. codigo vazio = gerado aleatoriamente.
func (s *Store) Criar(url, codigo string, expiraEm *time.Time) (*Link, error) {
	if codigo != "" {
		return s.inserir(codigo, url, expiraEm)
	}
	for i := 0; i < 5; i++ {
		c, err := codigoAleatorio(7)
		if err != nil {
			return nil, err
		}
		l, err := s.inserir(c, url, expiraEm)
		if errors.Is(err, ErrCodigoEmUso) {
			continue
		}
		return l, err
	}
	return nil, errors.New("não foi possível gerar código único")
}

func (s *Store) inserir(codigo, url string, expiraEm *time.Time) (*Link, error) {
	agora := s.agora().UTC()
	var exp sql.NullInt64
	if expiraEm != nil {
		exp = sql.NullInt64{Int64: expiraEm.Unix(), Valid: true}
	}
	_, err := s.db.Exec(`INSERT INTO links (codigo, url, criado_em, expira_em) VALUES (?, ?, ?, ?)`,
		codigo, url, agora.Unix(), exp)
	if err != nil {
		if isUnique(err) {
			return nil, ErrCodigoEmUso
		}
		return nil, err
	}
	return &Link{Codigo: codigo, URL: url, CriadoEm: agora, ExpiraEm: expiraEm}, nil
}

// Resolver devolve a URL de destino e conta um clique.
func (s *Store) Resolver(codigo string) (string, error) {
	l, err := s.Consultar(codigo)
	if err != nil {
		return "", err
	}
	if l.ExpiraEm != nil && s.agora().After(*l.ExpiraEm) {
		return "", ErrExpirado
	}
	if _, err := s.db.Exec(`UPDATE links SET cliques = cliques + 1 WHERE codigo = ?`, codigo); err != nil {
		return "", err
	}
	return l.URL, nil
}

// Consultar devolve as estatísticas sem contar clique.
func (s *Store) Consultar(codigo string) (*Link, error) {
	row := s.db.QueryRow(`SELECT codigo, url, cliques, criado_em, expira_em FROM links WHERE codigo = ?`, codigo)
	l, err := escanear(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrado
	}
	return l, err
}

// Listar devolve os links mais recentes primeiro.
func (s *Store) Listar(limite int) ([]Link, error) {
	rows, err := s.db.Query(`SELECT codigo, url, cliques, criado_em, expira_em FROM links ORDER BY criado_em DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		l, err := escanear(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// Remover apaga um link pelo código.
func (s *Store) Remover(codigo string) error {
	res, err := s.db.Exec(`DELETE FROM links WHERE codigo = ?`, codigo)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

type escaneador interface {
	Scan(dest ...any) error
}

func escanear(e escaneador) (*Link, error) {
	var l Link
	var criado int64
	var expira sql.NullInt64
	if err := e.Scan(&l.Codigo, &l.URL, &l.Cliques, &criado, &expira); err != nil {
		return nil, err
	}
	l.CriadoEm = time.Unix(criado, 0).UTC()
	if expira.Valid {
		t := time.Unix(expira.Int64, 0).UTC()
		l.ExpiraEm = &t
	}
	return &l, nil
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func codigoAleatorio(n int) (string, error) {
	b := make([]byte, n)
	max := big.NewInt(int64(len(alfabeto)))
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alfabeto[v.Int64()]
	}
	return string(b), nil
}
