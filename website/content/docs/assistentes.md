---
title: Claude e ChatGPT
lead: Deixe um assistente ler a conta e pergunte com as suas palavras.
---

O Tract fala MCP, o padrão que os assistentes usam para ler outros sistemas. Não há nada para instalar, e nenhuma senha ou chave sai do Tract.

## Ligar o Claude

Funciona em qualquer plano do Claude.

:::passos
### Copie o endereço

```text Endereço
{{api}}/mcp
```

### Adicione como conector

No Claude, abra [Conectores](https://claude.ai/customize/connectors), escolha **Adicionar conector personalizado** e cole o endereço. Colar numa conversa não funciona.

### Permita a leitura

Clique em **Conectar**. O Tract abre, mostra quem está pedindo e pergunta se você permite.
:::

No Claude Code, um comando basta:

```bash Terminal
claude mcp add --transport http tract {{api}}/mcp
```

O ChatGPT só aceita um endereço próprio nos planos Business, Enterprise e Edu, e quem adiciona é um administrador.

## O que perguntar

- O que não bateu este mês?
- Quais vendas de dezembro ainda não caíram no banco?
- O cartão cobrou a taxa que eu contratei?

## O que ele pode fazer

Só ler, e só o que a pessoa que ligou pode ver. Ele não decide casos, não movimenta dinheiro e não vê senhas, chaves, cobranças nem usuários.

| Ferramenta | Responde |
|---|---|
| `resumo_da_conciliacao` | como está cada fonte |
| `listar_divergencias` | o que não bateu, um por um |
| `listar_conciliacoes` | as conferências feitas |
| `pares_para_revisar` | pares que esperam uma pessoa |
| `listar_fechamentos` | os períodos assinados |
| `buscar_pagamentos` | pagamentos, taxas e estornos |
| `conferir_taxas` | o que foi cobrado contra o contrato |
| `saldos_do_livro` e `lancamentos_do_livro` | o livro da conta, só para donos |

O que o assistente lê vai para a empresa dele e segue as regras de privacidade de lá. Você desliga quando quiser em **Assistentes**, e vale na hora.

## Esta documentação também

Cada página tem o botão **Copiar página**, que copia o texto pronto para colar num assistente. A lista de todas fica em [llms.txt](/llms.txt).
