// guaranalink: encurtador de URLs com persistência em SQLite, contagem de
// cliques, expiração, código personalizado e remoção protegida por token.
//
//	guaranalink serve   [-addr :8080] [-db guaranalink.db] [-base-url http://localhost:8080]
//	guaranalink criar   <url> [-codigo abc] [-expira-em-horas 24]
//	guaranalink listar
//	guaranalink info    <codigo>
//	guaranalink remover <codigo>
//
// Variáveis de ambiente: GUARANALINK_DB, GUARANALINK_BASE_URL, GUARANALINK_TOKEN.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"
)

const versao = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		uso()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = cmdServe(os.Args[2:])
	case "criar":
		err = cmdCriar(os.Args[2:])
	case "listar":
		err = cmdListar(os.Args[2:])
	case "info":
		err = cmdInfo(os.Args[2:])
	case "remover":
		err = cmdRemover(os.Args[2:])
	case "versao", "--version":
		fmt.Println("guaranalink", versao)
	case "-h", "--help", "ajuda":
		uso()
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n\n", os.Args[1])
		uso()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func uso() {
	fmt.Fprint(os.Stderr, `guaranalink — encurtador de URLs

Comandos:
  serve     sobe a API HTTP
  criar     cria um link pela linha de comando
  listar    lista os links mais recentes
  info      mostra cliques e datas de um código
  remover   apaga um link (serve também pela API com token)
  versao    mostra a versão

Use "guaranalink <comando> -h" para as opções de cada comando.
`)
}

func padrao(env, def string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	return def
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", padrao("GUARANALINK_ADDR", ":8080"), "endereço de escuta")
	db := fs.String("db", padrao("GUARANALINK_DB", "guaranalink.db"), "arquivo do banco SQLite")
	base := fs.String("base-url", padrao("GUARANALINK_BASE_URL", "http://localhost:8080"), "URL pública usada nos links curtos")
	token := fs.String("token", padrao("GUARANALINK_TOKEN", ""), "token para remover links pela API (vazio = desativado)")
	_ = fs.Parse(args)

	store, err := AbrirStore(*db)
	if err != nil {
		return err
	}
	defer store.Fechar()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           (&Servidor{Store: store, BaseURL: *base, Token: *token}).Rotas(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	erroServ := make(chan error, 1)
	go func() { erroServ <- srv.ListenAndServe() }()
	log.Printf("guaranalink %s em %s (banco %s)", versao, *addr, *db)

	sinal := make(chan os.Signal, 1)
	signal.Notify(sinal, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-erroServ:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-sinal:
		log.Println("encerrando...")
		return Desligar(srv, 10*time.Second)
	}
}

func cmdCriar(args []string) error {
	fs := flag.NewFlagSet("criar", flag.ExitOnError)
	db := fs.String("db", padrao("GUARANALINK_DB", "guaranalink.db"), "arquivo do banco SQLite")
	base := fs.String("base-url", padrao("GUARANALINK_BASE_URL", "http://localhost:8080"), "URL pública")
	codigo := fs.String("codigo", "", "código personalizado (opcional)")
	expira := fs.Float64("expira-em-horas", 0, "expiração em horas (0 = nunca)")
	_ = fs.Parse(reordenar(args))
	if fs.NArg() != 1 {
		return errors.New("uso: guaranalink criar <url> [opções]")
	}
	if !urlValida(fs.Arg(0)) {
		return errors.New("URL deve começar com http:// ou https://")
	}
	store, err := AbrirStore(*db)
	if err != nil {
		return err
	}
	defer store.Fechar()
	var exp *time.Time
	if *expira > 0 {
		t := time.Now().Add(time.Duration(*expira * float64(time.Hour)))
		exp = &t
	}
	l, err := store.Criar(fs.Arg(0), *codigo, exp)
	if err != nil {
		return err
	}
	fmt.Printf("%s/%s\n", trimBarra(*base), l.Codigo)
	return nil
}

func cmdListar(args []string) error {
	fs := flag.NewFlagSet("listar", flag.ExitOnError)
	db := fs.String("db", padrao("GUARANALINK_DB", "guaranalink.db"), "arquivo do banco SQLite")
	_ = fs.Parse(args)
	store, err := AbrirStore(*db)
	if err != nil {
		return err
	}
	defer store.Fechar()
	links, err := store.Listar(100)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "CÓDIGO\tCLIQUES\tCRIADO EM\tEXPIRA EM\tURL")
	for _, l := range links {
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\n", l.Codigo, l.Cliques, l.CriadoEm.Format("2006-01-02 15:04"), formatarExpiracao(l.ExpiraEm), l.URL)
	}
	return tw.Flush()
}

func cmdInfo(args []string) error {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	db := fs.String("db", padrao("GUARANALINK_DB", "guaranalink.db"), "arquivo do banco SQLite")
	_ = fs.Parse(reordenar(args))
	if fs.NArg() != 1 {
		return errors.New("uso: guaranalink info <codigo>")
	}
	store, err := AbrirStore(*db)
	if err != nil {
		return err
	}
	defer store.Fechar()
	l, err := store.Consultar(fs.Arg(0))
	if err != nil {
		return err
	}
	fmt.Printf("código:    %s\nurl:       %s\ncliques:   %d\ncriado em: %s\nexpira em: %s\n",
		l.Codigo, l.URL, l.Cliques, l.CriadoEm.Format(time.RFC3339), formatarExpiracao(l.ExpiraEm))
	return nil
}

func cmdRemover(args []string) error {
	fs := flag.NewFlagSet("remover", flag.ExitOnError)
	db := fs.String("db", padrao("GUARANALINK_DB", "guaranalink.db"), "arquivo do banco SQLite")
	_ = fs.Parse(reordenar(args))
	if fs.NArg() != 1 {
		return errors.New("uso: guaranalink remover <codigo>")
	}
	store, err := AbrirStore(*db)
	if err != nil {
		return err
	}
	defer store.Fechar()
	if err := store.Remover(fs.Arg(0)); err != nil {
		return err
	}
	fmt.Println("removido:", fs.Arg(0))
	return nil
}

// reordenar permite flags depois dos argumentos posicionais (ex.: criar URL -codigo x).
func reordenar(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		if len(args[i]) > 1 && args[i][0] == '-' {
			flags = append(flags, args[i])
			if i+1 < len(args) && !(len(args[i+1]) > 1 && args[i+1][0] == '-') {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, args[i])
		}
	}
	return append(flags, pos...)
}

func formatarExpiracao(t *time.Time) string {
	if t == nil {
		return "nunca"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func trimBarra(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
