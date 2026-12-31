# Colocar o Tract no ar

Do servidor vazio ao painel aberto em cerca de uma hora, quase toda de espera. Você precisa de:

- um servidor com Ubuntu 24.04, 2 GB de memória e 20 GB de disco;
- um domínio, como `usetract.com.br`;
- uma conta em um serviço de e-mail. Os exemplos usam o Resend.

Os comandos rodam no servidor, por SSH.

## 1. Criar o servidor

No painel do provedor, crie a máquina com Ubuntu 24.04 e acesso por **chave SSH**, não por senha. Libere só as portas **22, 80 e 443**. Anote o endereço IP.

## 2. Apontar o domínio

No lugar onde o domínio está registrado, crie um registro:

| Tipo | Nome | Valor |
|---|---|---|
| A | `app` | o IP do servidor |

Espere até `ping app.usetract.com.br` mostrar esse IP. Sem isso, o certificado de segurança não sai.

## 3. Instalar

```sh
sudo apt update && sudo apt install -y docker.io docker-compose-v2 git
git clone https://github.com/miguellzzz72-source/Tract.git tract
cd tract/deploy
sudo ./instalar.sh
```

Ele pergunta o endereço (`app.usetract.com.br`), cria as chaves e só termina quando o Tract responde.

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

O Tract copia os dados todo dia para a pasta `copias`, e guarda 14 dias. Isso não ajuda se o servidor inteiro se perder. No Cloudflare R2, ou em outro serviço compatível com S3:

1. crie um espaço **privado** chamado `tract-copias`;
2. crie uma chave que só acesse esse espaço;
3. no `.env`, mude `COPIA_EXTERNA` para `sim`, preencha as linhas `COPIA_…` e rode `sudo ./instalar.sh`.

Confira no painel do R2, no dia seguinte, se chegou um arquivo novo.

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
| voltar a uma cópia | `sudo ./restaurar.sh copias/ARQUIVO.dump` |

`unhealthy` ao lado de `copia` ou `envio` quer dizer que a última cópia boa tem mais de um dia.

`atualizar.sh` copia os dados antes. `restaurar.sh` pede confirmação, guarda o estado atual em `copias/antes-da-restauracao.dump` e só troca os dados depois que a cópia inteira foi lida.

Uma vez por mês, atualize o sistema com `sudo apt update && sudo apt upgrade -y` e reinicie o servidor.

## O que isto não faz

- **Não avisa sozinho quando cai.** Use um monitor gratuito apontado para `https://app.usetract.com.br/health`.
- **É um servidor só.** Se ele parar, o Tract para até você subir outro e restaurar a cópia.
- **Perde até um dia** de dados se o servidor se perder, porque a cópia é diária.
