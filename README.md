# guaranalink

Encurtador de URLs em Go, com persistência em SQLite. Pode ser usado como API HTTP ou pela linha de comando.

- Códigos aleatórios ou personalizados (`minha-pagina`).
- Contagem de cliques, persistida entre reinícios.
- Expiração opcional por link.
- Remoção pela CLI ou pela API, protegida por token.
- Desligamento gracioso (SIGINT/SIGTERM) e log de cada requisição.

Dependências de runtime: nenhuma. O SQLite é o driver puro Go `modernc.org/sqlite`, sem cgo.

## Instalação

```sh
go install github.com/AdamGabriel1/guaranalink@latest
# ou, a partir do código:
make build   # gera ./guaranalink
```

## Uso pela linha de comando

```sh
guaranalink criar https://github.com/AdamGabriel1 -codigo github
guaranalink criar https://exemplo.com/artigo -expira-em-horas 24
guaranalink listar
guaranalink info github
guaranalink remover github
```

## Servidor

```sh
export GUARANALINK_TOKEN="$(openssl rand -hex 24)"
guaranalink serve -addr :8080 -db /var/lib/guaranalink/links.db -base-url https://ln.exemplo.com
```

| Método | Rota | Descrição |
|---|---|---|
| POST | `/api/links` | Cria. Corpo: `{"url": "...", "codigo": "opcional", "expira_em_horas": 24}` |
| GET | `/api/links` | Lista os 100 mais recentes |
| GET | `/api/links/{codigo}` | Estatísticas |
| DELETE | `/api/links/{codigo}` | Remove. Exige `Authorization: Bearer <token>` |
| GET | `/{codigo}` | Redireciona (302), conta o clique. 404 se não existe, 410 se expirou |
| GET | `/healthz` | Verificação de saúde |

Códigos personalizados têm de 3 a 32 caracteres (letras, números, `-` e `_`). Um código repetido retorna 409.

## Variáveis de ambiente

| Variável | Padrão | Uso |
|---|---|---|
| `GUARANALINK_DB` | `guaranalink.db` | Arquivo SQLite |
| `GUARANALINK_ADDR` | `:8080` | Endereço de escuta |
| `GUARANALINK_BASE_URL` | `http://localhost:8080` | URL pública usada nos links curtos |
| `GUARANALINK_TOKEN` | (vazio) | Habilita a remoção pela API |

## Desenvolvimento

```sh
make test   # gofmt, vet e testes com -race
```

## Licença

MIT. Veja [LICENSE](LICENSE).
