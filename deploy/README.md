# Colocar o Tract no ar

Há três lugares para ele. Os dois primeiros não pedem cartão.

| Onde | Custo | Cartão | Serve para |
|---|---|---|---|
| **Render + Neon** | grátis | não | mostrar o Tract e testar |
| **Servidor brasileiro**, como a HypeHost | a partir de R$ 39 por mês | não, aceita Pix | clientes |
| **Oracle Cloud** | grátis | sim, e ela recusa muitos | clientes, com as cópias ligadas |

Preços e regras conferidos em 31/12/2026.

**Não ponha clientes no Render grátis.** Ele dorme depois de 15 minutos sem visita e leva cerca de um minuto para acordar. Enquanto dorme, a busca automática de extratos não roda. O próprio Render diz que o plano não é para produção. Quando aparecer o primeiro cliente, passe para um servidor e leve os dados junto.

# Mostrar de graça, sem cartão

Leva uns 20 minutos. Entre no Neon e no Render com a sua conta do GitHub.

**1. Banco, no Neon.** Em `neon.com`, crie um projeto com **Postgres 16**, na região **AWS US East 1 (N. Virginia)**. A versão importa: o servidor do outro caminho também usa a 16, e não leria os dados de uma mais nova. Em **Connect**, desligue **Connection pooling** e copie o endereço que começa com `postgresql://`.

**2. Fila, no Render.** Em `render.com`, clique em **New → Key Value**. Nome `tract-fila`, região **Virginia**, política **noeviction**, plano **Free**. Depois de criar, copie o **Internal Key Value URL**, que começa com `redis://`.

**3. Tract, no Render.** Clique em **New → Web Service → Existing Image** e preencha:

| Campo | Valor |
|---|---|
| Image URL | `ghcr.io/miguellzzz72-source/tract:latest` |
| Region | **Virginia** |
| Instance Type | **Free** |
| Docker Command, em Advanced | `tract-tudo` |
| Health Check Path, em Advanced | `/health` |

Em **Environment Variables**, crie quatro:

| Nome | Valor |
|---|---|
| `TRACT_DATA_SOURCE_DNS` | o endereço do Neon |
| `TRACT_REDIS_DNS` | o endereço da fila |
| `TRACT_SERVER_SECRET_KEY` | clique em **Generate** |
| `TRACT_RECON_SECRET_KEY` | clique em **Generate** |

Use esse caminho, e não o **Blueprint** do Render, que pode pedir cartão. Se aparecer um pedido de cartão, confira se o plano está em **Free**.

**4. Primeiro usuário.** Abra `https://SEU-NOME.onrender.com/app/`. A tela "Primeiro acesso" pede a chave mestra, que é o valor de `TRACT_SERVER_SECRET_KEY`.

**Guarde as duas chaves em um cofre de senhas.** Sem a `TRACT_RECON_SECRET_KEY`, as credenciais dos clientes não abrem mais.

Bom saber:

- **Para ele não dormir**, ponha [`acordado.js`](acordado.js) num Worker da Cloudflare, com o agendamento `*/5 * * * *`. O plano grátis basta. Para a página de status do site, crie um **Workers KV** chamado `tract-estado` e ligue-o ao Worker com o nome `ESTADO`. Um monitor como o UptimeRobot, chamando `/health` a cada 5 minutos, faz o mesmo. Duas condições:
  - Um serviço só por conta do Render: são 750 horas grátis por mês, e ele sozinho gasta 744.
  - Não mude `TRACT_IDLE_AFTER`. O Neon grátis dá 400 horas de banco por mês, e é essa opção que deixa o banco dormir quando ninguém usa o Tract. O `/health` não acorda o banco.
- **Avisos no celular, para você que opera:** instale o aplicativo gratuito [ntfy](https://ntfy.sh), toque em **+** e assine um nome longo que ninguém adivinhe, como `tract-` e mais 16 letras e números. No Render, crie a variável `TRACT_NOTIFICATION_OPERATOR_URL` com `https://ntfy.sh/` e esse nome. Quando o serviço reiniciar, chega "Tract no ar". Depois disso, você sabe na hora quando alguém cria conta ou diz que pagou. Quem souber o nome lê os avisos, então não o publique. Eles nunca dizem quem é o cliente. O **Resumo do dia** é outra coisa: cada cliente liga na própria conta, e não precisa de nada aqui.
- **Versão nova:** no Render, **Manual Deploy → Deploy latest reference**.
- **E-mail:** o Render grátis bloqueia a porta 587. Com o Resend, use `smtp.resend.com:2587`.
- **Cópias:** o Neon grátis só volta até 6 horas atrás. É mais um motivo para não pôr clientes aqui.

## Levar os dados para um servidor

Instale o servidor pelos passos abaixo. Depois, ponha no `.env` dele a mesma `TRACT_RECON_SECRET_KEY` do Render e rode, em `tract/deploy`:

```sh
sudo ./instalar.sh
sudo sh -c 'docker compose exec -T copia pg_dump -Fc --no-owner --no-privileges "ENDEREÇO DO NEON" > copias/do-neon.dump'
sudo ./restaurar.sh copias/do-neon.dump
```

Confira se os dados chegaram antes de apagar os serviços do Render e do Neon.

# Uma nuvem só para um cliente

Cada cliente fica num servidor dele: banco, chaves e cópias separados, na região que ele escolher. Você roda um comando no seu computador, e ele faz o resto por SSH.

Antes, no provedor: crie a máquina com **Ubuntu 24.04**, 2 GB de memória e entrada por **chave SSH**, libere as portas 22, 80 e 443, e aponte o endereço do cliente para o IP dela (registro A).

```sh
cd deploy
./cliente.sh criar aurora aurora.usetract.com.br root@203.0.113.10 dona@lojaaurora.com.br
```

Leva uns cinco minutos. No fim, a pasta `clientes/aurora` tem:

- `primeiro-acesso.txt`: endereço, e-mail e a primeira senha, para mandar ao cliente;
- `chaves.env`: as chaves do servidor. **Guarde num cofre de senhas.** Essa pasta nunca vai para o Git.

O cliente é dono de tudo ali, sem limite de plano, e ninguém mais consegue se cadastrar. Você cobra por fora.

| Para | Rode |
|---|---|
| ver todos os clientes de uma vez | `./cliente.sh estado` |
| ir para a versão nova | `./cliente.sh atualizar aurora` |
| trazer uma cópia dos dados | `./cliente.sh copiar aurora` |

No Windows, rode no Git Bash. Depois de criar, ligue a cópia fora do servidor (passo 6) antes de o cliente colocar dados reais.

# Instalar em um servidor

Leva cerca de uma hora, quase toda de espera. Você precisa de:

- um servidor com Ubuntu 24.04, 1 GB de memória e 20 GB de disco;
- um endereço na internet: um domínio, cerca de R$ 40 por ano no Registro.br, ou um grátis do DuckDNS, como `tract.duckdns.org`;
- uma conta em um serviço de e-mail. Os exemplos usam o Resend, grátis até 3.000 por mês. Ele exige um domínio seu.

Os comandos rodam no servidor, por SSH. **Faça o passo 6 antes de receber o primeiro cliente.**

## 1. Criar o servidor

No painel do provedor, crie a máquina com Ubuntu 24.04 e acesso por **chave SSH**, não por senha. Libere só as portas **22, 80 e 443**. Anote o endereço IP.

### Na Oracle, com cartão e sem pagar

1. Crie a conta em `oracle.com/cloud/free`. Ela pede um cartão para conferir a identidade. Em **Home Region**, escolha **Brazil East (São Paulo)**: essa escolha não muda depois, e a máquina grátis só existe nela.
2. Em **Compute → Instances → Create instance**, escolha a imagem **Ubuntu 24.04** e o formato **Ampere, VM.Standard.A1.Flex**, com **1 OCPU e 2 GB de memória**.
3. Confira se aparece "Always Free-eligible" antes de criar.
4. Na rede da máquina (**Virtual cloud network → Security List**), adicione duas regras de entrada: origem `0.0.0.0/0`, TCP, portas `80` e `443`.

**Não peça os 12 GB.** A Oracle pode recolher a máquina que passa 7 dias usando menos de 20% do processador, da rede e da memória, os três ao mesmo tempo. Uma máquina pequena passa dos 20% de memória com facilidade. O Tract recém-instalado usa cerca de 130 MB, fora o sistema: confira a memória em **Metrics** na primeira semana e, se ficar abaixo de 25%, mude a máquina para 1 GB.

**Se aparecer "Out of capacity"**, acabaram as máquinas grátis daquele momento: tente de novo em outro horário. Existe também a `VM.Standard.E2.1.Micro`, de 1 GB. Ela serve para testar, mas não para clientes, porque nela a memória não conta e a máquina pode ser recolhida por falta de uso.

## 2. Apontar o domínio

No lugar onde o domínio está registrado, crie um registro:

| Tipo | Nome | Valor |
|---|---|---|
| A | `app` | o IP do servidor |

Sem domínio próprio, entre em `duckdns.org`, crie um nome e ponha nele o IP do servidor.

Espere até `ping` no endereço mostrar esse IP. Sem isso, o certificado de segurança não sai.

## 3. Instalar

```sh
sudo apt update && sudo apt install -y docker.io docker-compose-v2 git
git clone https://github.com/miguellzzz72-source/Tract.git tract
cd tract/deploy
sudo ./instalar.sh
```

Ele pergunta o endereço (`app.usetract.com.br` ou `tract.duckdns.org`), cria as chaves e só termina quando o Tract responde.

**Guarde agora o arquivo `.env` em um cofre de senhas, fora do servidor.** Ele abre as credenciais que os clientes cadastrarem. Se for perdido, nem as cópias dos dados as recuperam.

```sh
sudo cat .env
```

## 4. Criar o seu usuário

Abra `https://app.usetract.com.br/app/`. A tela "Primeiro acesso" pede a chave mestra, que é o valor de `TRACT_SERVER_SECRET_KEY` no `.env`. Depois de entrar, ligue o segundo fator em **Minha conta**.

## 5. Ligar o e-mail

No Resend, cadastre o domínio e crie os registros que ele mostrar. Quando aparecer como verificado, crie uma chave de envio e edite o `.env`:

```sh
sudo nano .env
```

Tire o `#` das cinco linhas `TRACT_EMAIL_…`, ponha a chave em `TRACT_EMAIL_SMTP_PASSWORD` e troque o domínio dos exemplos pelo seu. Aplique com `sudo ./instalar.sh`.

Para testar, use "Esqueci a senha" com o seu próprio e-mail.

## 6. Guardar cópias fora do servidor

O Tract copia os dados de hora em hora para a pasta `copias`. Ficam todas as dos últimos dois dias e, depois, uma por dia durante 14 dias. Com o disco quase cheio, as mais antigas saem primeiro. Isso não ajuda se o servidor inteiro se perder. No Cloudflare R2, ou em outro serviço compatível com S3:

1. crie um espaço **privado** chamado `tract-copias`;
2. crie uma chave que só acesse esse espaço;
3. no espaço, crie uma regra que apague os arquivos depois de 30 dias, porque o servidor só envia e nunca apaga lá;
4. no `.env`, mude `COPIA_EXTERNA` para `sim`, preencha as linhas `COPIA_…` e rode `sudo ./instalar.sh`.

Confira no painel do R2, uma hora depois, se chegou um arquivo novo.

## 7. Abrir o cadastro

Com e-mail e cópias funcionando, mude `TRACT_BILLING_SIGNUP_ENABLED` para `true` no `.env` e rode `sudo ./instalar.sh`. As empresas criam a conta em:

```
https://app.usetract.com.br/app/#/criar-conta
```

## No dia a dia

| Para | Rode em `tract/deploy` |
|---|---|
| ver se está tudo de pé | `sudo docker compose ps` |
| ver os erros | `sudo docker compose logs --tail 100 server worker` |
| copiar os dados agora | `sudo docker compose exec copia bash /copia.sh agora` |
| ir para a versão nova | `git pull && sudo ./atualizar.sh` |
| trocar o endereço | mude `TRACT_DOMAIN` no `.env` e rode `sudo ./instalar.sh` |
| voltar a uma cópia | `sudo ./restaurar.sh copias/ARQUIVO.dump` |

`unhealthy` ao lado de `copia` ou `envio` quer dizer que a última cópia boa está mais de duas horas atrasada.

`atualizar.sh` copia os dados antes. `restaurar.sh` pede confirmação, guarda o estado atual em `copias/antes-da-restauracao.dump` e só troca os dados depois que a cópia inteira foi lida.

Uma vez por mês, atualize o sistema com `sudo apt update && sudo apt upgrade -y` e reinicie o servidor.

## O que isto não faz

- **Não avisa sozinho quando cai.** Use um monitor gratuito apontado para `https://app.usetract.com.br/health`.
- **É um servidor só.** Se ele parar, o Tract para até você subir outro e restaurar a cópia.
- **Perde até uma hora** de dados se o servidor se perder, porque a cópia é de hora em hora.
