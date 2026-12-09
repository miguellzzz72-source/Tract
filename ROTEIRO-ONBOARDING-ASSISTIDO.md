# Roteiro — sessão de onboarding assistido

Uma sessão de 30 minutos com um cliente real, para sair com **um extrato verdadeiro conciliado** e **três respostas** que decidem o próximo mês de trabalho.

Não é demo. Demo mostra o que funciona; esta sessão descobre o que não funciona, com o dado de quem paga.

---

## Antes da chamada (15 min, na véspera)

- [ ] Stack de pé: `docker compose -f docker-compose.dev.yaml up -d --build`
- [ ] Chave em mãos: `curl -H "X-Tract-Key: $TRACT_KEY" localhost:5004/health`
- [ ] O cliente mandou, **antes** da call: um extrato de um mês fechado (CSV ou JSON) **e** a lista de lançamentos do mesmo período no ERP/livro dele
- [ ] Você abriu o CSV num editor e sabe quais colunas são valor, data e id
- [ ] `scripts/e2e-reconciliation.sh` passou (confirma que a stack está sã antes de culpar o dado do cliente)

**Sobre dado sensível:** o extrato tem nome de cliente e CPF. Peça permissão explícita, use um mês já fechado, e se possível rode com o arquivo local — não suba para nada hospedado. Se o cliente hesitar, ofereça anonimizar as colunas de nome/documento antes. Levantar isso você mesmo, antes dele perguntar, é o que separa "fornecedor" de "alguém que já fez isso".

---

## A sessão (30 min)

### 0–5 min · Enquadrar

Diga o que o produto faz e — mais importante — **o que ele não faz**:

> "Ele puxa o extrato do provedor, casa contra o seu livro, e lista o que não fecha com o motivo. Ele não lança nada no seu ERP e não decide por você: ele te entrega a lista curta do que precisa de decisão."

Isso evita a expectativa errada mais comum: que ele substitui o financeiro.

### 5–15 min · Rodar com o dado dele

**Se for conector (AbacatePay):**

```bash
curl -X POST localhost:5004/reconciliation/connect/abacatepay \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' \
  -d '{"token": "CHAVE_DO_CLIENTE", "name": "Nome da loja"}'
```

O `201` já volta com a primeira conciliação. Leia os números em voz alta.

**Se for arquivo (CSV):**

```bash
# 1. criar a fonte
curl -X POST localhost:5004/reconciliation/sources \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' -d '{
    "name": "Extrato do cliente", "kind": "file", "currency": "BRL", "precision": 100
  }'

# 2. subir
curl -X POST localhost:5004/reconciliation/sources/$SOURCE_ID/upload \
  -H "X-Tract-Key: $TRACT_KEY" -F "file=@extrato.csv"
```

Se o CSV não casar (colunas com nome próprio, valor em `1.234,56`), a fonte precisa do mapa:

```bash
curl -X PUT localhost:5004/reconciliation/sources/$SOURCE_ID \
  -H "X-Tract-Key: $TRACT_KEY" -H 'Content-Type: application/json' -d '{
    "name": "Extrato do cliente", "kind": "file", "currency": "BRL", "precision": 100,
    "config": {
      "amount_format": "br",
      "field_map": {
        "amount": "Valor (R$)",
        "date": "Data da venda",
        "external_id": "NSU",
        "description": "Descrição"
      }
    }
  }'
```

`field_map` diz "o valor está nesta coluna". Sem ele, o Tract procura `valor`, `amount`, `data`, `date` e alguns sinônimos — funciona em muitos extratos e falha nos que fogem do padrão.

### 15–25 min · Ler as divergências **juntos**

```bash
curl -s -H "X-Tract-Key: $TRACT_KEY" \
  "localhost:5004/reconciliation/runs/$RUN_ID/exceptions/summary"
curl -s -H "X-Tract-Key: $TRACT_KEY" \
  "localhost:5004/reconciliation/runs/$RUN_ID/exceptions" | head -40
```

Este é o momento que decide a compra. Não narre — **pergunte**: "esse aqui faz sentido para você?".

Cada achado traz uma explicação e uma sugestão escritas para o caso. Se o cliente disser "isso está errado", você achou um bug de regra. Se disser "isso acontece sempre, é a taxa", você achou uma regra que falta. Os dois são ouro, e você só descobre perguntando.

### 25–30 min · As seis perguntas

1. **"Quantas dessas divergências você resolve por mês, e quem resolve?"** — dimensiona a dor.
2. **"O que você faz hoje: planilha, ERP, ou não faz?"** — define o concorrente real (quase sempre é planilha).
3. **"Se isso rodasse todo dia às 6h e te mandasse um e-mail, o que você faria com a manhã livre?"** — testa se o valor é tempo ou é auditoria.
4. **"Quem mais precisa ver esse relatório além de você?"** — contador, sócio, auditor. Define multiusuário e permissão.
5. **"O que te faria parar de usar isso?"** — a resposta é a lista de requisitos que você não pensou.
6. **A estratégica, se for a AbacatePay:** *"Se a gente entregasse isso pronto para os seus lojistas, vocês ofereceriam na plataforma de vocês?"* — a resposta define se você constrói provisionamento (um deploy por cliente) ou multi-tenant (uma plataforma para milhares). **Pergunte antes de gastar três dias na escolha errada.**

---

## O que registrar (preencher na hora, não depois)

| Campo | |
|---|---|
| Cliente e quem estava na call | |
| Origem do extrato (conector / CSV) | |
| Linhas no extrato / casadas / em revisão / sem par | |
| Achados graves | |
| Quantos achados o cliente disse "isso é normal" | ← são regras que faltam |
| Quantos o cliente disse "isso está errado" | ← são bugs |
| Dor em horas/mês | |
| Concorrente real | |
| Resposta à pergunta 6 | |

---

## Depois da sessão, decida

- **Muitos "isso é normal"** → falta regra de tolerância/taxa. Trabalho de uma tarde, e o produto passa a acertar sozinho.
- **Muitos "isso está errado"** → bug de casamento. Prioridade absoluta: confiança se perde na primeira vez.
- **"Uso planilha e levo dois dias"** → você tem produto. O concorrente é o tempo de alguém.
- **"Meu ERP já faz isso"** → você tem um problema de posicionamento, não de código. Pergunte o que o ERP *não* faz.
- **Pergunta 6 = sim** → multi-tenant antes de provisionamento. Provisionamento só depois de 3–5 clientes pagantes.
- **Pergunta 6 = não** → provisionamento faz sentido; siga com um deploy por cliente.

---

## O sinal de que deu certo

Não é "gostei muito". É o cliente pedindo para rodar de novo no mês seguinte **sem você na sala**.

Se ele pedir isso, o produto existe. Se ele pedir uma demo para o sócio, você ainda está vendendo.
