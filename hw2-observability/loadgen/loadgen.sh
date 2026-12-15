#!/bin/sh
# Генератор нагрузки для cats-api: создаёт, читает и удаляет котиков,
# иногда запрашивает несуществующий id (404) и шлёт невалидные запросы (400),
# чтобы на графиках и в логах были и успешные ответы, и ошибки.
set -u
TARGET=http://cats-api:8080

# Тихий запрос: печатаем только код ответа (в логи loadgen).
req() { curl -s -o /dev/null -w '%{http_code} ' "$@"; }

echo "waiting for $TARGET/readyz"
until curl -fsS -o /dev/null "$TARGET/readyz"; do sleep 1; done
echo "cats-api is ready, generating load"

i=0
while true; do
  i=$((i + 1))

  # POST /cats -> 201, из ответа достаём id нового котика.
  id=$(curl -s -X POST "$TARGET/cats" -H 'Content-Type: application/json' \
    -d "{\"name\":\"cat-$i\",\"age\":$((i % 20))}" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')

  req "$TARGET/cats"
  if [ -n "$id" ]; then
    req "$TARGET/cats/$id"
    req "$TARGET/cats/$id/profile" # трейс через cats-api, cat-facts и vet-clinic
    req -X DELETE "$TARGET/cats/$id" # удаляем, чтобы таблица (и ответ GET /cats) не росла
  fi

  # Ошибки клиента: 404 (нет такого котика) и 400 (кривой id, пустое имя).
  [ $((i % 3)) -eq 0 ] && req "$TARGET/cats/$((900000 + i))"
  [ $((i % 7)) -eq 0 ] && req -X DELETE "$TARGET/cats/$((900000 + i))"
  [ $((i % 11)) -eq 0 ] && req "$TARGET/cats/not-a-number"
  [ $((i % 13)) -eq 0 ] && req -X POST "$TARGET/cats" -d '{"name":""}'

  echo "iteration $i"
  sleep 0.5
done
