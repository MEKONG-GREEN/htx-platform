#!/usr/bin/env bash
# Deploy HTX Platform lên máy demo (infra/deploy/demo) từng bước, hỏi trước mỗi bước:
# kiểm tra máy → sao lưu DB, ảnh → lấy code → bổ sung .env → build và chạy → kiểm tra /health.
#
# Chạy trên máy chủ, tại gốc repo (mặc định bản mới nhất của nhánh dev):
#   bash infra/deploy/demo/deploy.sh [thư mục repo] [nhánh, tag hoặc commit]
# Ví dụ: bash infra/deploy/demo/deploy.sh /opt/stacks/htx-platform origin/dev
#
# Không in bí mật trong .env. Dừng ngay khi một lệnh lỗi. YES=1 thì chạy hết không hỏi (trừ bước xóa dữ liệu).
set -euo pipefail

# Bước 2 checkout code mới, có thể đổi chính tệp này khi bash đang đọc dở: chạy từ bản sao.
if [ -z "${HTX_DEPLOY_COPY:-}" ]; then
  copy=$(mktemp "${TMPDIR:-/tmp}/htx-deploy.XXXXXX")
  cp "$0" "$copy"
  HTX_DEPLOY_COPY=1 exec bash "$copy" "$@"
fi

REPO_DIR=${1:-$(git rev-parse --show-toplevel 2>/dev/null || echo /opt/stacks/htx-platform)}
TARGET=${2:-origin/dev}
DOMAIN=${DOMAIN:-demo-htx.mekonggreen.vn}
COMPOSE_FILE=infra/deploy/demo/docker-compose.yml
ENV_FILE=infra/deploy/demo/.env
BACKUP_DIR=${BACKUP_DIR:-$REPO_DIR/../htx-backups}
YES=${YES:-0}
PHOTO_VOLUME=htx-platform-demo_minio-data
# Image có sẵn trên máy (dịch vụ caddy), chỉ dùng lệnh tar.
TAR_IMAGE=caddy:2.10-alpine

bold() { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
warn() { printf '\033[33m  ! %s\033[0m\n' "$*"; }
fail() {
  printf '\033[31m  ✗ %s\033[0m\n' "$*" >&2
  exit 1
}
ok() { printf '\033[32m  ✓ %s\033[0m\n' "$*"; }

# ask "câu hỏi": y thì chạy, n thì bỏ qua bước, q thì thoát.
ask() {
  if [ "$YES" = 1 ]; then return 0; fi
  local answer
  while true; do
    read -r -p "  → $1 [y = chạy / n = bỏ qua / q = thoát] " answer
    case "$answer" in
      y | Y) return 0 ;;
      n | N) info "Bỏ qua."; return 1 ;;
      q | Q) info "Dừng theo yêu cầu."; exit 0 ;;
    esac
  done
}

dc() { docker compose -f "$COMPOSE_FILE" "$@"; }

postgres_running() { [ -n "$(dc ps --status running -q postgres 2>/dev/null)" ]; }

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 0/6: Kiểm tra máy chủ"
cd "$REPO_DIR" || fail "Không có thư mục $REPO_DIR (truyền đường dẫn repo làm tham số đầu)"
git rev-parse --git-dir >/dev/null 2>&1 || fail "$REPO_DIR không phải repo git"
docker compose version >/dev/null 2>&1 || fail "Thiếu Docker Compose v2"
info "Thư mục repo:   $REPO_DIR"
info "Đang chạy bản:  $(git rev-parse --short HEAD) ($(git log -1 --format=%cd --date=short))"
info "Sẽ lên bản:     $TARGET (lấy mới ở bước 2)"
info "Docker Compose: $(docker compose version --short)"
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  warn "Repo có file đã sửa trên máy chủ (checkout có thể lỗi):"
  git status --short --untracked-files=no | sed 's/^/    /'
fi
[ -f "$ENV_FILE" ] || warn "Chưa có $ENV_FILE: bước 3 sẽ tạo mới (máy chưa từng cài?)"
PREVIOUS=$(git rev-parse HEAD)
info "Trạng thái dịch vụ hiện tại:"
dc ps --format 'table {{.Service}}\t{{.Status}}' 2>/dev/null | sed 's/^/    /' || true
ask "Tiếp tục?" || exit 0

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 1/6: Sao lưu cơ sở dữ liệu và ảnh"
info "Bản mới có migration xóa bảng (thửa đất, loại đất); migration không hoàn tác được nên phải sao lưu trước."
BACKUP_FILE=""
if ! postgres_running; then
  warn "Postgres chưa chạy: không có gì để sao lưu (lần cài đầu)."
elif ask "Sao lưu DB vào $BACKUP_DIR?"; then
  mkdir -p "$BACKUP_DIR"
  chmod 700 "$BACKUP_DIR"
  BACKUP_FILE="$BACKUP_DIR/htx-$(date +%Y%m%d-%H%M%S)-$(git rev-parse --short HEAD).dump"
  dc exec -T postgres pg_dump -U htx -Fc htx >"$BACKUP_FILE"
  chmod 600 "$BACKUP_FILE"
  [ -s "$BACKUP_FILE" ] || fail "Tệp sao lưu rỗng: $BACKUP_FILE"
  ok "Đã sao lưu: $BACKUP_FILE ($(du -h "$BACKUP_FILE" | cut -f1))"
fi

# Ảnh và chữ ký nằm ngoài DB. Volume chưa có là máy chưa từng chạy bản có kho ảnh.
if docker volume inspect "$PHOTO_VOLUME" >/dev/null 2>&1; then
  if ask "Sao lưu kho ảnh vào $BACKUP_DIR?"; then
    mkdir -p "$BACKUP_DIR"
    chmod 700 "$BACKUP_DIR"
    PHOTO_BACKUP="$BACKUP_DIR/htx-photos-$(date +%Y%m%d-%H%M%S).tar"
    (umask 077 && docker run --rm --network none -v "$PHOTO_VOLUME:/data:ro" "$TAR_IMAGE" tar -C /data -cf - . >"$PHOTO_BACKUP")
    ok "Đã sao lưu ảnh: $PHOTO_BACKUP ($(du -h "$PHOTO_BACKUP" | cut -f1))"
  fi
else
  info "Chưa có kho ảnh: không có ảnh để sao lưu."
fi

# DB tạo từ bản NestJS (Prisma) không lên thẳng bản Go được (README: down -v một lần).
if postgres_running; then
  prisma=$(dc exec -T postgres psql -U htx -d htx -tAc "SELECT to_regclass('public._prisma_migrations') IS NOT NULL" | tr -d '[:space:]')
  if [ "$prisma" = "t" ]; then
    warn "DB đang là của bản NestJS cũ (có bảng _prisma_migrations). Bản Go cần DB trống:"
    warn "lệnh sau XÓA TOÀN BỘ dữ liệu: docker compose -f $COMPOSE_FILE down -v"
    if [ "$YES" != 1 ]; then
      read -r -p "  → Gõ XOA để xóa dữ liệu và tiếp tục, phím khác để thoát: " answer
      [ "$answer" = "XOA" ] || exit 0
    else
      fail "Cần xác nhận xóa dữ liệu bằng tay (chạy lại không đặt YES=1)."
    fi
    dc down -v
    ok "Đã xóa dữ liệu bản cũ."
  fi
fi

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 2/6: Lấy code bản $TARGET"
if ask "Chạy git fetch và checkout $TARGET?"; then
  git fetch --tags origin
  git checkout --quiet --detach "$TARGET"
  ok "Đang ở $(git rev-parse --short HEAD): $(git log -1 --format=%s)"
fi

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 3/6: Bổ sung cấu hình .env"
info "Chỉ thêm biến mới của .env.example và sinh bí mật còn trống; không đổi giá trị đã có, không in bí mật."
if ask "Chạy gen-secrets.sh?"; then
  sh infra/deploy/demo/gen-secrets.sh
fi
if ! grep -qE "^SMTP_HOST=['\"]?[^'\"[:space:]]" "$ENV_FILE" 2>/dev/null; then
  warn "Chưa cấu hình SMTP: không gửi được email mật khẩu tạm, OTP. Cấu hình: bash infra/deploy/demo/smtp-config.sh"
fi
HTTP_PORT=$(grep -E '^HTTP_PORT=' "$ENV_FILE" 2>/dev/null | tail -1 | cut -d= -f2)
HTTP_PORT=${HTTP_PORT:-9086}

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 4/6: Build và chạy (migrate → seed → minio → api → web → caddy)"
info "Build image mất vài phút (lần đầu build thêm MinIO từ mã nguồn). Migration chạy tự động trước khi api mới bật."
if ask "Chạy docker compose up -d --build --wait --remove-orphans?"; then
  if ! dc up -d --build --wait --remove-orphans; then
    warn "Có dịch vụ không lên. Log gần nhất:"
    dc logs --tail=80 migrate seed minio api web caddy || true
    warn "Quay lại bản cũ: git checkout $PREVIOUS && docker compose -f $COMPOSE_FILE up -d --build --wait"
    [ -n "$BACKUP_FILE" ] && warn "Khôi phục DB: docker compose -f $COMPOSE_FILE exec -T postgres pg_restore -U htx -d htx --clean --if-exists < $BACKUP_FILE"
    fail "Bước 4 lỗi. Gửi phần log trên (bỏ dòng có mật khẩu, token) để xem tiếp."
  fi
  # Compose không tạo lại caddy khi chỉ nội dung Caddyfile đổi.
  dc up -d --no-deps --force-recreate caddy
  ok "Các dịch vụ đã chạy."
fi

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 5/6: Kiểm tra"
# check gọi url tới khi trả status ok, tối đa khoảng 60 giây (Caddy không có healthcheck, vừa bật còn chưa nhận kết nối).
check() {
  local url=$1 body
  for _ in $(seq 1 20); do
    if body=$(curl -fsS --max-time 10 "$url" 2>&1) && printf '%s' "$body" | grep -q '"status":"ok"'; then
      ok "$url → $body"
      return 0
    fi
    sleep 3
  done
  warn "$url → $body"
  return 1
}
# check_photos gọi kho ảnh qua tên miền không kèm chữ ký: MinIO phải từ chối bằng 403 AccessDenied. Trả khác là nginx hay
# Caddy chưa chuyển /htx-photos/ tới MinIO, app sẽ không tải được ảnh.
check_photos() {
  local url=$1 body
  body=$(curl -s --max-time 10 -w ' %{http_code}' "$url" || true)
  case "$body" in
    *AccessDenied*' 403') ok "$url → 403 (kho ảnh chạy, bucket riêng tư)" ;;
    *) warn "$url → ${body##* }: kho ảnh chưa thông qua tên miền"; return 1 ;;
  esac
}
if ask "Gọi /health và kho ảnh trên máy chủ, qua tên miền?"; then
  failed=0
  check "http://127.0.0.1:$HTTP_PORT/health" || failed=1
  check "https://$DOMAIN/health" || failed=1
  check_photos "https://$DOMAIN/htx-photos/kiem-tra" || failed=1
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "https://$DOMAIN/admin/login" || true)
  if [ "$code" = 200 ]; then ok "https://$DOMAIN/admin/login → 200"; else warn "https://$DOMAIN/admin/login → $code"; failed=1; fi
  [ "$failed" = 0 ] || warn "Có kiểm tra lỗi: xem log bằng docker compose -f $COMPOSE_FILE logs --tail=200 minio api web caddy"
fi

# ---------------------------------------------------------------------------------------------------------------------
bold "Bước 6/6: Tóm tắt"
dc ps --format 'table {{.Service}}\t{{.Status}}' | sed 's/^/    /'
info "Bản đang chạy: $(git rev-parse --short HEAD) (trước đó: $(git rev-parse --short "$PREVIOUS"))"
[ -n "$BACKUP_FILE" ] && info "Sao lưu DB:    $BACKUP_FILE"
info "Quay lại bản cũ nếu cần:"
info "  git checkout $PREVIOUS && docker compose -f $COMPOSE_FILE up -d --build --wait"
[ -n "$BACKUP_FILE" ] && info "  docker compose -f $COMPOSE_FILE exec -T postgres pg_restore -U htx -d htx --clean --if-exists < $BACKUP_FILE"
ok "Xong."
