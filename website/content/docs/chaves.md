---
title: Chaves e permissões
lead: Cada sistema com a sua chave, e cada chave só com o que precisa.
---

Toda chamada leva a chave no cabeçalho `X-Tract-Key`:

```bash Terminal
curl "{{api}}/ledgers?limit=10" -H "X-Tract-Key: $TRACT_API_KEY"
```

As bibliotecas leem a chave de `TRACT_API_KEY` e o endereço de `TRACT_URL`. Sem `TRACT_URL`, elas falam com `{{api}}`.

## Criar uma chave

Só um dono da conta cria chaves, em **Chaves de API** no aplicativo. Você escolhe o nome, a permissão e a validade: 30 dias, 90 dias ou 1 ano.

| Permissão | O que abre |
|---|---|
| Só consultar a conciliação | ler extratos, conferências, casos e fechamentos |
| Enviar dados e conciliar | tudo isso, e enviar, conferir e decidir |
| Só consultar o livro próprio | ler livros, saldos, pessoas e transações |
| Registrar no livro próprio | tudo isso, e registrar |

O que a chave não pode fazer volta como `403`:

```json resposta 403
{
  "error": "Insufficient permissions for transactions:write",
  "error_detail": {
    "code": "AUTH_INSUFFICIENT_PERMISSIONS",
    "message": "Insufficient permissions for transactions:write"
  }
}
```

## Cuidar da chave

- Crie uma chave por sistema. Assim você revoga a de um sem parar os outros.
- Deixe a chave no servidor. No navegador ou no aplicativo do celular, qualquer pessoa consegue ler.
- O nome da chave aparece nas decisões que ela toma, então use o nome do sistema.
- A chave é revogada quando quem a criou é desativado, deixa de ser dono ou tem a senha trocada por outra pessoa.
- Uma empresa não enxerga nada de outra, seja qual for a chave.
