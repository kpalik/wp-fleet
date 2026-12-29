#!/usr/bin/env bash
# Run as the SSH deployment user with access to the Docker Engine.
set -euo pipefail
umask 077
cd -- "$(dirname -- "$0")"
base=$(pwd -P)
state=$base/secrets/bootstrap
tls=$state/tls
name=${FLEET_INSTANCE:-wp-fleet-local}
[[ "$name" =~ ^wp-fleet-[a-zA-Z0-9-]+$ ]] || exit 1
image=$name:pilot
volume=$name-data
fail(){ echo "$*" >&2; exit 1; }
for tool in docker openssl mountpoint; do command -v "$tool" >/dev/null || fail "Brak narzędzia $tool"; done
docker info >/dev/null 2>&1 || fail "Brak dostępu do Docker Engine."
[[ "$base" != *,* ]] || fail "Ścieżka projektu zawiera przecinek."

read_config(){
  [[ -f $state/ready ]] || fail "Najpierw wykonaj bash install.sh"
  port=$(cat "$state/port")
  storage=$(cat "$state/storage")
  id=$(cat "$state/id")
  hours=$(cat "$state/hours")
  [[ "$storage" == /* && "$storage" != / && "$storage" != *,* ]] || fail "Błędna lokalizacja."
  if [[ "$storage" == /storage/* ]]; then
    mountpoint -q /storage || fail "Brak montowania /storage"
  fi
  seen=$(docker run --rm --network none --read-only --cap-drop ALL --entrypoint cat --mount "type=bind,source=$storage,target=/backups,readonly" "$image" /backups/.wp-fleet-volume)
  [[ "$seen" == "$id" ]] || fail "Brak właściwego magazynu."
}

launch_server(){
  docker run -d --name "$name" --restart unless-stopped --read-only --cap-drop ALL \
    --security-opt no-new-privileges --tmpfs /tmp:rw,noexec,nosuid,size=32m \
    --ulimit core=0 --memory 512m "$@" -p "127.0.0.1:$port:8443" \
    --mount "type=volume,source=$volume,target=/data" \
    --mount "type=bind,source=$tls,target=/tls,readonly" \
    --mount "type=bind,source=$storage,target=/backups" \
    -e "FLEET_BACKUP_DIR=$storage" -e "FLEET_STORAGE_ID=$id" -e "FLEET_SESSION_HOURS=$hours" "$image" >/dev/null
}

start(){
  [[ -f "$tls/device.crt" ]] || fail "Brak sparowanego urządzenia."
  docker volume inspect "$volume" >/dev/null || fail "Brak wolumenu danych."
  local support error status
  support=$(docker info --format '{{.CPUCfsQuota}} {{.CPUCfsPeriod}}' 2>/dev/null || true)
  if [[ "$support" != *false* ]]; then
    if error=$(launch_server --cpus 1 2>&1); then
      [[ -z "$error" ]] || echo "$error" >&2
      return 0
    else
      status=$?
    fi
    if [[ $status != 125 || "$error" != *"NanoCPUs can not be set"* ]] || docker container inspect "$name" >/dev/null 2>&1; then
      echo "$error" >&2
      return "$status"
    fi
  fi
  echo "Docker nie obsługuje limitu CPU CFS. Uruchamiam bez --cpus, z limitem pamięci 512 MiB." >&2
  launch_server
}

client_info(){
  local host ssh_port user fingerprint="" line
  user=$(id -un)
  host=$(hostname -f 2>/dev/null || uname -n)
  ssh_port=22
  if [[ -n "${SSH_CONNECTION:-}" ]]; then
    read -r _ _ _ ssh_port <<< "$SSH_CONNECTION"
  fi
  if [[ -r /etc/ssh/ssh_host_ed25519_key.pub ]] && command -v ssh-keygen >/dev/null; then
    line=$(ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub 2>/dev/null || true)
    read -r _ fingerprint _ <<< "$line"
  fi
  echo
  echo "WP Fleet • połączenie z komputera operatora"
  echo "Konto: $user   Host: $host   Port SSH: $ssh_port   Port API (lokalny): $port"
  echo "Katalog: $base"
  echo "Host i port SSH są podpowiedziami. Przy NAT użyj w kreatorze adresu i portu z działającej sesji SSH."
  if [[ -n "$fingerprint" ]]; then
    echo "Odcisk klucza hosta Ed25519: $fingerprint"
  else
    echo "Sprawdź odcisk Ed25519 hosta w zaufanej konsoli serwera."
  fi
  if [[ -f "$tls/device.crt" ]]; then
    echo "Urządzenie już sparowane. Użyj istniejącego profilu lub odtwórz jego kopię."
    return
  fi
  echo "1. Pobierz i rozpakuj https://github.com/kpalik/wp-fleet/archive/refs/heads/main.zip"
  echo "2. Na komputerze uruchom client.cmd (Windows) lub sh client.sh (macOS/Linux)."
  echo "3. W polu Adres VPS wklej całą linię WPF1 poniżej. To dane konfiguracji, nie polecenie powłoki."
  echo "4. Zostaw sesję SSH otwartą. Kreator wygeneruje klucz i pokaże komendę do wykonania tutaj."
  echo "Nie udostępniaj danych połączenia. Ponowne wyświetlenie: bash install.sh client"
  printf 'WPF1:'
  printf '%s\n' "$host" "$ssh_port" "$user" "$base" "$fingerprint" | openssl base64 -A
  echo
}

case "${1:-setup}" in
  setup)
    if [[ -f "$state/ready" ]]; then
      read_config
      echo "Konfiguracja już istnieje. Zachowano bazę i klucze. Port lokalny $port."
      client_info
      exit 0
    fi
    [[ ! -e "$state" ]] || fail "Niekompletna konfiguracja. Sprawdź secrets/bootstrap przed ponowieniem."
    docker container inspect "$name" >/dev/null 2>&1 && fail "Nazwa kontenera już zajęta."
    docker volume inspect "$volume" >/dev/null 2>&1 && fail "Znaleziono istniejący wolumen. Przerwano, aby nie pomylić instalacji."
    read -r -p "Katalog kopii [/storage/wp-fleet]: " storage
    storage=${storage:-/storage/wp-fleet}
    [[ "$storage" == /* && "$storage" != / && "$storage" != *,* && "$(realpath -m -- "$storage")" == "$storage" ]] || fail "Podaj kanoniczną ścieżkę bez dowiązań."
    if [[ "$storage" == /storage || "$storage" == /storage/* ]]; then
      mountpoint -q /storage || fail "Dysk /storage nie jest zamontowany."
    fi
    [[ ! -e "$storage" ]] || fail "Pierwsza instalacja wymaga nowego podkatalogu. Wskaż pustą, jeszcze nieistniejącą ścieżkę."
    [[ -d "$(dirname -- "$storage")" ]] || fail "Katalog nadrzędny musi istnieć."
    read -r -p "Port lokalny API [8443]: " port
    port=${port:-8443}
    [[ "$port" =~ ^[1-9][0-9]{3,4}$ ]] && ((port>=1024 && port<=65535)) || fail "Nieprawidłowy port."
    read -r -p "Godziny pracy po odblokowaniu, 1–720 [168]: " hours
    hours=${hours:-168}
    [[ "$hours" =~ ^[1-9][0-9]{0,2}$ ]] && ((hours<=720)) || fail "Podaj od 1 do 720 godzin."
    docker build -t "$image" .
    mkdir -m 700 -- "$storage"
    id=$(openssl rand -hex 16)
    printf '%s\n' "$id" > "$storage/.wp-fleet-volume"
    bind="type=bind,source=$storage,target=/backups"
    docker run --rm --network none --user 0:0 --entrypoint chown --mount "$bind" "$image" 10001:10001 /backups /backups/.wp-fleet-volume
    docker run --rm --network none --entrypoint sh --mount "$bind" "$image" -ec 'test -r /backups/.wp-fleet-volume; touch /backups/.probe; mv /backups/.probe /backups/.probe2; rm /backups/.probe2'
    mkdir -p "$tls"
    chmod 700 "$state"
    printf '%s\n' "$storage" > "$state/storage"
    printf '%s\n' "$port" > "$state/port"
    printf '%s\n' "$hours" > "$state/hours"
    printf '%s\n' "$id" > "$state/id"
    openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365 \
      -subj /CN=wp-fleet -addext 'subjectAltName=IP:127.0.0.1' -addext 'basicConstraints=critical,CA:FALSE' \
      -addext 'keyUsage=critical,digitalSignature' -addext 'extendedKeyUsage=serverAuth' \
      -keyout "$tls/server.key" -out "$tls/server.crt"
    # Private outer directory protects host access. Only the server sees this bind.
    chmod 755 "$tls"
    chmod 644 "$tls/server.crt"
    docker run --rm --network none --user 0:0 --entrypoint chown --mount "type=bind,source=$tls,target=/tls" "$image" 10001:10001 /tls/server.key
    docker volume create "$volume" >/dev/null
    touch "$state/ready"
    echo "Serwer przygotowany."
    client_info
    ;;
  client)
    [[ -f "$state/ready" ]] || fail "Brak gotowej instalacji."
    port=$(cat "$state/port")
    client_info
    ;;
  pair)
    read_config
    exec 9>"$state/pair.lock"
    flock -n 9 || fail "Parowanie już trwa."
    incoming=$(mktemp "$state/device.XXXXXXXX")
    trap 'rm -f -- "$incoming"' EXIT
    openssl x509 -out "$incoming" -outform PEM
    openssl verify -purpose sslclient -trusted "$incoming" "$incoming" >/dev/null
    if [[ -e "$tls/device.crt" ]]; then
      cmp -s "$incoming" "$tls/device.crt" && cmp -s "$incoming" "$tls/ca.crt" || fail "Inny certyfikat. Wróć do pierwotnego profilu operatora."
      if docker container inspect "$name" >/dev/null 2>&1; then
        fail "Kontener już istnieje. Nie zmieniono istniejącej instalacji."
      fi
      docker volume inspect "$volume" >/dev/null || fail "Brak pierwotnego wolumenu danych."
      docker run --rm --network none --read-only --cap-drop ALL --entrypoint sh \
        --mount "type=volume,source=$volume,target=/data,readonly" "$image" \
        -ec 'test ! -e /data/fleet.db' || fail "Baza już istnieje lub nie można sprawdzić wolumenu. Przerwano."
      echo "Wznawiam przerwane parowanie z tym samym certyfikatem." >&2
    else
      cp "$incoming" "$tls/ca.crt"
      mv "$incoming" "$tls/device.crt"
      chmod 644 "$tls/ca.crt" "$tls/device.crt"
    fi
    start
    ;;
  public)
    read_config
    [[ -f "$tls/device.crt" ]] || fail "Brak urządzenia."
    cat "$state/port" "$tls/server.crt"
    ;;
  init)
    read_config
    [[ -f "$tls/device.crt" ]] || fail "Brak urządzenia."
    docker volume inspect "$volume" >/dev/null
    docker run --rm -i --network none --read-only --cap-drop ALL --mount "type=volume,source=$volume,target=/data" "$image" init
    ;;
  start)
    read_config
    start
    ;;
  *) fail "Obsługiwane polecenia: setup, client, pair, public, init, start" ;;
esac
