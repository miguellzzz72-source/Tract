#!/usr/bin/env bash
# Installs the kit on this machine, uses it like a customer, loses the data and brings it
# back. For CI: it creates and destroys volumes, so never run it on a real server.
set -euo pipefail
cd "$(dirname "$0")"
[ "${CI:-}" = true ] || { echo "este teste apaga dados; ele só roda no CI" >&2; exit 1; }

passo() { echo; echo "=== $*"; }
falha() { echo "FALHOU: $*" >&2; docker compose ps; docker compose logs --tail 60 server worker caddy copia; exit 1; }
site=https://localhost
senha='uma senha de teste longa'
# chamar METODO CAMINHO STATUS [curl...]: checks the status and leaves the body in $corpo.
chamar() {
  local metodo=$1 caminho=$2 espera=$3 status; shift 3
  status=$(curl -ks -o /tmp/corpo -w '%{http_code}' -X "$metodo" -H 'Content-Type: application/json' "$@" "$site$caminho")
  corpo=$(cat /tmp/corpo)
  [ "$status" = "$espera" ] || falha "$metodo $caminho respondeu $status, e não $espera: $corpo"
}
entrar() { chamar POST /console/auth/login "$2" -c "/tmp/$1" -d "{\"email\":\"$1@teste.com\",\"password\":\"$senha\"}"; }

passo "instalar"
# Some of GitHub's machines run a proxy of theirs on 127.0.0.2:443, so Caddy takes only
# 127.0.0.1 here instead of every address.
cat > compose.teste.yaml <<'FIM'
services:
  caddy:
    ports: !override ["127.0.0.1:80:80", "127.0.0.1:443:443"]
FIM
export COMPOSE_FILE=compose.yaml:compose.teste.yaml TRACT_PULAR_PORTAS=1
export TRACT_DOMAIN=localhost TRACT_SEM_BAIXAR=1
./instalar.sh
[ "$(stat -c %a .env)" = 600 ] || falha "o .env pode ser lido por outros"
grep -qE '^(POSTGRES_PASSWORD|TRACT_SERVER_SECRET_KEY|TRACT_RECON_SECRET_KEY)=$' .env && falha "ficou uma chave vazia"
antes=$(sha256sum .env)
./instalar.sh > /dev/null
[ "$antes" = "$(sha256sum .env)" ] || falha "instalar de novo trocou as chaves"

# From here on in the file, because sudo does not carry the environment.
printf 'TRACT_IMAGE=%s\nCOMPOSE_FILE=%s\n' "$TRACT_IMAGE" "$COMPOSE_FILE" >> .env

passo "só o Caddy atende de fora"
for porta in 5432 6379 5004 5001; do
  (exec 3<> "/dev/tcp/127.0.0.1/$porta") 2> /dev/null && falha "a porta $porta está aberta"
done
chamar GET /health 200
for caminho in /backup /backup-s3 /metrics; do chamar GET "$caminho" 404; done
curl -ks -o /dev/null -w '%{http_code} %{redirect_url}\n' "$site/" | grep -q '^302 https://localhost/app/$' || falha "a raiz não leva ao painel"
curl -ks "$site/app/" | grep -q '<div id="root">' || falha "o painel não abriu"
[ "$(curl -s -o /dev/null -w '%{http_code}' http://localhost/)" = 308 ] || falha "http não vira https"

passo "primeiro usuário"
mestra=$(sed -n 's/^TRACT_SERVER_SECRET_KEY=//p' .env)
chamar POST /console/auth/signup 503 -d "{\"email\":\"cedo@teste.com\",\"password\":\"$senha\"}"
chamar POST /console/auth/bootstrap 201 -c /tmp/operador -H "X-Tract-Key: $mestra" -d "{\"email\":\"operador@teste.com\",\"password\":\"$senha\"}"
grep -q '__Host-tract_session' /tmp/operador || falha "o cookie não é o de HTTPS"

passo "cadastro aberto"
sed -i 's/^TRACT_BILLING_SIGNUP_ENABLED=.*/TRACT_BILLING_SIGNUP_ENABLED=true/' .env
./instalar.sh > /dev/null
chamar POST /console/auth/signup 201 -d "{\"email\":\"cliente@teste.com\",\"password\":\"$senha\"}"
entrar cliente 200

passo "o visitante não escolhe o próprio endereço"
for i in $(seq 1 12); do
  curl -ks -o /dev/null -X POST -H 'Content-Type: application/json' -H "X-Forwarded-For: 9.9.9.$i" -d '{"email":"operador@teste.com","password":"errada errada"}' "$site/console/auth/login"
done
entrar operador 429

passo "copiar, para dentro e para fora"
docker compose exec -T copia /bin/bash /copia.sh agora
copia=$(sudo ls copias | grep '^tract-.*dump$' | tail -1)
docker run -d --name s3teste --network tract_interna rclone/rclone:1 serve s3 --auth-key chave,segredo --addr :9000 /tmp > /dev/null
docker exec s3teste mkdir -p /tmp/tract-copias
sed -i 's/^COPIA_EXTERNA=.*/COPIA_EXTERNA=sim/' .env
printf 'COPIA_ENDPOINT=http://s3teste:9000\nCOPIA_BUCKET=tract-copias\nCOPIA_CHAVE=chave\nCOPIA_SEGREDO=segredo\n' >> .env
./instalar.sh > /dev/null
for _ in $(seq 1 30); do docker exec s3teste ls /tmp/tract-copias | grep -q "$copia" && break; sleep 2; done
docker exec s3teste ls /tmp/tract-copias | grep -q "$copia" || { docker compose --profile externa logs envio; falha "a cópia não saiu do servidor"; }

passo "um arquivo quebrado não muda nada"
echo lixo | sudo tee copias/quebrada.dump > /dev/null
sudo ./restaurar.sh copias/quebrada.dump --sim && falha "aceitou um arquivo quebrado"
entrar cliente 200

passo "perder os dados e restaurar"
docker compose exec -T postgres psql -U tract -d tract -qc 'TRUNCATE tract.console_users CASCADE'
entrar cliente 401
sudo ./restaurar.sh "copias/$copia" --sim
entrar cliente 200

passo "atualizar, em um servidor de 1 GB"
sudo swapoff -a
sudo env TRACT_SEM_BAIXAR=1 TRACT_MEMORIA_KB=1000000 ./atualizar.sh > /dev/null
swapon --noheadings --show=NAME | grep -qx /swap-tract || falha "não criou a memória de reserva"
[ "$(grep -c '^/swap-tract ' /etc/fstab)" = 1 ] || falha "a memória de reserva não volta depois de reiniciar"
entrar cliente 200
[ "$(sudo ls copias | grep -c '^tract-.*dump$')" -ge 2 ] || falha "atualizar não copiou antes"
docker compose ps --format '{{.Service}} {{.State}} {{.Health}}'
docker compose ps --format '{{.State}}' | grep -vq running && falha "algo parou"

passo "cabe nas máquinas gratuitas"
docker stats --no-stream --format '{{.MemUsage}} {{.Name}}'
usado=$(docker stats --no-stream --format '{{.Name}} {{.MemUsage}}' | awk '
  /^tract-/ { v=$2; if (v ~ /GiB/) m=1024; else if (v ~ /MiB/) m=1; else m=0; s+=v*m } END { print int(s) }')
echo "o Tract inteiro usa $usado MB"
[ "$usado" -gt 50 ] && [ "$usado" -lt 700 ] || falha "não cabe em 1 GB"
echo; echo "TUDO CERTO"
