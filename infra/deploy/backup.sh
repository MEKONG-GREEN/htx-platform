#!/usr/bin/env bash
# Sao lưu DB staging. Đặt cron trên server, ví dụ 2 giờ sáng mỗi ngày:
#   0 2 * * * /opt/htx/backup.sh >> /opt/htx/backups/backup.log 2>&1
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p backups
file="backups/htx-$(date +%Y%m%d-%H%M%S).sql.gz"
docker compose exec -T postgres pg_dump -U htx -d htx --no-owner | gzip > "$file"
# Giữ 14 bản gần nhất
ls -1t backups/htx-*.sql.gz | tail -n +15 | xargs -r rm --
echo "Đã sao lưu: $file"
