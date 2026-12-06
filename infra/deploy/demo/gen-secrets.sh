#!/bin/sh
# Tạo infra/deploy/demo/.env từ .env.example và sinh ngẫu nhiên các bí mật còn trống.
# Chạy lại an toàn: không đổi giá trị đã có. Không in bí mật (trừ khi hỏi SEED_PASSWORD ở cuối).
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

fill POSTGRES_PASSWORD "$(rand_hex 24)"
fill API_JWT_SECRET "$(rand_hex 32)"
# Mật khẩu người gõ tay: 16 ký tự hex, thêm chữ hoa và ký tự đặc biệt cho dễ qua chính sách mật khẩu sau này.
fill SEED_PASSWORD "Htx-$(rand_hex 8)!"

echo "Xong. Xem mật khẩu tài khoản mẫu: grep '^SEED_PASSWORD=' $env_file"
