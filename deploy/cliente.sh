#!/usr/bin/env bash
# The cloud of one customer: a server with only its data. Runs on your computer and does
# everything over SSH; README.md has the steps.
#
#   ./cliente.sh criar NOME ENDEREÇO USUARIO@IP EMAIL   installs and creates the first user
#   ./cliente.sh estado                                 how every customer is
#   ./cliente.sh atualizar NOME                         copies the data and goes to the newest version
#   ./cliente.sh copiar NOME                            brings a copy of the data to this computer
#
# What belongs to each customer stays in clientes/NOME. It has the keys of the server, so keep
# that folder in a safe place and never publish it.
set -euo pipefail
cd "$(dirname "$0")"
umask 077

falha() { echo "erro: $*" >&2; exit 1; }
uso() { sed -n '5,8p' "$0" | sed 's/^# *//' >&2; exit 2; }
ler() { sed -n "s/^$1=//p" "clientes/$nome/servidor"; }
remoto() { ssh "${ssh_opcoes[@]}" "$servidor" "$@"; }
# curl, with what it must not show in the list of programs coming from stdin.
pedir() { curl -sS --max-time 30 ${CLIENTE_CURL:-} "$@"; }

abrir() {
  nome=${1:-}
  [[ "$nome" =~ ^[a-z0-9][a-z0-9-]{0,40}$ ]] || falha "o nome usa letras minúsculas, números e hífen: $nome"
  [ "${2:-}" = novo ] && return
  [ -f "clientes/$nome/servidor" ] || falha "não conheço o cliente $nome; veja clientes/"
  servidor=$(ler servidor); endereco=$(ler endereco)
}
# A key is required: a server that takes passwords is guessed in days.
ssh_opcoes=(-o BatchMode=yes -o ConnectTimeout=15 -o StrictHostKeyChecking=accept-new)

enviar() {
  tar czf - compose.yaml Caddyfile copia.sh instalar.sh atualizar.sh restaurar.sh modelo.env |
    remoto 'sudo mkdir -p /opt/tract && sudo tar xzf - --no-same-owner -C /opt/tract && sudo chmod 755 /opt/tract/*.sh'
}

criar() {
  [ $# = 4 ] || uso
  abrir "$1" novo
  endereco=$2; servidor=$3
  local email=$4 pasta="clientes/$nome"
  [[ "$endereco" =~ ^[A-Za-z0-9.-]+$ ]] || falha "endereço inválido: $endereco"
  [[ "$email" =~ ^[^[:space:]\"\\@]+@[^[:space:]\"\\@]+$ ]] || falha "e-mail inválido: $email"
  [ ! -e "$pasta/primeiro-acesso.txt" ] || falha "$nome já existe em $pasta"

  echo "1/5 Entrando em $servidor"
  remoto 'sudo -n true' || falha "não entrei por SSH com chave, ou o usuário não usa sudo sem senha"
  remoto "getent hosts $endereco > /dev/null" || falha "$endereco ainda não aponta para lugar nenhum; crie o registro A com o IP do servidor e espere alguns minutos"
  if remoto 'sudo test -f /opt/tract/.env'; then
    [ "$(remoto "sudo sed -n s/^TRACT_DOMAIN=//p /opt/tract/.env")" = "$endereco" ] || falha "este servidor já é de outro endereço"
    echo "    O Tract já estava instalado aqui: as chaves e os dados ficam."
  fi

  echo "2/5 Preparando o sistema"
  remoto 'sudo bash -s' <<'FIM' > /dev/null
set -e
export DEBIAN_FRONTEND=noninteractive
if ! docker compose version > /dev/null 2>&1; then apt-get update -q; apt-get install -yq docker.io docker-compose-v2; fi
# Security fixes of the system come in by themselves.
command -v unattended-upgrade > /dev/null || { apt-get update -q; apt-get install -yq unattended-upgrades; }
printf 'APT::Periodic::Update-Package-Lists "1";\nAPT::Periodic::Unattended-Upgrade "1";\n' > /etc/apt/apt.conf.d/20auto-upgrades
FIM

  echo "3/5 Instalando o Tract"
  enviar
  # One company and no plans to sell: its first user owns everything, without limits.
  remoto "cd /opt/tract && grep -q ^TRACT_BILLING_ENABLED= modelo.env || echo TRACT_BILLING_ENABLED=false | sudo tee -a modelo.env > /dev/null"
  [ -z "${TRACT_IMAGE:-}" ] || remoto "echo TRACT_IMAGE=$TRACT_IMAGE | sudo tee -a /opt/tract/modelo.env > /dev/null"
  remoto "cd /opt/tract && sudo env TRACT_DOMAIN=$endereco TRACT_SEM_BAIXAR=${TRACT_SEM_BAIXAR:-} TRACT_PULAR_PORTAS=${TRACT_PULAR_PORTAS:-} ./instalar.sh" > /dev/null ||
    falha "a instalação parou; veja com: ssh $servidor 'cd /opt/tract && sudo docker compose logs --tail 60'"

  echo "4/5 Guardando as chaves em $pasta"
  mkdir -p "$pasta"
  printf 'servidor=%s\nendereco=%s\n' "$servidor" "$endereco" > "$pasta/servidor"
  remoto 'sudo cat /opt/tract/.env' > "$pasta/chaves.env"
  local mestra senha resposta
  mestra=$(sed -n 's/^TRACT_SERVER_SECRET_KEY=//p' "$pasta/chaves.env")
  [ -n "$mestra" ] || falha "não li as chaves do servidor"

  echo "5/5 Esperando o certificado e criando o primeiro usuário"
  for _ in $(seq 1 60); do pedir -f "https://$endereco/health" > /dev/null 2>&1 && break; sleep 3; done
  pedir -f "https://$endereco/health" > /dev/null || falha "https://$endereco não respondeu; confira se as portas 80 e 443 estão abertas no provedor e rode de novo"
  senha=$(head -c 4000 /dev/urandom | LC_ALL=C tr -dc 'a-hjkmnp-z2-9')
  senha=${senha:0:20}
  resposta=$(pedir -K - -o /dev/null -w '%{http_code}' <<FIM
url = "https://$endereco/console/auth/bootstrap"
header = "X-Tract-Key: $mestra"
header = "Content-Type: application/json"
data = "{\"email\":\"$email\",\"password\":\"$senha\"}"
FIM
)
  [ "$resposta" = 201 ] || falha "o primeiro usuário não foi criado (resposta $resposta). Se ele já existia, o Tract está pronto em https://$endereco/app/"
  cat > "$pasta/primeiro-acesso.txt" <<FIM
Tract de $nome
Endereço: https://$endereco/app/
E-mail:   $email
Senha:    $senha

Troque a senha e ligue o segundo fator em Minha conta, no primeiro acesso.
FIM
  echo
  echo "Pronto: https://$endereco/app/"
  echo "O primeiro acesso do cliente está em deploy/$pasta/primeiro-acesso.txt. Mande por um canal seguro."
  echo "Guarde a pasta deploy/$pasta em um cofre de senhas: sem ela, nem as cópias devolvem as credenciais."
  grep -q '^COPIA_EXTERNA=sim' "$pasta/chaves.env" || echo "Falta ligar a cópia fora do servidor: README, passo 6."
}

estado() {
  local pasta ok=0
  printf '%-18s %-30s %-10s %-18s %s\n' CLIENTE ENDEREÇO SITE 'ÚLTIMA CÓPIA' DISCO
  for pasta in clientes/*/; do
    [ -f "$pasta/servidor" ] || continue
    abrir "$(basename "$pasta")"
    local site=fora copia='?' disco='?' dados
    pedir -f "https://$endereco/health" > /dev/null 2>&1 && site='no ar' || ok=1
    # stdin is the loop's, and ssh would read it.
    dados=$(remoto 'sudo cat /opt/tract/copias/ultima-ok; df --output=pcent / | tail -1' < /dev/null 2> /dev/null) || ok=1
    { read -r copia; read -r disco; } <<< "$dados" || true
    printf '%-18s %-30s %-10s %-18s %s\n' "$nome" "$endereco" "$site" "${copia:0:16}" "$disco"
  done
  return $ok
}

atualizar() {
  abrir "${1:-}"
  # The settings of the server stay: modelo.env is only read when there is no .env.
  enviar
  remoto "cd /opt/tract && sudo env TRACT_SEM_BAIXAR=${TRACT_SEM_BAIXAR:-} ./atualizar.sh" > /dev/null || falha "a atualização parou; os dados foram copiados antes dela"
  pedir -f "https://$endereco/health" > /dev/null || falha "$nome foi atualizado e não responde"
  echo "$nome está na versão mais nova."
}

copiar() {
  abrir "${1:-}"
  local arquivo
  remoto 'cd /opt/tract && sudo docker compose exec -T copia /bin/bash /copia.sh agora' < /dev/null > /dev/null
  arquivo=$(remoto 'sudo ls /opt/tract/copias' < /dev/null | grep '^tract-.*\.dump$' | tail -1)
  remoto "sudo cat /opt/tract/copias/$arquivo" < /dev/null > "clientes/$nome/$arquivo.parcial"
  mv "clientes/$nome/$arquivo.parcial" "clientes/$nome/$arquivo"
  echo "deploy/clientes/$nome/$arquivo"
}

case "${1:-}" in
  criar) shift; criar "$@" ;;
  estado) estado ;;
  atualizar) atualizar "${2:-}" ;;
  copiar) copiar "${2:-}" ;;
  *) uso ;;
esac
