---
title: No seu servidor
lead: O mesmo Tract, rodando na sua máquina ou na sua nuvem.
---

O código fica [aberto para leitura no GitHub](https://github.com/miguellzzz72-source/Tract), sob a Business Source License. Desenvolver, testar e avaliar é grátis. Para usar em produção, [fale com a gente](mailto:) sobre a licença.

## Na sua máquina

Você precisa de Docker com Compose.

:::passos
### Suba o Tract

A primeira vez compila a imagem e leva alguns minutos.

```bash Terminal
git clone https://github.com/miguellzzz72-source/Tract.git
cd Tract
docker compose -f docker-compose.dev.yaml up -d --build
```

### Pegue a chave mestra

Ela é criada na primeira subida e aparece uma vez no registro:

```bash Terminal
docker compose -f docker-compose.dev.yaml logs init | grep "API key"
export TRACT_API_KEY="cole-a-chave-aqui"
export TRACT_URL="http://localhost:5004"
```

### Confira

```bash Terminal
curl $TRACT_URL/health
```

```json resposta 200
{ "status": "UP" }
```

O aplicativo fica em `http://localhost:5004/app/`. No primeiro acesso ele pede a chave mestra e cria o seu usuário.
:::

:::nota
Esse arquivo também abre as portas 80 e 443. Se outro programa já usa uma delas, apague as linhas do serviço `server`.
:::

## Num servidor de verdade

Com Ubuntu 24.04, 1 GB de memória, 20 GB de disco e um endereço apontado para a máquina:

```bash Terminal
sudo apt update && sudo apt install -y docker.io docker-compose-v2 git
git clone https://github.com/miguellzzz72-source/Tract.git tract
cd tract/deploy
sudo ./instalar.sh
```

Ele pergunta o endereço, cria as chaves, cuida do certificado e só termina quando o Tract responde. Guarde o arquivo `.env` num cofre de senhas, fora do servidor: sem ele, nem as cópias abrem as credenciais que você cadastrar.

| Para | Rode em `tract/deploy` |
|---|---|
| ver se está tudo de pé | `sudo docker compose ps` |
| ver os erros | `sudo docker compose logs --tail 100 server worker` |
| ir para a versão nova | `git pull && sudo ./atualizar.sh` |
| voltar a uma cópia | `sudo ./restaurar.sh copias/ARQUIVO.dump` |

O [guia completo](https://github.com/miguellzzz72-source/Tract/blob/main/deploy/README.md) mostra e-mail, cópias fora do servidor e como levar os dados de um lugar para outro.
