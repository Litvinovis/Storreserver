#!/usr/bin/env bash
set -euo pipefail
dist=${1:?Укажите каталог сборок.}
cd "$dist"
shopt -s nullglob

# Сохраняем префикс внутри форматов и скриптов оригинальной сборки,
# а имена файлов в GitHub Releases приводим к формату форка.
for asset in TorrServer-*; do
  mv -n -- "$asset" "Storreserver-${asset#TorrServer-}"
done

actual=(Storreserver-*)
expected=(
  Storreserver-android-{386,amd64,arm64,arm7}
  Storreserver-darwin-{amd64,arm64}
  Storreserver-freebsd-{amd64,arm7}
  Storreserver-gst-darwin-{amd64,arm64}
  Storreserver-gst-linux-{amd64,arm64}
  Storreserver-gst-windows-amd64.exe
  Storreserver-ios-TorrServerKit.xcframework.zip
  Storreserver-linux-{386,amd64,arm5,arm64,arm7,mips,mips64,mips64le,mipsle,riscv64}
  Storreserver-linux-{amd64,arm64,arm7}.AppImage
  Storreserver-windows-{386,amd64}.exe
)
diff -u <(printf '%s\n' "${expected[@]}" | sort) <(printf '%s\n' "${actual[@]}" | sort)
for asset in "${expected[@]}"; do
  [[ -f "$asset" && -s "$asset" ]]
done
printf 'Найдено сборок для публикации: %s\n' "${#expected[@]}"
