# Sent by the local operator client over the pinned SSH connection.
set -euo pipefail
umask 077
mode=$1
expected=$2
pin=$3
name=${FLEET_INSTANCE:-wp-fleet-local}
image=$name:pilot
volume=$name-data
repo=https://github.com/kpalik/wp-fleet.git
state=$PWD/secrets/bootstrap
export GIT_TERMINAL_PROMPT=0
fail(){ echo "ERROR $1"; exit 1; }
[[ -f "$state/ready" && -r "$state/tls/server.crt" ]] || fail directory
[[ $(sha256sum "$state/tls/server.crt" | cut -d' ' -f1) == "$pin" ]] || fail directory
exec 9>"$state/pair.lock"
flock -n 9 || fail busy
[[ $(git rev-parse --show-toplevel) == "$PWD" && $(git branch --show-current) == main ]] || fail repository
origin=$(git remote get-url origin)
[[ "$origin" == "$repo" || "$origin.git" == "$repo" ]] || fail repository
clean(){
  local files
  files=$(git status --porcelain --untracked-files=normal) || fail repository
  [[ -z "$files" ]] || fail dirty
}
clean
old=$(git rev-parse HEAD)
cid=$(docker inspect -f '{{.Id}}' "$name") || fail container
oldimage=$(docker inspect -f '{{.Image}}' "$cid")
[[ $(docker inspect -f '{{.State.Running}}' "$cid") == true ]] || fail container
[[ $(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/tls"}}{{.Source}}{{end}}{{end}}' "$cid") == "$state/tls" ]] || fail directory
[[ $(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$cid") == "$volume" ]] || fail container
git -c http.followRedirects=false fetch --quiet --no-tags "$repo" refs/heads/main >&2 || fail fetch
target=$(git rev-parse --verify 'FETCH_HEAD^{commit}')
git merge-base --is-ancestor "$old" "$target" || fail diverged
deployed=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$oldimage")
[[ "$deployed" =~ ^[0-9a-f]{40}$ ]] || deployed=unknown
if [[ "$mode" == check ]]; then
  echo "VERSION $old $target $deployed"
  exit 0
fi
[[ "$mode" == apply && "$target" == "$expected" && "$target" != "$deployed" ]] || fail changed
[[ -z $(git ls-tree --name-only "$target" -- secrets operator-backups) ]] || fail repository
candidate=$name:build-$target
git archive "$target" | docker build --label "org.opencontainers.image.revision=$target" -t "$candidate" - >&2 || fail build
script=$(git show "$target:install.sh") || fail repository
clean
[[ $(git rev-parse HEAD) == "$old" && $(docker inspect -f '{{.Id}}' "$name") == "$cid" ]] || fail changed
echo PREPARED
read -r -t 45 response && [[ "$response" == SWITCH ]] || fail cancelled
previous=$name-before-${cid:0:12}
snapshot=$state/snapshots/$(date -u +%Y%m%dT%H%M%SZ)-$-${old:0:12}.tar
mkdir -p "$state/snapshots"
[[ ! -e "$snapshot" ]] || fail snapshot
docker tag "$oldimage" "$name:previous"
renamed=0
rollback(){
  trap - EXIT HUP INT TERM
  set +e
  if [[ "$renamed" == 1 ]]; then
    new=$(docker inspect -f '{{.Id}}' "$name" 2>/dev/null)
    if [[ -n "$new" && $(docker inspect -f '{{.Image}}' "$new") == "$(docker image inspect -f '{{.Id}}' "$candidate")" ]]; then
      docker rm -f "$new" >&2
    fi
    docker rename "$cid" "$name" >&2 || fail recovery
  fi
  docker tag "$oldimage" "$image" && docker start "$cid" >&2 || fail recovery
  fail rollback
}
trap rollback EXIT
trap 'exit 1' HUP INT TERM
docker stop -t 30 "$cid" >&2
docker rename "$cid" "$previous" >&2
renamed=1
docker run --rm --network none --read-only --cap-drop ALL --mount "type=volume,source=$volume,target=/data,readonly" \
  --entrypoint sh "$oldimage" -ec 'test -s /data/fleet.db && tar -C /data -cf - .' > "$snapshot.partial"
tar -tf "$snapshot.partial" >/dev/null
mv "$snapshot.partial" "$snapshot"
docker tag "$candidate" "$image"
bash -c "$script" "$PWD/install.sh" start >&2
echo READY
read -r -t 60 response && [[ "$response" == CONFIRM ]] || exit 1
[[ $(git rev-parse HEAD) == "$old" ]] || exit 1
clean
git merge --ff-only --quiet "$target" >&2
trap - EXIT HUP INT TERM
docker rm "$cid" >&2 || true
echo "DONE $target"
