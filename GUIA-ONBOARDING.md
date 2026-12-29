# Guia de onboarding — da instalação à primeira conciliação

Este guia leva do zero até uma conciliação rodando sozinha: você conecta a AbacatePay, o Tract importa o extrato, casa contra o seu ledger e te diz o que precisa de investigação.

Tempo: cerca de 15 minutos, mais o que a primeira compilação levar. O que você precisa ter em mãos:

- Docker e Docker Compose
- Uma chave de API da AbacatePay (`abc_dev_...` no modo de teste, ou a chave de produção)
- Um ledger com movimentações — se estiver vazio, leia a seção [O primeiro dia](#o-primeiro-dia) antes de concluir que algo quebrou

---

## 1. Subir a stack

```bash
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract
docker compose -f docker-compose.dev.yaml up -d --build
```

Use o `docker-compose.dev.yaml`, não o `docker-compose.yaml`: o segundo puxa uma **imagem publicada** (`ghcr.io/miguellzzz72-source/tract:0.15.7`), que não contém o conector da AbacatePay nem a rota de onboarding. O arquivo `.dev` compila do código deste repositório, que é o que você acabou de clonar.

O que acontece na primeira subida:

1. O serviço `init` gera um `tract.json` com a conexão do Postgres e do Redis.
2. O `migration` aplica as migrações (`tract migrate up`).
3. O `server` sobe a API na porta **5004**.
4. O `worker` sobe na porta **5001** — é ele que roda o pull agendado.

Confirme que subiu:

```bash
curl -s localhost:5004/health
```

A primeira subida compila o binário dentro do Docker e leva alguns minutos; as seguintes são rápidas. Se a resposta for vazia ou um erro de conexão, veja o log: `docker compose -f docker-compose.dev.yaml logs server`.

> O compose de desenvolvimento publica as portas 80 e 443 além da 5004. Se alguma delas já estiver em uso na sua máquina, remova essas linhas do serviço `server` no `docker-compose.dev.yaml` — a API continua acessível pela 5004.

---

## 2. Pegar a chave da API

O `init` **gera uma chave e liga a autenticação** na primeira subida, e a imprime uma única vez:

```
  API key (X-Tract-Key): <chave-gerada-pelo-init>
```

Ela também está em `tract.json`, em `server.secret_key`, e o arquivo é criado com permissão `600` — ele contém a senha do banco e a chave. Guarde a chave agora; ela não é impressa de novo.

```bash
export TRACT_KEY="a-chave-que-o-init-imprimiu"
curl -s -H "X-Tract-Key: $TRACT_KEY" localhost:5004/health
curl -s -H "X-Tract-Key: $TRACT_KEY" localhost:5004/reconciliation/sources
```

Se você já tinha um `tract.json`, o `init` não mexe nele — a chave é a que estiver lá. E se o seu arquivo não tiver `secure: true`, **ligue**: sem isso a API responde a qualquer um que alcance a porta.

> `secret_key` é a chave mestra do deployment, não uma chave por cliente. Um deployment serve um cliente — é essa a arquitetura hoje.

### Prefere uma tela?

Abra http://localhost:5004/app/. No primeiro acesso, o console pede essa chave e cria o seu usuário; depois disso, você entra com e-mail e senha. Dá para subir extrato, importar o livro, conciliar, resolver achados e assinar o fechamento por lá.

Para comparar com um livro importado, e para usar os dados de exemplo, defina `TRACT_RECONCILIATION_CANDIDATE_SOURCE=erp` nos serviços `server` e `worker`. Sem isso, os extratos são comparados com o ledger do próprio Tract.

## 3. Conectar a AbacatePay

Um campo. O Tract já sabe o endpoint, a autenticação, a paginação e o formato do payload; você só entrega o token.

```bash
curl -X POST localhost:5004/reconciliation/connect/abacatepay \
  -H "X-Tract-Key: $TRACT_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"token": "SUA_CHAVE_ABACATEPAY"}'
```

O `201` traz a fonte criada e **a primeira conciliação já feita**:

```json
{
  "source": { "source_id": "src_...", "kind": "abacatepay",
              "currency": "BRL", "precision": 100, "active": true },
  "first_pull": {
    "run_id": "run_...",
    "records": 12, "matched": 10, "review": 1, "unmatched": 1,
    "findings_open": 2, "findings_high": 1,
    "needs_investigation": [
      { "exception_id": "exc_...", "kind": "missing_in_ledger",
        "severity": "high", "amount": "400.00",
        "explanation": "linha DOC-9 de 400.00 sem lançamento no livro",
        "suggestion": "lançar a entrada que falta" }
    ]
  }
}
```

Se o token estiver errado, a resposta é imediata e **nada é criado**:

| Status | Código | O que fazer |
|---|---|---|
| `400` | `GEN_MALFORMED_REQUEST` | o campo `token` está vazio |
| `422` | `RECON_PROVIDER_REJECTED` | a AbacatePay recusou a chave — confira no painel dela |
| `502` | `RECON_PROVIDER_UNREACHABLE` | a AbacatePay não respondeu; o problema não é a sua chave |

Um nome opcional ajuda a distinguir duas contas: `{"token": "...", "name": "Loja Centro"}`.

---

## 4. Ler o resultado

O `run` é uma passagem da conciliação. Ele guarda cada par que propôs e o porquê.

```bash
# todos os runs desta fonte
curl -s -H "X-Tract-Key: $TRACT_KEY" "localhost:5004/reconciliation/runs" | jq

# os pares do run, com a evidência de cada um
curl -s -H "X-Tract-Key: $TRACT_KEY" "localhost:5004/reconciliation/runs/$RUN_ID/pairs" | jq

# o que precisa de investigação
curl -s -H "X-Tract-Key: $TRACT_KEY" "localhost:5004/reconciliation/runs/$RUN_ID/exceptions" | jq

# o resumo por severidade, para um painel
curl -s -H "X-Tract-Key: $TRACT_KEY" "localhost:5004/reconciliation/runs/$RUN_ID/exceptions/summary" | jq
```

Um par tem três desfechos possíveis, e cada um quer uma coisa diferente de você:

| Status | Significa | O que fazer |
|---|---|---|
| `matched` | o valor e a data batem; o par é automático | nada, se você confia no casamento |
| `review` | há um par plausível, mas algo não fecha | confirmar ou rejeitar: `POST /reconciliation/pairs/:id/review` |
| `ambiguous` | mais de um lançamento explica a linha igualmente bem | escolher, ou lançar o que falta |

Confirmar ou rejeitar um par exige o nome de quem decidiu — uma decisão sem nome não é trilha de auditoria:

```bash
curl -X POST "localhost:5004/reconciliation/pairs/$PAIR_ID/review" \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"decision": "confirmed", "reviewer": "ana@finance"}'
```

E as divergências vêm em cinco tipos, cada uma com explicação e sugestão escritas para o seu caso:

| Tipo | Severidade | O que é |
|---|---|---|
| `missing_in_ledger` | alta | o banco mostrou dinheiro que o livro não tem |
| `orphan_in_ledger` | alta | o livro tem um lançamento que o banco nunca mostrou |
| `ambiguous_match` | média | mais de um lançamento explica a linha |
| `amount_mismatch` | média | o par foi aceito mas os valores diferem — normalmente uma taxa |
| `date_mismatch` | baixa | o par está a mais de dois dias — liquidação tardia |

Fechar um achado exige **motivo escrito e responsável nomeado**. Sem isso o Tract recusa: "resolvido" sem explicação é indistinguível de "ignorado sem olhar", e é essa linha que um auditor lê meses depois.

```bash
curl -X POST "localhost:5004/reconciliation/exceptions/$EXC_ID/resolve" \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"status": "resolved", "resolution": "lançado manualmente no dia 30, ver DOC-9",
       "reviewer": "ana@finance"}'
```

`status` aceita `resolved` (você corrigiu) ou `ignored` (você decidiu que não é problema). Os dois exigem `resolution`: a diferença entre "resolvido" e "ignorado" é a frase que fica no registro. Um achado fechado recusa uma segunda decisão com `409` — a decisão é assinada, e reescrevê-la apagaria quem aprovou o quê.

---

## 5. Deixar rodando sozinho

Até aqui você puxou na mão. O produto é a conciliação que já aconteceu quando você abre a tela.

**Agendamento** — o worker já traz um cron diário às 06:00. Para mudar:

```yaml
# docker-compose.dev.yaml, no serviço worker
environment:
  TRACT_RECON_PULL_SCHEDULE: "0 7 * * *"   # cinco campos: min hora dia mês dia-da-semana
```

São cinco campos, não seis: o agendador rejeita um sexto com `expected exactly 5 fields`, e a recusa acontece na subida — o worker não inicia com um cron inválido.

**Tempo real (opcional)** — para não esperar o cron, cadastre um webhook na AbacatePay apontando para:

```
https://seu-dominio/reconciliation/webhooks/abacatepay/<SOURCE_ID>?webhookSecret=<SEGREDO>
```

Marque os eventos `checkout.completed`, `checkout.refunded` e `transparent.completed`. E configure o mesmo segredo no Tract:

```json
// tract.json
"reconciliation": { "webhook_secret": "o-mesmo-segredo-do-webhook" }
```

O evento **não grava o registro**: ele dispara um pull. É de propósito — o mesmo pagamento chegaria duas vezes, uma pelo pull com a identidade do extrato (`tran_x#0`) e outra pelo evento com a identidade da entrega, e a conciliação ficaria errada na direção que ninguém confere.

A URL precisa ser **HTTPS e pública** — a AbacatePay recusa `http://`, `localhost` e IPs privados na criação. Para testar na sua máquina, use `abacatepay listen` ou um túnel.

Sem segredo configurado o receptor **recusa tudo** (`503`). Isso é proposital: um endpoint que aceita qualquer coisa quando não está configurado é um gatilho público de conciliação.

**Notificação** — o Tract usa os mesmos canais das notificações de sistema, então não há nada de novo para configurar se você já tem um:

```json
// tract.json
"notification": {
  "webhook": { "url": "https://seu-endpoint/alertas", "headers": { "X-Assinatura": "..." } },
  "slack":   { "webhook_url": "https://hooks.slack.com/services/..." }
}
```

O aviso só sai quando há o que investigar: um dia em que tudo casou não manda mensagem. Se os dias tranquilos também chegassem na caixa, os dias ruins deixariam de ser lidos.

---

## 6. Fechar o período

Quando o resíduo chega a zero, o período pode ser fechado. O fechamento é um registro imutável: os números como estavam, os achados que estavam abertos, e quem assinou.

```bash
curl -X POST "localhost:5004/reconciliation/runs/$RUN_ID/close" \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"closed_by": "ana@finance"}'
```

A aritmética que ele aceita fica declarada no registro:

```
extrato − livro = diferença
diferença − ajustes aprovados = resíduo
```

Um resíduo diferente de zero é permitido — desde que venha com uma frase dizendo por quê (`422 RECON_CLOSE_NEEDS_NOTE`). Zero pode ser silencioso.

O fechamento recusa enquanto houver achado de severidade alta em aberto ou par que ninguém julgou, e **nomeia quais**. "Fechado" com uma linha de 400,00 que ninguém olhou é pior que "não fechado".

---

## O primeiro dia

Duas coisas costumam surpreender na primeira execução, e nenhuma é defeito.

**Tudo aparece como `missing_in_ledger`.** Se o seu ledger ainda não tem as movimentações que o extrato mostra, cada linha do extrato é uma linha sem par no livro — que é exatamente o que o Tract deve reportar. Alimente o ledger com os lançamentos correspondentes e rode de novo:

```bash
curl -X POST "localhost:5004/reconciliation/sources/$SOURCE_ID/pull" \
  -H "X-Tract-Key: $TRACT_KEY"
curl -X POST "localhost:5004/reconciliation/sources/$SOURCE_ID/match" \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' -d '{"tolerance": "2.90"}'
```

O `tolerance` existe porque uma liquidação desconta taxa: 100,00 cobrado, 97,10 liquidado, 2,90 de taxa.

**O extrato é de hoje, não do mês.** Por padrão o pull cobre o dia de ontem e hoje (`window_days: 1`). Para trazer um histórico, aumente na fonte:

```bash
curl -X PUT "localhost:5004/reconciliation/sources/$SOURCE_ID" \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"name": "AbacatePay", "kind": "abacatepay", "currency": "BRL", "precision": 100,
       "config": {"headers": {"Authorization": "********"}, "window_days": 30}}'
```

O `********` no header significa **"mantenha a credencial que já está gravada"**. O token nunca volta pela API, então essa é a forma de editar a fonte sem reenviá-lo. Trocar por um valor real rotaciona a chave.

---

## Problemas comuns

| Resposta | Causa | Correção |
|---|---|---|
| `422 RECON_PROVIDER_REJECTED` | a AbacatePay recusou a chave | confira a chave no painel; o modo de teste usa `abc_dev_` |
| `502 RECON_PROVIDER_UNREACHABLE` | a AbacatePay não respondeu | tente de novo; se persistir, é rede ou indisponibilidade do provedor |
| `409 RECON_SOURCE_PRECISION_LOCKED` | tentou mudar `precision` numa fonte que já tem registros | crie uma fonte nova; a precisão antiga não pode ser reescalada |
| `409 RECON_CLOSE_BLOCKED` | há achado grave aberto ou par não julgado | a mensagem lista quais |
| `422 RECON_CLOSE_NEEDS_NOTE` | o resíduo não é zero e não veio com motivo | inclua `note` explicando |
| `404 RECON_CLOSE_NOT_FOUND` | o run ainda não foi fechado | é a resposta normal de um run aberto |

Logs:

```bash
docker compose -f docker-compose.dev.yaml logs -f server   # a API
docker compose -f docker-compose.dev.yaml logs -f worker   # o pull e as notificações
```

O worker registra uma linha por execução agendada:

```
reconciliation pull: 1 source(s): 1 pulled, 12 record(s) stored, 0 already known, 1 matched
```

---

## O que está pronto e o que não está

Pronto e verificado contra a API real da AbacatePay: conectar, importar com paginação, casar contra o ledger, listar divergências com explicação, resolver com assinatura, fechar o período, agendar e notificar.

O receptor confere **as duas provas** que a AbacatePay envia: o `secret` (origem) e a assinatura HMAC-SHA256 sobre o corpo bruto (integridade). A chave da assinatura é pública e igual para todas as contas, então ela não substitui o secret — as duas juntas é que fecham.

Não está pronto: adaptadores para outros provedores. O segundo custa cerca de um dia, porque o contrato já existe.

Se algo neste guia não funcionar como descrito, o problema é do guia e vale abrir uma issue.
