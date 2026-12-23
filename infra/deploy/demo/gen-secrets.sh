#!/bin/sh
# Tạo infra/deploy/demo/.env từ .env.example và sinh ngẫu nhiên các bí mật còn trống.
# Chạy lại an toàn: không đổi giá trị đã có, chỉ thêm biến mới của .env.example. Không in bí mật.
set -eu

dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
env_file="$dir/.env"
umask 077

if [ ! -f "$env_file" ]; then
  cp "$dir/.env.example" "$env_file"
  echo "Đã tạo $env_file từ .env.example"
fi
chmod 600 "$env_file"

rand_hex() { od -An -N "$1" -tx1 /dev/urandom | tr -d ' \n'; }

fill() {
  key=$1
  value=$2
  if grep -q "^$key=$" "$env_file"; then
    tmp="$env_file.tmp"
    awk -v k="$key" -v v="$value" 'BEGIN { FS = OFS = "=" } $1 == k && $2 == "" { print k "=" v; next } { print }' \
      "$env_file" >"$tmp"
    mv "$tmp" "$env_file"
    echo "Đã sinh $key"
  elif ! grep -q "^$key=" "$env_file"; then
    printf '%s=%s\n' "$key" "$value" >>"$env_file"
    echo "Đã thêm $key"
  fi
}

# Thêm biến có trong .env.example mà .env cũ chưa có (giữ giá trị mặc định của .env.example).
while IFS= read -r line; do
  case "$line" in '#'* | '') continue ;; esac
  key=${line%%=*}
  if ! grep -q "^$key=" "$env_file"; then
    printf '%s\n' "$line" >>"$env_file"
    echo "Đã thêm $key"
  fi
done <"$dir/.env.example"

fill POSTGRES_PASSWORD "$(rand_hex 24)"
fill API_JWT_SECRET "$(rand_hex 32)"
fill S3_SECRET_KEY "$(rand_hex 24)"
fill BOOTSTRAP_ADMIN_PASSWORD "$(rand_hex 12)"
fill SEED_PASSWORD "$(rand_hex 6)"

echo "Xong."
