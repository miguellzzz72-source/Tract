# Como rodar o Tract nesta máquina (Windows)

Status: **funcionando e validado** em 06/12/2026.

---

## 1. O que foi instalado (tudo portátil, sem admin)

| Componente | Versão | Caminho |
|---|---|---|
| Go | 1.25.14 (windows/amd64) | `C:\Users\davif\toolchain\go` |
| Redis | 8.12.1 (build Windows) | `C:\Users\davif\toolchain\redis\Redis-8.12.1-Windows-x64-msys2` |
| PostgreSQL | 17.11 (já existia via Chocolatey) | `C:\Program Files\PostgreSQL\17` |
| Binário do Tract | compilado do fonte | `C:\Users\davif\tract-runtime\tract.exe` |
| Cluster Postgres | 17, UTF8 | `C:\Users\davif\tract-pgdata` |

Credenciais locais de desenvolvimento:
- Postgres: usuário `postgres`, senha `tract_local_dev_2026`, banco `tract`, schema `tract`
- Redis: `127.0.0.1:6379`, sem senha, `maxmemory-policy noeviction` (exigência do Asynq)
- Chave mestra da API: `tract_dev_master_key_2026` (header `X-Tract-Key`)

---

## 2. Subir e derrubar

```powershell
cd C:\Users\davif\tract-runtime
powershell -ExecutionPolicy Bypass -File .\start-tract.ps1
powershell -ExecutionPolicy Bypass -File .\stop-tract.ps1
```

O script sobe 4 processos e valida cada porta:

| Processo | Porta | Papel |
|---|---|---|
| `postgres.exe` | 5432 | banco |
| `redis-server.exe` | 6379 | fila (Asynq) |
| `tract.exe start` | 5004 | API HTTP |
| `tract.exe workers` | 5001 | processamento assíncrono + dashboard |

Health check: `curl http://127.0.0.1:5004/health` → `{"status":"UP"}`
Dashboard da fila: `http://127.0.0.1:5001/monitoring`

---

## 3. Configuração (`C:\Users\davif\tract-runtime\tract.json`)

```json
{
  "project_name": "Tract",
  "data_source": { "dns": "postgres://postgres:tract_local_dev_2026@127.0.0.1:5432/tract?sslmode=disable" },
  "redis": { "dns": "127.0.0.1:6379" },
  "server": {
    "port": "5004",
    "secure": true,
    "secret_key": "tract_dev_master_key_2026"
  },
  "transaction": {
    "hash_chain": { "enabled": true, "poll_interval": 2000000000, "trailing_delay": 2000000000 }
  }
}
```

> O Tract lê `./tract.json` relativo ao diretório de trabalho. Rode o binário a partir de `C:\Users\davif\tract-runtime`.

---

## 4. Armadilhas encontradas (e por que cada uma quebrava o build/execução)

1. **`go build .` gera uma biblioteca, não um executável.**
   A raiz do repositório é `package tract` (biblioteca). O `main` está em `./cmd`.
   → Correto: `go build -o tract.exe ./cmd` (o comando completo está na seção 6).

2. **`error obtaining VCS status`**
   A pasta não é um repositório git.
   → `-buildvcs=false`.

3. **`fatal error: out of memory` / `errno=1455` (`ERROR_NO_SYSTEM_RESOURCES`)**
   O compilador roda 1 processo por CPU (8 aqui) e estoura o limite de commit do Windows.
   → `-p 1` + `GOGC=20` + `GOMAXPROCS=2`. Build leva ~15 min, mas passa.

4. **PostgreSQL morria logo após subir** (`0xC000013A` no *logical replication launcher*).
   O processo era filho do shell e recebia Ctrl+C quando o console fechava.
   → Rodar destacado (fora do job object do shell) + `wal_level=minimal`, `max_wal_senders=0`.

5. **Redis 5.0 do Windows não serve.**
   Asynq v0.25.1 usa `XAUTOCLAIM`, que exige Redis ≥ 6.2. O port antigo (tporadowski 5.0.14) não funciona.
   → Build 8.12.1 do projeto `redis-windows`.

6. **Redis rejeita caminhos POSIX.**
   O shell reescreve argumentos de path (`/c/...`). Passe só flags, sem arquivo de config.

7. **`time.Duration` no JSON é nanossegundos (número), não string.**
   `"poll_interval": "2s"` → `cannot unmarshal string into ... time.Duration`.
   → `"poll_interval": 2000000000`.

8. **`@World` não existe neste código.**
   Não há conta externa mágica. O funding é feito com `"allow_overdraft": true` numa conta de contrapartida
   que fica negativa — o que mantém a soma dos saldos em zero.

9. **Transações enfileiradas geram um registro espelho com sufixo `_q`.**
   O registro pai permanece `QUEUED` para sempre; quem aplica é o `_q`.
   → Para teste determinístico use `"skip_queue": true` e a resposta já vem `APPLIED`.

10. **`reference` é único globalmente** (constraint `idx_transactions_reference_unique`).
    Reutilizar uma referência retorna `409 TXN_DUPLICATE_REFERENCE`. Isso é idempotência funcionando, não bug.

---

## 5. Resultado da validação ponta a ponta

Teste executado (`C:\Users\davif\tract-runtime\e2e_test.py`):

```
[1] POST /ledgers                 -> 201
[2] POST /balances (Alice)        -> 201
[2] POST /balances (Bob)          -> 201
[2] POST /balances (MundoExterno) -> 201
[3] POST /transactions (aporte)   -> 201  APPLIED
[4] POST /transactions (transf.)  -> 201  APPLIED

SALDOS FINAIS
  Alice          =   75,000.00 USD
  Bob            =   25,000.00 USD
  MundoExterno   = -100,000.00 USD
  SOMA           =        0.00 USD   <- invariante de partidas dobradas OK
```

Autenticação:

```
GET /ledgers  sem chave         -> 401
GET /ledgers  chave errada      -> 401
GET /ledgers  chave mestra      -> 200
```

Cadeia de hash (`tract verify-chain`):

```
chain verified: 10 transactions sealed, head 0ab6d505...b063d at seq 10
```

Teste de adulteração (as duas camadas de defesa):

```
-- 1) UPDATE direto no banco
ERRO: Cannot modify transaction data. Only meta_data and chain fields can be updated.
   (trigger prevent_transaction_update)

-- 2) corrompendo chain_hash de propósito
chain BROKEN at seq 5 (txn txn_8ffd7b9e...): recomputed hash does not match stored chain_hash
   (restaurado -> volta a "chain verified")
```

### Workflow durável (motor de workflow sobre o ledger)

A migração do workflow (`sql/1794000000.sql`) já foi aplicada. Preparar as contas e rodar o exemplo:

```bash
cd C:\Users\davif\tract-runtime
python demo_setup.py
tract.exe workflow run ..\tract-main\demo\marketplace_payment.json --input "{\"amount\":1000,\"precision\":100,\"currency\":\"BRL\"}"
```

`demo_setup.py` cria os balances `@tract_demo_*` no **General Ledger** (`general_ledger_id`) — é a única ledger onde `indicator` é permitido, e é o papel dele: ser o plano de contas global. O script é idempotente: reaproveita contas e funding já existentes.

Resultado observado:

```
NODE                   TRY  STATUS      DETAIL
settle                 1    succeeded   status=APPLIED transaction_id=txn_220ddc13-...
status  completed

buyer         0.00 BRL
seller      850.00 BRL      <- 85%
platform    150.00 BRL      <- 15%
external -1,000.00 BRL
TOTAL         0.00 BRL
```

O journal fica em `tract.workflow_steps` (1 linha por tentativa). Teste de compensação (`demo/compensation_demo.json`): um `ledger.transfer` seguido de uma atividade inexistente gera `status compensated`; a transação de reversão aparece com `reference = <txn original>_refund` e os saldos voltam ao estado inicial.

---

## 5.1 Rodar a suíte de testes

A suíte não roda sem Postgres, Redis e Typesense, e um teste que falha por falta de serviço não diz nada sobre o código. O `README` diz isso na seção de testes; o que segue é o atalho nesta máquina.

**Com o Redis desta instalação:**

```bash
"C:/Users/davif/toolchain/redis/Redis-8.12.1-Windows-x64-msys2/redis-server.exe" \
  --port 6379 --maxmemory-policy noeviction --save "" --appendonly no &
go test -vet=off -short ./...
```

**Sem instalar nada** — `scripts/devredis` sobe um Redis em memória usando o `miniredis` que já é dependência de teste:

```bash
go run ./scripts/devredis &
go test -vet=off -short ./...
```

O `devredis` serve para os pacotes que só usam fila e cache. Para o `api`, prefira o Redis real: o Asynq usa `XAUTOCLAIM` e scripts Lua, e o `miniredis` não cobre tudo — o teste pode falhar por limitação do dublê, não do código.

**Cuidado com a leitura do resultado:** `--- FAIL` sem serviço no ar é ambiente, não defeito. Antes de tratar uma falha como bug, confira se Postgres, Redis e Typesense estão respondendo.

---

## 6. Recompilar do zero

```bash
cd /c/Users/davif/tract-main
export PATH="/c/Users/davif/toolchain/go/bin:$PATH"
export GOGC=20 GOMAXPROCS=2
go build -p 1 -buildvcs=false -o /c/Users/davif/tract-runtime/tract.exe ./cmd
```

Migrations (idempotente; aplica todo o diretório `sql/`):

```bash
cd /c/Users/davif/tract-runtime
./tract.exe migrate up
```

---

## 7. Limitações desta instalação

- **Nada sobe automaticamente no boot.** `schtasks` está bloqueado por política de segurança e não há
  privilégio de administrador nesta sessão, então não foi possível registrar serviços do Windows.
  Os processos vivem enquanto a sessão/terminal viver. Para persistência real, com admin:
  `pg_ctl register` para o Postgres e o instalador do Memurai/Redis como serviço.
- **`server.ssl` está desligado** — HTTP puro em `127.0.0.1`. Não exponha essa porta.
- **Typesense não está rodando** — é opcional; busca full-text fica desativada (o código pula quando o DNS está vazio).
- **Sem observabilidade** — Jaeger/Prometheus/OTel desligados; não afetam o ledger.
