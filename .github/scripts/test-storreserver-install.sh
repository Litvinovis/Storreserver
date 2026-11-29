#!/usr/bin/env bash
set -euo pipefail

root=$(mktemp -d)
legacy_pid=
cleanup() {
  if [[ -n "$legacy_pid" ]]; then kill "$legacy_pid" 2>/dev/null || true; fi
  rm -rf -- "$root"
}
trap cleanup EXIT
export FIXTURE="$root"
export PATH="$root/mocks:$PATH"
mkdir -p "$root"/{mocks,bin,units,data,backups,release,legacy}

# Настоящие файловые операции работают в тестовом каталоге.
sed -e "s|^unit_file=.*|unit_file=$root/units/storreserver.service|" \
    -e "s|^binary=.*|binary=$root/bin/storreserver|" \
    -e "s|^data=.*|data=$root/data|" \
    -e "s|^  binary=/opt/torrserver/torrserver|  binary=$root/legacy/torrserver|" \
    -e "s|^  data=/opt/torrserver|  data=$root/legacy|" \
    -e "s|^backup_root=.*|backup_root=$root/backups|" \
    -e "s|^lock_file=.*|lock_file=$root/install.lock|" \
    -e '/^(( EUID == 0 ))/d' installStorreserverLinux.sh > "$root/installer"

cat > "$root/mocks/curl" <<'MOCK'
#!/usr/bin/env bash
set -eu
url=${!#}
case "$url" in
  */echo)
    cat "$FIXTURE/active"
    exit ;;
  */latest)
    printf '%s/tag/%s' "${url%/latest}" "$(cat "$FIXTURE/latest")"
    exit ;;
esac
while [[ "$1" != --output ]]; do shift; done
asset=${url##*/}
prefix=${url%/*}
cp "$FIXTURE/release/${prefix##*/}/$asset" "$2"
MOCK

cat > "$root/mocks/systemctl" <<'MOCK'
#!/usr/bin/env bash
set -eu
action=$1
shift
case "$action" in
  show)
    case "$3" in
      MainPID) cat "$FIXTURE/legacy.pid" ;;
      LoadState)
        if [[ -f "$FIXTURE/units/storreserver.service" ]]; then echo loaded; else echo not-found; fi ;;
      ExecStart)
        if [[ "$1" == torrserver.service ]]; then
          printf '{ path=%s/legacy/torrserver ; argv[]=... }\n' "$FIXTURE"
        else
          printf '{ path=%s/bin/storreserver ; argv[]=... }\n' "$FIXTURE"
        fi ;;
    esac ;;
  is-active)
    if [[ -f "$FIXTURE/legacy.pid" ]]; then
      [[ "${!#}" == torrserver.service && -f "$FIXTURE/active" ]]
    else
      [[ "${!#}" == storreserver.service && -f "$FIXTURE/active" ]]
    fi ;;
  daemon-reload) ;;
  enable) touch "$FIXTURE/enabled" ;;
  disable) rm -f "$FIXTURE/enabled" ;;
  stop) rm -f "$FIXTURE/active"; echo stop >> "$FIXTURE/service.log" ;;
  start)
    if [[ "$1" == torrserver.service ]]; then
      version=$("$FIXTURE/legacy/torrserver" --version)
    else
      version=$("$FIXTURE/bin/storreserver" --version)
    fi
    version=${version#TorrServer }
    if [[ "$version" == "StorreServer v."* ]]; then version="Storreserver.${version#StorreServer v.}"; fi
    if [[ -f "$FIXTURE/fail" && "$version" == "$(cat "$FIXTURE/fail")" ]]; then
      echo damaged > "$FIXTURE/data/config.db"
      exit 1
    fi
    echo "$version" > "$FIXTURE/active" ;;
esac
MOCK
chmod +x "$root/mocks/"*
case "$(uname -m)" in x86_64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) exit 1 ;; esac
asset=Storreserver-linux-$arch
for version in Storreserver.3 Storreserver.4 Storreserver.5 Storreserver.6 Storreserver.6.1; do
  path="$root/release/$version"
  mkdir "$path"
  printf '#!/bin/sh\nprintf "%%s\\n" "TorrServer %s"\n' "$version" > "$path/$asset"
  if [[ "$version" == Storreserver.5 ]]; then
    printf '#!/bin/sh\nprintf "%%s\\n" "StorreServer v.5"\n' > "$path/$asset"
  fi
  (cd "$path" && sha256sum "$asset" > SHA256SUMS.txt)
done

echo Storreserver.3 > "$root/latest"
bash "$root/installer"
test -f "$root/enabled"
test "$(cat "$root/active")" = Storreserver.3
grep -q '^DynamicUser=yes$' "$root/units/storreserver.service"
echo torrent-list > "$root/data/config.db"
echo settings > "$root/data/settings.json"

bash "$root/installer"
test ! -f "$root/service.log"

bash "$root/installer" --version Storreserver.4
test "$(cat "$root/active")" = Storreserver.4
test "$(cat "$root/data/config.db")" = torrent-list
old=("$root/backups"/storreserver-*)
test "$(cat "${old[0]}/settings.json")" = settings
test "$("${old[0]}/binary" --version)" = 'TorrServer Storreserver.3'

echo Storreserver.5 > "$root/fail"
if bash "$root/installer" --version Storreserver.5; then exit 1; fi
test "$(cat "$root/active")" = Storreserver.4
test "$(cat "$root/data/config.db")" = torrent-list
test "$("$root/bin/storreserver" --version)" = 'TorrServer Storreserver.4'

echo modified >> "$root/release/Storreserver.6/$asset"
if bash "$root/installer" --version Storreserver.6; then exit 1; fi
test "$(cat "$root/active")" = Storreserver.4
test "$(wc -l < "$root/service.log")" = 3
install -m 0755 "$root/release/Storreserver.4/$asset" "$root/legacy/torrserver"
echo legacy-torrent-list > "$root/legacy/config.db"
(cd "$root/legacy" && exec sleep 60) &
legacy_pid=$!
echo "$legacy_pid" > "$root/legacy.pid"
rm "$root/fail"
unit_checksum=$(sha256sum "$root/units/storreserver.service")
bash "$root/installer" --existing-torrserver --version Storreserver.5
test "$(cat "$root/active")" = Storreserver.5
test "$(cat "$root/legacy/config.db")" = legacy-torrent-list
test "$(sha256sum "$root/units/storreserver.service")" = "$unit_checksum"
test "$("$root/bin/storreserver" --version)" = 'TorrServer Storreserver.4'

echo 'Установка, оба режима обновления, откат и отказ при неверной контрольной сумме проверены.'


bash "$root/installer" --existing-torrserver --version Storreserver.6.1
test "$(cat "$root/active")" = Storreserver.6.1
source scripts/storreserver-update
newer Storreserver.6 Storreserver.6.1
newer Storreserver.6.2 Storreserver.6.10
newer Storreserver.6.10 Storreserver.7
! newer Storreserver.6.1 Storreserver.6
! newer Storreserver.6.1 Storreserver.6.1
echo 'Установка и сравнение версий с дополнительным номером проверены.'
