#!/bin/sh
set -eu
cd "$(dirname "$0")/../backend/migrations"
if [ ! -s ../../tests/fixtures/migrations.sha256 ]; then
  echo "首版发布前，请在 server/scripts/dbdev/schema.sql 验证草稿。仅在负责人明确通知后更新 00001_baseline.sql。" >&2
  exit 1
fi
export LC_ALL=C
valid=false
case "${NAME:-}" in
  *[!a-z0-9_]*|*__*|*_) ;;
  [a-z]*_*) valid=true ;;
esac
if [ "$valid" != true ]; then
  echo "Usage: make new-migration NAME=identity_add_email" >&2
  exit 1
fi

version=$(date -u +%Y%m%d%H%M%S)
for file in *.sql; do
  if [ "${file%%_*}" -ge "$version" ]; then
    echo "Migration number must be newer than $file. Check UTC time and retry." >&2
    exit 1
  fi
done
path="${version}_${NAME}.sql"
set -C
printf '%s\n' '-- +goose Up' '-- TODO: replace with transactional SQL' > "$path"
printf 'backend/migrations/%s\n' "$path"
