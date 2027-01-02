#!/usr/bin/env bash
# Creates the cloud of a customer over SSH, on this same machine, and uses it. For CI: it
# takes the place of the installation that teste.sh left.
set -euo pipefail
cd "$(dirname "$0")"
[ "${CI:-}" = true ] || { echo "este teste apaga dados; ele só roda no CI" >&2; exit 1; }

passo() { echo; echo "=== $*"; }
falha() { echo "FALHOU: $*" >&2; (cd /opt/tract && sudo docker compose ps && sudo docker compose logs --tail 60 server caddy copia) || true; exit 1; }

passo "um servidor vazio, com entrada por chave"
docker rm -f s3teste banco fila tudo > /dev/null 2>&1 || true
[ ! -f .env ] || docker compose --profile externa down -v > /dev/null 2>&1
command -v sshd > /dev/null || [ -x /usr/sbin/sshd ] || { sudo apt-get update -q; sudo apt-get install -yq openssh-server; } > /dev/null
mkdir -p ~/.ssh && chmod 700 ~/.ssh && chmod go-w ~
[ -f ~/.ssh/id_ed25519 ] || ssh-keygen -q -t ed25519 -N '' -f ~/.ssh/id_ed25519
cat ~/.ssh/id_ed25519.pub >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys
sudo systemctl restart ssh
# Some of GitHub's machines run a proxy of theirs on 127.0.0.2:443.
sudo mkdir -p /opt/tract
sudo tee /opt/tract/compose.override.yaml > /dev/null <<'FIM'
services:
  caddy:
    ports: !override ["127.0.0.1:80:80", "127.0.0.1:443:443"]
FIM

export TRACT_SEM_BAIXAR=1 TRACT_PULAR_PORTAS=1 CLIENTE_CURL=-k
servidor="$USER@127.0.0.1"

passo "o que não pode dar certo"
./cliente.sh criar 'Loja Aurora' localhost "$servidor" dona@aurora.com && falha "aceitou um nome com espaço"
./cliente.sh criar aurora nao.existe.invalid "$servidor" dona@aurora.com && falha "aceitou um endereço que não aponta para nada"
[ ! -e clientes ] || falha "deixou uma pasta de um cliente que não existe"

passo "criar com um comando"
inicio=$SECONDS
./cliente.sh criar aurora localhost "$servidor" dona@aurora.com | tee /tmp/criar.log
echo "levou $((SECONDS - inicio)) segundos"
senha=$(sed -n 's/^Senha: *//p' clientes/aurora/primeiro-acesso.txt)
[ "${#senha}" = 20 ] || falha "a primeira senha tem ${#senha} letras"
grep -qF "$senha" /tmp/criar.log && falha "a senha apareceu na tela"
[ "$(stat -c %a clientes/aurora/chaves.env)" = 600 ] || falha "as chaves podem ser lidas por outros"
git check-ignore -q clientes/aurora/chaves.env || falha "as chaves podem ir parar no Git"
./cliente.sh criar aurora localhost "$servidor" outra@aurora.com && falha "criou por cima de um cliente que já existe"

passo "a dona entra, sem planos e sem cadastro aberto"
pedir() { curl -ks -b /tmp/dona -c /tmp/dona -o /tmp/corpo -w '%{http_code}' -H 'Content-Type: application/json' "$@"; }
[ "$(pedir https://localhost/console/auth/login -d "{\"email\":\"dona@aurora.com\",\"password\":\"$senha\"}")" = 200 ] || falha "a dona não entrou: $(cat /tmp/corpo)"
[ "$(pedir https://localhost/console/auth/status)" = 200 ] && grep -q '"signup_enabled":false' /tmp/corpo || falha "outras empresas poderiam se cadastrar: $(cat /tmp/corpo)"
[ "$(pedir https://localhost/billing/subscription)" != 200 ] || falha "o servidor de uma empresa só está vendendo planos"

passo "a dona leva tudo o que é dela"
[ "$(pedir https://localhost/console/export)" = 200 ] || falha "não baixou os dados: $(cat /tmp/corpo)"
python3 -c 'import zipfile; z = zipfile.ZipFile("/tmp/corpo"); assert z.testzip() is None; assert "dona@aurora.com" in z.read("conta/pessoas-com-acesso.csv").decode(); print(len(z.namelist()), "arquivos")' || falha "o arquivo não abre"

passo "cuidar de vários de uma vez"
./cliente.sh estado | tee /tmp/estado.log
grep -qE '^aurora +localhost +no ar +20[0-9]{2}-' /tmp/estado.log || falha "o estado não mostra o site e a última cópia"
copia=$(./cliente.sh copiar aurora)
[ "$(head -c 5 "../$copia")" = PGDMP ] || falha "a cópia trazida não abre: $copia"
./cliente.sh atualizar aurora
[ "$(pedir https://localhost/console/auth/me)" = 200 ] || falha "atualizar tirou a dona do ar"
echo; echo "TUDO CERTO"
