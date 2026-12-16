#!/usr/bin/env bash
# Kiểm tra và cấu hình SMTP cho máy demo. Email dùng cho: mật khẩu tạm khi Admin tạo hoặc đặt lại tài khoản, OTP quên
# mật khẩu, link ký hợp đồng gửi bên mua. Thiếu SMTP thì API vẫn chạy nhưng không gửi được email nào.
#
# Chạy trên máy chủ, tại gốc repo:
#   bash infra/deploy/demo/smtp-config.sh                 kiểm tra; chưa đủ thì hỏi để cấu hình, gửi thử, lưu, bật lại api
#   bash infra/deploy/demo/smtp-config.sh --check         chỉ kiểm tra, không sửa gì (mã thoát 1 khi chưa dùng được)
#   bash infra/deploy/demo/smtp-config.sh --test <email>  gửi một email thử bằng cấu hình đang có trong .env
#
# Đổi tệp: ENV_FILE=... COMPOSE_FILE=... bash infra/deploy/demo/smtp-config.sh
#
# Staging (workflow deploy-staging) ghi đè .env mỗi lần deploy: đặt SMTP bằng GitHub secrets STAGING_SMTP_*
# (docs/deploy-staging.md), không sửa tay trên server.
#
# Không in mật khẩu SMTP. Mật khẩu không nằm trên dòng lệnh: curl đọc cấu hình qua stdin.
set -euo pipefail

ENV_FILE=${ENV_FILE:-infra/deploy/demo/.env}
COMPOSE_FILE=${COMPOSE_FILE:-infra/deploy/demo/docker-compose.yml}

bold() { printf '\n\033[1m%s\033[0m\n' "$*"; }
info() { printf '  %s\n' "$*"; }
warn() { printf '\033[33m  ! %s\033[0m\n' "$*"; }
err() { printf '\033[31m  ✗ %s\033[0m\n' "$*"; }
fail() {
  err "$*" >&2
  exit 1
}
ok() { printf '\033[32m  ✓ %s\033[0m\n' "$*"; }

usage() { sed -n '2,15p' "$0" | sed 's/^# \{0,1\}//'; }

# yes_no "câu hỏi" [mặc định y|n]: trả 0 khi trả lời có.
yes_no() {
  local answer def=${2:-y} hint='[Y/n]'
  [ "$def" = n ] && hint='[y/N]'
  # Hết stdin (chạy không có bàn phím) thì coi là không, không lấy mặc định.
  read -r -p "  → $1 $hint " answer || return 1
  answer=${answer:-$def}
  [ "$answer" = y ] || [ "$answer" = Y ]
}

# ---------------------------------------------------------------------------------------------------------------------
# Đọc, ghi .env. Giá trị ghi trong nháy đơn để docker compose không diễn giải ký tự $ (cùng cách workflow staging).

# get_env KEY: giá trị của dòng KEY= cuối cùng, bỏ nháy đơn hoặc nháy kép bao ngoài.
get_env() {
  local line value
  line=$(grep -E "^$1=" "$ENV_FILE" 2>/dev/null | tail -1) || true
  value=${line#*=}
  case "$value" in
    \'*\') value=${value#\'} value=${value%\'} ;;
    \"*\") value=${value#\"} value=${value%\"} ;;
  esac
  printf '%s' "$value"
}

# set_env KEY VALUE: thay mọi dòng KEY= bằng một dòng KEY='VALUE', chưa có thì thêm cuối tệp.
# Ghi đè nội dung tại chỗ (không mv tệp tạm): giữ chủ sở hữu, quyền và symlink của .env, kể cả khi chạy bằng sudo.
set_env() {
  local key=$1 value=$2 tmp
  tmp=$(mktemp)
  KEY=$key LINE="$key='$value'" awk '
    index($0, ENVIRON["KEY"] "=") == 1 { if (!done) print ENVIRON["LINE"]; done = 1; next }
    { print }
    END { if (!done) print ENVIRON["LINE"] }
  ' "$ENV_FILE" >"$tmp"
  cat "$tmp" >"$ENV_FILE"
  rm -f "$tmp"
  chmod 600 "$ENV_FILE"
}

# ---------------------------------------------------------------------------------------------------------------------
# Kiểm cấu hình theo đúng luật của API (apps/backend/internal/platform/config, platform/mail).

is_local_host() {
  case "$1" in localhost | 127.* | ::1) return 0 ;; *) return 1 ;; esac
}

# from_address "Tên <a@b>" | "a@b" → a@b
from_address() {
  local v=$1
  case "$v" in *'<'*'>'*) v=${v##*<} v=${v%%>*} ;; esac
  printf '%s' "$v"
}

# Các hàm dưới so khớp ở locale C: chỉ nhận ASCII. Ở locale UTF-8, một byte UTF-8 dở dang (bộ gõ tiếng Việt xóa lùi chữ
# có dấu, phím mũi tên) không hiện trên màn hình nhưng làm giá trị sai.

# is_ascii VALUE: chỉ gồm ký tự ASCII in được.
is_ascii() {
  local LC_ALL=C
  [[ $1 =~ ^[[:print:]]*$ ]]
}

# has_control VALUE: có ký tự điều khiển (phím mũi tên, xóa lùi do bộ gõ gửi vào).
has_control() {
  local LC_ALL=C
  [[ $1 =~ [[:cntrl:]] ]]
}

# shown VALUE: in giá trị; có ký tự ẩn hoặc không phải ASCII thì in dạng $'...' để thấy được.
shown() { if is_ascii "$1"; then printf '%s' "$1"; else printf '%q' "$1"; fi; }

valid_email() {
  local LC_ALL=C re='^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}$'
  [[ $1 =~ $re ]]
}

# valid_host: tên máy hoặc IPv4, không có https://, dấu /, cổng.
valid_host() {
  local LC_ALL=C re='^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$'
  [[ $1 =~ $re ]]
}

# normalize_host: bỏ phần thừa khi dán cả địa chỉ web ("https://mail.vd.vn/" → "mail.vd.vn").
normalize_host() {
  local v=$1
  v=${v#*://} v=${v%%/*}
  printf '%s' "$v"
}

# validate HOST PORT FROM USER PASS: in lỗi và cảnh báo, trả 1 khi có lỗi (API sẽ không khởi động hoặc không gửi được).
validate() {
  local host=$1 port=$2 from=$3 user=$4 pass=$5 bad=0 v
  for v in "$host" "$port" "$from" "$user" "$pass"; do
    if [[ "$v" == *"'"* || "$v" == *$'\n'* ]]; then
      err "Giá trị không được chứa dấu nháy đơn (') hoặc xuống dòng"
      return 1
    fi
  done
  if [ -z "$host" ]; then
    err "SMTP_HOST trống: API tắt gửi email (quên mật khẩu trả EMAIL_UNAVAILABLE, không gửi được mật khẩu tạm)"
    return 1
  fi
  if is_local_host "$host"; then
    err "SMTP_HOST=$host: api chạy trong container, localhost là chính container api, không phải máy chủ"
    bad=1
  elif ! valid_host "$host"; then
    err "SMTP_HOST=$(shown "$host"): chỉ ghi tên máy chủ, ví dụ smtp.ten-mien.vn (không có https://, dấu /, cổng)"
    bad=1
  fi
  if ! [[ "$port" =~ ^[0-9]+$ ]] || [ "$port" -lt 1 ] || [ "$port" -gt 65535 ]; then
    err "SMTP_PORT=$port: phải là số cổng 1–65535"
    bad=1
  elif [ "$port" = 465 ]; then
    err "SMTP_PORT=465 (TLS ngay từ đầu) chưa được API hỗ trợ: dùng 587 (STARTTLS)"
    bad=1
  fi
  if [ -z "$from" ]; then
    err "SMTP_FROM trống: bắt buộc khi có SMTP_HOST, dạng \"App HTX <no-reply@ten-mien>\""
    bad=1
  elif ! valid_email "$(from_address "$from")"; then
    err "SMTP_FROM=$(shown "$from"): không đúng dạng \"Tên <dia-chi@ten-mien>\" hoặc dia-chi@ten-mien"
    bad=1
  elif has_control "$from"; then
    err "SMTP_FROM=$(shown "$from"): có ký tự ẩn (bộ gõ tiếng Việt, phím mũi tên): nhập lại"
    bad=1
  fi
  if [ -n "$user" ] && ! is_ascii "$user"; then
    err "SMTP_USERNAME=$(shown "$user"): có ký tự ẩn hoặc chữ có dấu: tắt bộ gõ tiếng Việt rồi nhập lại"
    bad=1
  fi
  if has_control "$pass"; then
    err "SMTP_PASSWORD có ký tự ẩn (bộ gõ tiếng Việt, phím mũi tên): tắt bộ gõ rồi nhập lại"
    bad=1
  fi
  if [ -n "$user" ] && [ -z "$pass" ]; then
    err "Có SMTP_USERNAME nhưng thiếu SMTP_PASSWORD (phải có cả hai hoặc bỏ trống cả hai)"
    bad=1
  elif [ -z "$user" ] && [ -n "$pass" ]; then
    err "Có SMTP_PASSWORD nhưng thiếu SMTP_USERNAME (phải có cả hai hoặc bỏ trống cả hai)"
    bad=1
  elif [ -z "$user" ]; then
    warn "Không có SMTP_USERNAME: hầu hết nhà cung cấp email bắt đăng nhập; không đăng nhập thì email có thể đi không mã hóa"
  fi
  return "$bad"
}

show_config() {
  local pass_state='(trống)'
  [ -n "$5" ] && pass_state='(đã đặt, không hiện)'
  info "SMTP_HOST     = ${1:-(trống)}"
  info "SMTP_PORT     = ${2:-(trống, API dùng 587)}"
  info "SMTP_FROM     = ${3:-(trống)}"
  info "SMTP_USERNAME = ${4:-(trống)}"
  info "SMTP_PASSWORD = $pass_state"
}

# ---------------------------------------------------------------------------------------------------------------------
# Gửi email thử bằng curl, cùng đường đi với API (platform/mail): kết nối thường rồi STARTTLS, chỉ đăng nhập AUTH PLAIN
# (smtp.PlainAuth). Không ép PLAIN thì curl tự chọn LOGIN/CRAM-MD5..., gửi thử qua mà API vẫn bị từ chối.

send_test() {
  local host=$1 port=$2 from=$3 user=$4 pass=$5 to=$6 msg cfg subject rc=0 out
  command -v curl >/dev/null || fail "Thiếu curl để gửi email thử"
  msg=$(mktemp)
  chmod 600 "$msg"
  # Tiêu đề tiếng Việt mã hóa RFC 2047, thân UTF-8.
  subject="=?UTF-8?B?$(printf '%s' 'App HTX: email thử cấu hình SMTP' | base64 | tr -d '\n')?="
  {
    printf 'From: %s\r\n' "$from"
    printf 'To: <%s>\r\n' "$to"
    printf 'Subject: %s\r\n' "$subject"
    printf 'Date: %s\r\n' "$(LC_ALL=C date -R)"
    printf 'MIME-Version: 1.0\r\nContent-Type: text/plain; charset="utf-8"\r\nContent-Transfer-Encoding: 8bit\r\n\r\n'
    printf 'Email thử từ script infra/deploy/demo/smtp-config.sh trên máy %s.\r\n' "$(hostname)"
    printf 'Nhận được email này nghĩa là API gửi được mật khẩu tạm, OTP và link ký hợp đồng.\r\n'
  } >"$msg"

  # Cấu hình curl đọc từ stdin: mật khẩu không hiện trên dòng lệnh (ps). Trong nháy kép phải thoát \ và ".
  q() {
    local v=${1//\\/\\\\}
    printf '"%s"' "${v//\"/\\\"}"
  }
  cfg="url = $(q "smtp://$host:$port")"$'\n'
  cfg+="mail-from = $(q "$(from_address "$from")")"$'\n'
  cfg+="mail-rcpt = $(q "$to")"$'\n'
  cfg+="upload-file = $(q "$msg")"$'\n'
  cfg+="connect-timeout = 15"$'\n'"max-time = 30"$'\n'"silent"$'\n'"show-error"$'\n'
  # API bắt TLS khi đăng nhập (net/smtp từ chối gửi mật khẩu khi chưa TLS); bắt curl làm giống vậy.
  is_local_host "$host" || cfg+="ssl-reqd"$'\n'
  if [ -n "$user" ]; then
    cfg+="user = $(q "$user:$pass")"$'\n'
    cfg+="login-options = \"AUTH=PLAIN\""$'\n'
  fi

  info "Đang gửi tới $to qua $host:$port ..."
  out=$(printf '%s' "$cfg" | curl -K - 2>&1) || rc=$?
  rm -f "$msg"
  if [ "$rc" = 0 ]; then
    ok "Máy chủ SMTP đã nhận email. Kiểm hộp thư $to (cả thư rác)."
    return 0
  fi
  [ -n "$pass" ] && out=${out//"$pass"/***}
  err "Gửi thử lỗi (curl mã $rc): $out"
  case "$rc" in
    6) info "Không phân giải được tên $host: kiểm lại SMTP_HOST." ;;
    7 | 28) info "Không kết nối được $host:$port: kiểm tường lửa của máy chủ (cổng ra $port) và tên máy." ;;
    35 | 60 | 64) info "Lỗi TLS/STARTTLS: máy chủ không hỗ trợ STARTTLS ở cổng $port, hoặc chứng chỉ không khớp tên $host." ;;
    67) info "Bị từ chối đăng nhập: sai tên đăng nhập/mật khẩu (Gmail, Google Workspace cần App Password), hoặc máy chủ không nhận AUTH PLAIN (API chỉ dùng PLAIN)." ;;
    55) info "Máy chủ từ chối người gửi hoặc người nhận: SMTP_FROM phải là địa chỉ/tên miền đã xác minh ở nhà cung cấp." ;;
  esac
  return 1
}

# ---------------------------------------------------------------------------------------------------------------------
# Cấu hình api đang chạy (container distroless không có shell: đọc biến môi trường qua docker inspect).

dc() { docker compose --env-file "$ENV_FILE" -f "$COMPOSE_FILE" "$@"; }

UP_API="docker compose --env-file $ENV_FILE -f $COMPOSE_FILE up -d --no-deps --force-recreate --wait api"

running_api() {
  command -v docker >/dev/null || return 1
  dc ps --status running -q api 2>/dev/null | head -1
}

# check_running so cả 5 biến SMTP của api đang chạy với .env (mật khẩu chỉ so, không in).
check_running() {
  local id envs key run want differ=()
  id=$(running_api) || true
  if [ -z "$id" ]; then
    info "api chưa chạy (hoặc không có Docker): bỏ qua kiểm tra cấu hình đang chạy."
    return 0
  fi
  envs=$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$id")
  env_of() { printf '%s\n' "$envs" | sed -n "s/^$1=//p"; }
  if [ -z "$(env_of SMTP_HOST)" ]; then
    warn "api đang chạy KHÔNG có SMTP_HOST: hiện không gửi được email."
  else
    ok "api đang chạy với SMTP_HOST=$(env_of SMTP_HOST), SMTP_FROM=$(env_of SMTP_FROM)"
  fi
  for key in SMTP_HOST SMTP_PORT SMTP_FROM SMTP_USERNAME SMTP_PASSWORD; do
    run=$(env_of "$key")
    want=$(get_env "$key")
    # docker-compose.yml đặt SMTP_PORT mặc định 587 khi .env để trống.
    [ "$key" = SMTP_PORT ] && want=${want:-587}
    [ "$run" = "$want" ] || differ+=("$key")
  done
  if [ "${#differ[@]}" -gt 0 ]; then
    warn "api đang chạy khác .env ở: ${differ[*]}. Cần bật lại api: $UP_API"
  fi
}

# restart_api BACKUP: tạo lại container api để nhận .env mới (--force-recreate: luôn có container và log mới).
# Không lên thì in log, hỏi khôi phục .env từ BACKUP và bật lại api với cấu hình cũ.
restart_api() {
  local backup=$1 since
  if ! command -v docker >/dev/null; then
    warn "Không có Docker: tự bật lại api để nhận cấu hình mới: $UP_API"
    return 0
  fi
  if ! yes_no "Bật lại api để nhận cấu hình mới (khoảng vài giây gián đoạn)?"; then
    info "Nhớ chạy sau: $UP_API"
    return 0
  fi
  since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  if ! dc up -d --no-deps --force-recreate --wait api; then
    err "api không lên với cấu hình mới. Log gần nhất:"
    dc logs --no-log-prefix --since "$since" --tail 30 api 2>/dev/null | sed 's/^/    /' || true
    if yes_no "Khôi phục .env từ $backup và bật lại api với cấu hình cũ?"; then
      cat "$backup" >"$ENV_FILE"
      if dc up -d --no-deps --force-recreate --wait api; then
        ok "Đã khôi phục cấu hình cũ, api đã chạy lại."
      else
        err "api vẫn không lên sau khi khôi phục: xem docker compose --env-file $ENV_FILE -f $COMPOSE_FILE logs api"
      fi
    else
      info "Khôi phục bằng tay: cat $backup > $ENV_FILE && $UP_API"
    fi
    return 1
  fi
  if dc logs --no-log-prefix --since "$since" api 2>/dev/null | grep -q 'chưa cấu hình SMTP_HOST'; then
    warn "Log api vẫn báo chưa cấu hình SMTP_HOST: kiểm lại $ENV_FILE."
    return 1
  fi
  ok "api đã chạy lại với cấu hình SMTP mới."
}

# ---------------------------------------------------------------------------------------------------------------------

configure() {
  local host port from user pass newpass to
  host=$(get_env SMTP_HOST) port=$(get_env SMTP_PORT) from=$(get_env SMTP_FROM)
  user=$(get_env SMTP_USERNAME) pass=$(get_env SMTP_PASSWORD)
  bold "Nhập cấu hình SMTP (Enter để giữ giá trị trong ngoặc vuông)"
  info "Ví dụ: Google Workspace smtp.gmail.com:587 (dùng App Password), Amazon SES email-smtp.<vùng>.amazonaws.com:587,"
  info "Mailgun smtp.mailgun.org:587. Nhà cung cấp do Dev Lead chọn (BRD Mục IX)."
  info "Nên tắt bộ gõ tiếng Việt (Unikey, EVKey) khi nhập."
  # cur VALUE: "[VALUE] " khi có giá trị, để trống thì không hiện ngoặc (Enter không điền gì).
  cur() { [ -n "$1" ] && printf '[%s] ' "$1"; true; }
  while true; do
    # -e: đọc bằng readline, nên phím mũi tên, xóa lùi chữ có dấu, dán đều chạy đúng.
    read -e -r -p "  SMTP_HOST $(cur "$host")(tên máy, ví dụ smtp.ten-mien.vn): " v && host=${v:-$host}
    v=$(normalize_host "$host")
    if [ "$v" != "$host" ]; then
      info "SMTP_HOST chỉ cần tên máy: dùng $v"
      host=$v
    fi
    read -e -r -p "  SMTP_PORT [${port:-587}]: " v && port=${v:-${port:-587}}
    read -e -r -p "  SMTP_FROM $(cur "$from")(ví dụ: App HTX <no-reply@ten-mien>): " v && from=${v:-$from}
    read -e -r -p "  SMTP_USERNAME $(cur "$user")(gõ - để bỏ trống): " v && user=${v:-$user}
    [ "$user" = - ] && user='' pass=''
    if [ -n "$user" ]; then
      local hint='trống'
      [ -n "$pass" ] && hint='Enter để giữ mật khẩu đang có'
      # IFS= : giữ nguyên khoảng trắng đầu/cuối của mật khẩu (API dùng SMTP_PASSWORD nguyên văn).
      IFS= read -r -s -p "  SMTP_PASSWORD ($hint): " newpass
      echo
      pass=${newpass:-$pass}
    fi
    echo
    show_config "$host" "$port" "$from" "$user" "$pass"
    if validate "$host" "$port" "$from" "$user" "$pass"; then break; fi
    yes_no "Nhập lại?" || fail "Chưa lưu gì."
  done

  bold "Gửi email thử trước khi lưu"
  while true; do
    read -e -r -p "  → Địa chỉ nhận email thử (Enter để bỏ qua): " to || to=''
    if [ -z "$to" ] || valid_email "$to"; then break; fi
    err "Địa chỉ $(shown "$to") không hợp lệ (có ký tự ẩn thì tắt bộ gõ tiếng Việt rồi gõ lại)."
  done
  if [ -n "$to" ]; then
    if ! send_test "$host" "$port" "$from" "$user" "$pass" "$to"; then
      yes_no "Gửi thử lỗi. Vẫn lưu cấu hình này?" n || fail "Chưa lưu gì."
    fi
  else
    warn "Bỏ qua gửi thử: chưa chắc cấu hình gửi được."
  fi

  bold "Lưu vào $ENV_FILE"
  yes_no "Lưu cấu hình SMTP?" || fail "Chưa lưu gì."
  local backup
  backup="$ENV_FILE.bak-$(date +%Y%m%d-%H%M%S)"
  cp -p "$ENV_FILE" "$backup"
  chmod 600 "$backup"
  set_env SMTP_HOST "$host"
  set_env SMTP_PORT "$port"
  set_env SMTP_FROM "$from"
  set_env SMTP_USERNAME "$user"
  set_env SMTP_PASSWORD "$pass"
  ok "Đã lưu (bản cũ: $backup, có mật khẩu cũ: xóa khi không cần)."

  bold "Áp dụng"
  restart_api "$backup"
}

main() {
  local mode=${1:-}
  case "$mode" in
    -h | --help)
      usage
      exit 0
      ;;
    '' | --check | --test) ;;
    *)
      usage
      exit 2
      ;;
  esac
  [ -f "$ENV_FILE" ] || fail "Không có $ENV_FILE: chạy tại gốc repo, sau sh infra/deploy/demo/gen-secrets.sh (hoặc đặt ENV_FILE=...)"
  umask 077

  bold "Cấu hình SMTP trong $ENV_FILE"
  local host port from user pass usable=0
  host=$(get_env SMTP_HOST) port=$(get_env SMTP_PORT) from=$(get_env SMTP_FROM)
  user=$(get_env SMTP_USERNAME) pass=$(get_env SMTP_PASSWORD)
  show_config "$host" "$port" "$from" "$user" "$pass"
  if validate "$host" "${port:-587}" "$from" "$user" "$pass"; then
    usable=1
    ok "Cấu hình đủ để API gửi email (chưa thử kết nối thật: dùng --test <email>)."
  fi

  bold "api đang chạy"
  check_running

  case "$mode" in
    --check)
      [ "$usable" = 1 ] || exit 1
      ;;
    --test)
      local to=${2:-}
      if [ -z "$to" ] || ! valid_email "$to"; then fail "Cần địa chỉ nhận hợp lệ: --test <email> (đang là: $(shown "$to"))"; fi
      [ "$usable" = 1 ] || fail "Cấu hình chưa đủ: chạy không tham số để cấu hình."
      bold "Gửi email thử"
      send_test "$host" "${port:-587}" "$from" "$user" "$pass" "$to"
      ;;
    '')
      if [ "$usable" = 1 ]; then
        yes_no "Cấu hình đã đủ. Muốn sửa lại?" n || exit 0
      else
        yes_no "Cấu hình chưa dùng được. Cấu hình ngay?" || exit 1
      fi
      configure
      ;;
  esac
}

main "$@"
