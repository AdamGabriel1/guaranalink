# guaranalink

Encurtador de URLs em Go (biblioteca padrão). Guarda os links em memória, conta cliques e aceita expiração.

## Rotas

| Método | Rota | Descrição |
|---|---|---|
| POST | `/api/links` | Corpo `{"url": "https://...", "expira_em_horas": 24}` (expiração opcional) |
| GET | `/api/links/{codigo}` | Estatísticas: URL, cliques, datas |
| GET | `/{codigo}` | Redireciona (302) e conta o clique. 410 se expirado, 404 se não existe |

Só aceita `http://` e `https://`.

## Como rodar

```sh
go run . -addr :8080
go test ./...
```

## Limitações

Os dados somem ao reiniciar o servidor. Persistência em SQLite fica como próximo passo.
