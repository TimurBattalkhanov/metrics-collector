#!/bin/sh
# Нагрузка на сервер и снятие профиля памяти.
# Использование: profiles/load/run.sh base|result
#
# Перед запуском сервер должен быть поднят так:
#   go run ./cmd/server -a localhost:8080 -f "" -k "" -pprof-address localhost:6060
set -e

NAME="${1:?укажите имя профиля: base или result}"
DIR="$(dirname "$0")"

# 20000 запросов, 50 одновременных, сжатый батч из 39 метрик.
ab -q -n 20000 -c 50 \
  -p "$DIR/batch.json.gz" \
  -T "application/json" \
  -H "Content-Encoding: gzip" \
  -H "Accept-Encoding: gzip" \
  http://127.0.0.1:8080/updates

# Профиль снимается сразу после нагрузки.
# allocs - тот же профиль памяти, что и heap, но pprof по умолчанию
# показывает в нём всю выделенную память (alloc_space).
curl -s -o "$DIR/../$NAME.pprof" http://127.0.0.1:6060/debug/pprof/allocs
echo "профиль сохранён: profiles/$NAME.pprof"
