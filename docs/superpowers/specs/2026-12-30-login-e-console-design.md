# Login e console — desenho

Data: 30/12/2026. Estado: implementado durante a noite com as opções recomendadas na
spec de produto (self-hosted primeiro, português). Revise antes do merge.

## Intenção

Quem instala o Tract entra com e-mail e senha e faz a reconciliação inteira numa
tela, sem curl e sem colar chave de API.

## Base

Empilhado sobre `feat/account-isolation`. Sem cadastro público novo.

## Login

- Tabelas `tract.console_users` (e-mail único sem diferenciar maiúsculas, nome, hash
  bcrypt, papel, `owner_id` padrão `default`, desativado em) e
  `tract.console_sessions` (**hash** do token, usuário, expira em, token CSRF).
- Primeiro usuário: `POST /console/auth/bootstrap` exige a chave mestra e só funciona
  enquanto não existe usuário; papel `owner`.
- `POST /console/auth/login`, `/logout`, `GET /console/auth/me`, troca de senha.
- Cookie `HttpOnly`, `SameSite=Strict`, `Secure` quando a requisição é HTTPS; 12 h,
  renovado no uso, teto de 7 dias. Logout, troca de senha e desativação encerram as
  sessões.
- Toda escrita com cookie exige o cabeçalho `X-Tract-CSRF`.
- Senha de 12 a 72 caracteres. Limite de tentativas por IP e por e-mail. A resposta
  de falha é igual para e-mail inexistente e senha errada, com o mesmo custo.
- Requisição com `X-Tract-Key` segue como hoje; o cookie só vale sem ela.

## Papéis

A sessão vira um principal com os mesmos escopos das chaves, então permissão e
isolamento passam pelo caminho que já existe.

| Papel | Escopos |
|---|---|
| owner | reconciliation e billing (leitura e escrita), api-keys, usuários |
| finance | reconciliation (leitura e escrita), billing (leitura) |
| viewer | reconciliation (leitura) |

Usuários só alcançam conciliação, billing, chaves e usuários. O último `owner` ativo
não pode ser desativado nem rebaixado.

## Console

React em `console/` (Vite, como o `web/`), servido em `/app` a partir de
`console/dist` ou `TRACT_CONSOLE_DIR`; o Dockerfile passa a compilar e copiar.

Telas: entrar e primeiro acesso; início com primeiros passos; fontes (criar,
conectar provedor, subir extrato, importar livro); conciliações e pares com a
explicação; achados (resolver); fechamentos (assinar); chaves de API; usuários;
plano e uso quando o billing estiver ligado. Botão "usar dados de exemplo".

Cada tela tem estados de vazio, carregando, erro com o que fazer e sem permissão.
Quando o deploy lê o ledger do Tract (`candidate_source=ledger`), o console avisa que
o livro importado não será usado e mostra a variável a mudar.

## Visual

Mesma linguagem do site: preto quase puro, branco quente, um destaque usado só para
divergência; marca da fita dobrada. Funciona no celular.

## Fora

Recuperação de senha por e-mail, SSO, 2FA, ambiente de teste separado, login para
contas do cadastro público.
