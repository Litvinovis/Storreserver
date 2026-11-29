#!/usr/bin/env bash
set -Eeuo pipefail
umask 077

repo=Litvinovis/Storreserver
unit=storreserver.service
unit_file=/etc/systemd/system/storreserver.service
binary=/usr/local/bin/storreserver
data=/var/lib/storreserver
backup_root=/var/backups
lock_file=/run/lock/storreserver-install.lock
health_url=http://127.0.0.1:8090/echo
tag=
legacy=0

usage() {
  cat <<'HELP'
Использование: sudo bash installStorreserverLinux.sh [--version Storreserver.N[.M]] [--existing-torrserver]

Устанавливает или обновляет Storreserver на Linux amd64/arm64 с systemd.
По умолчанию используется последний стабильный релиз Litvinovis/Storreserver.

--version TAG          Установить указанный релиз.
--existing-torrserver  Обновить активную torrserver.service с бинарником
                       /opt/torrserver/torrserver и базой в /opt/torrserver.
-h, --help             Показать справку.
HELP
}

die() { printf '%s\n' "$*" >&2; exit 1; }

while (( $# )); do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --version)
      (( $# >= 2 )) || die 'Для --version нужен тег релиза.'
      tag=$2
      shift 2 ;;
    --existing-torrserver) legacy=1; shift ;;
    *) die "Неизвестный параметр: $1" ;;
  esac
done

(( EUID == 0 )) || die 'Запустите скрипт через sudo.'
for command in curl sha256sum systemctl flock install mktemp realpath; do
  command -v "$command" >/dev/null || die "Не найдена команда $command."
done
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) die 'Готовые релизы доступны для Linux amd64 и arm64.' ;;
esac

if (( legacy )); then
  unit=torrserver.service
  binary=/opt/torrserver/torrserver
  data=/opt/torrserver
  systemctl is-active --quiet "$unit" || die "Служба $unit должна быть активна."
  exec_start=$(systemctl show "$unit" -p ExecStart --value)
  [[ "$exec_start" == "{ path=$binary "* ]] || die "Ожидался ExecStart с $binary."
  [[ -f "$data/config.db" ]] || die "Не найдена база $data/config.db."
fi

exec 9>"$lock_file"
flock -n 9 || die 'Установка или обновление уже выполняется.'

existing=0
if (( legacy )) || [[ -f "$unit_file" ]]; then
  existing=1
  [[ -x "$binary" && -f "$binary" && ! -L "$binary" ]] || die "Не найден бинарник $binary."
  exec_start=$(systemctl show "$unit" -p ExecStart --value)
  [[ "$exec_start" == "{ path=$binary "* ]] || die "Служба $unit использует другой бинарник."
elif [[ -e "$binary" || -L "$binary" ]] || [[ "$(systemctl show "$unit" -p LoadState --value)" != not-found ]]; then
  die "Найдена установка с другой конфигурацией: $unit или $binary."
fi
if (( ! legacy )) && systemctl is-active --quiet torrserver.service; then
  die 'Уже работает torrserver.service. Используйте --existing-torrserver для поддерживаемой схемы.'
fi

download_dir=$(mktemp -d)
staged_binary=
staged_unit=
cleanup() {
  rm -rf -- "$download_dir"
  [[ -z "$staged_binary" ]] || rm -f -- "$staged_binary"
  [[ -z "$staged_unit" ]] || rm -f -- "$staged_unit"
}
trap cleanup EXIT

curl_https=(curl --proto '=https' --proto-redir '=https' --fail --silent --show-error --location --retry 2 --connect-timeout 10)
releases="https://github.com/$repo/releases"
if [[ -z "$tag" ]]; then
  resolved=$("${curl_https[@]}" --output /dev/null --write-out '%{url_effective}' "$releases/latest")
  tag=${resolved##*/}
fi
[[ "$tag" =~ ^Storreserver\.[0-9]+(\.[0-9]+)?$ ]] || die "Неподдерживаемый тег: $tag"

asset=Storreserver-linux-$arch
"${curl_https[@]}" --output "$download_dir/$asset" "$releases/download/$tag/$asset"
"${curl_https[@]}" --output "$download_dir/SHA256SUMS.txt" "$releases/download/$tag/SHA256SUMS.txt"
# Проверяем именно скачанный бинарник, даже если файл сумм перечисляет другие платформы.
awk -v name="$asset" '$2 == name && NF == 2 {print; count++} END {if (count != 1) exit 1}' \
  "$download_dir/SHA256SUMS.txt" > "$download_dir/checksum"
(cd "$download_dir" && sha256sum --check --strict checksum)
chmod 0755 "$download_dir/$asset"
version_matches() {
  local reported=$1 expected=$2
  [[ "$reported" == "TorrServer $expected" ||
     "$reported" == "StorreServer v.${expected#Storreserver.}" ]]
}
version_matches "$("$download_dir/$asset" --version)" "$tag" || die 'Версия бинарника не совпала с тегом.'

health() { curl --noproxy '*' --fail --silent --max-time 2 "$health_url"; }
was_active=0
if systemctl is-active --quiet "$unit"; then
  was_active=1
  previous=$(health) || die "Служба $unit не ответила на $health_url."
  version_matches "$("$binary" --version)" "$previous" ||
    die "Версия службы $unit не совпала с ответом $health_url. Проверьте порт."
  if (( legacy )); then
    pid=$(systemctl show "$unit" -p MainPID --value)
    [[ "$pid" =~ ^[1-9][0-9]*$ ]] || die "Не найден процесс $unit."
    mapfile -d '' -t running_args < "/proc/$pid/cmdline"
    running_dir=$(readlink "/proc/$pid/cwd")
    configured_dir=
    for (( i=1; i<${#running_args[@]}; i++ )); do
      case "${running_args[i]}" in
        -d|--path) configured_dir=${running_args[i+1]}; (( i+=1 )) ;;
        --path=*|-d=*) configured_dir=${running_args[i]#*=} ;;
        -d?*) configured_dir=${running_args[i]#-d} ;;
      esac
    done
    configured_dir=${configured_dir:-$running_dir}
    if [[ "$configured_dir" != /* ]]; then
      configured_dir="$running_dir/$configured_dir"
    fi
    [[ "$(realpath -e "$configured_dir")" == "$(realpath -e "$data")" ]] ||
      die "Служба $unit использует другой каталог данных."
  fi
  if [[ "$previous" == "$tag" ]] && cmp -s "$binary" "$download_dir/$asset"; then
    printf '%s уже установлен, служба активна.\n' "$tag"
    exit 0
  fi
fi

staged_binary=$(mktemp "$(dirname "$binary")/.storreserver.XXXXXXXX")
install -m 0755 "$download_dir/$asset" "$staged_binary"
if (( ! existing )); then
  staged_unit=$(mktemp "$(dirname "$unit_file")/.storreserver.XXXXXXXX")
  cat > "$staged_unit" <<UNIT
[Unit]
Description=Storreserver
After=network.target

[Service]
DynamicUser=yes
StateDirectory=storreserver
StateDirectoryMode=0700
WorkingDirectory=$data
ExecStart=$binary -d $data -p 8090
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
UNIT
  chmod 0644 "$staged_unit"
fi

backup=
if (( existing )); then
  backup=$(mktemp -d "$backup_root/storreserver-XXXXXXXX")
  cp -a -- "$binary" "$backup/binary"
fi

changed=0
rollback() {
  local result=$?
  trap - EXIT
  set +e
  if (( result != 0 )); then
    printf 'Установка не завершилась, восстанавливаю прежнее состояние.\n' >&2
    if (( changed )); then
      systemctl stop "$unit"
      if (( existing )); then
        cp -a -- "$backup/binary" "$staged_binary" && mv -fT -- "$staged_binary" "$binary"
        for name in config.db settings.json; do
          if [[ -f "$backup/$name" ]]; then
            cp -a -- "$backup/$name" "$data/$name"
          else
            rm -f -- "$data/$name"
          fi
        done
      else
        systemctl disable "$unit"
        rm -f -- "$binary" "$unit_file"
        systemctl daemon-reload
      fi
    fi
    if (( was_active )); then
      systemctl start "$unit"
    fi
    [[ -z "$backup" ]] || printf 'Резервная копия: %s\n' "$backup" >&2
  fi
  cleanup
  exit "$result"
}
trap rollback EXIT

if (( was_active )); then
  systemctl stop "$unit"
fi
if (( existing )); then
  # Копируем базу после остановки, чтобы сохранить согласованный снимок.
  for name in config.db settings.json; do
    if [[ -f "$data/$name" ]]; then
      cp -a -- "$data/$name" "$backup/"
    fi
  done
fi

changed=1
mv -fT -- "$staged_binary" "$binary"
if (( ! existing )); then
  mv -fT -- "$staged_unit" "$unit_file"
  systemctl daemon-reload
fi
systemctl start "$unit"
for (( attempt=0; attempt<30; attempt++ )); do
  if [[ "$(health || true)" == "$tag" ]] && systemctl is-active --quiet "$unit"; then
    if (( ! existing )); then
      systemctl enable "$unit"
    fi
    printf '%s запущен. Веб-интерфейс: http://<адрес сервера>:8090\n' "$tag"
    [[ -z "$backup" ]] || printf 'Резервная копия: %s\n' "$backup"
    exit 0
  fi
  sleep 1
done
die "Служба не подтвердила запуск $tag через $health_url."
