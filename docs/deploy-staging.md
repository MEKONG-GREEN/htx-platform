# Deploy staging qua GitHub Actions

> **Hiện chưa dùng cho demo-htx.mekonggreen.vn.** Máy đó dùng chung nginx (giữ 80/443) với dự án khác nên triển khai bằng tay theo [infra/deploy/demo/README.md](../infra/deploy/demo/README.md). Bước deploy của workflow chỉ chạy bằng tay (**Run workflow**); push vào `dev` chỉ build và đẩy image lên GHCR. Tài liệu dưới đây dành cho một VPS riêng, nơi Caddy được chiếm 80/443.

Khi chạy workflow [deploy-staging.yml](../.github/workflows/deploy-staging.yml) bằng tay, nó:

1. Build 4 image Docker (`api`, `web`, `worker`, `tools`) và đẩy lên `ghcr.io/mekong-green/htx-*`, tag theo commit và `dev`.
2. SSH vào server, chép `infra/deploy/*` và file `.env` (tạo từ GitHub secrets) vào `/opt/htx`.
3. Chạy migration (`prisma migrate deploy`), tạo admin đầu tiên nếu chưa có, khởi động lại dịch vụ.
4. Gọi `https://demo-htx.mekonggreen.vn/health` để chắc chắn API đã lên.

PR vào `dev` có sửa `infra/`, `package.json` hoặc lockfile chỉ chạy bước build để kiểm tra Dockerfile, không deploy.

```
Internet ──443──► Caddy (HTTPS tự động)
                   ├─ /v1/*, /health, /docs ─► api:4000 ─► postgres:5432
                   └─ còn lại ──────────────► web:3000 ─► api:4000
                  worker ─► redis:6379
```

Chỉ Caddy mở cổng 80/443. Postgres, Redis, API, web không mở cổng ra ngoài.

| Đường dẫn                              | Nội dung                                   |
| -------------------------------------- | ------------------------------------------ |
| https://demo-htx.mekonggreen.vn/admin  | Web Admin                                  |
| https://demo-htx.mekonggreen.vn/t/{mã} | Trang truy xuất QR công khai               |
| https://demo-htx.mekonggreen.vn/v1/... | REST API (mobile gọi vào đây)              |
| https://demo-htx.mekonggreen.vn/docs   | Swagger (tắt bằng `API_ENABLE_DOCS=false`) |

## 1. Chuẩn bị server (làm một lần)

Yêu cầu: Ubuntu 22.04/24.04 (hoặc Debian 12), tối thiểu 2 vCPU, 4 GB RAM, 40 GB ổ đĩa.

```bash
# Cài Docker và compose plugin
curl -fsSL https://get.docker.com | sudo sh

# Tạo user riêng để deploy, cho phép chạy docker
sudo adduser --disabled-password --gecos "" deploy
sudo usermod -aG docker deploy

# Thư mục chứa cấu hình
sudo mkdir -p /opt/htx && sudo chown deploy:deploy /opt/htx

# Mở cổng (nếu dùng ufw). Nhớ mở cả firewall của nhà cung cấp VPS.
sudo ufw allow OpenSSH && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw allow 443/udp
```

**DNS:** tạo bản ghi `A` cho `demo-htx.mekonggreen.vn` trỏ về IP public của VPS. Caddy cần tên miền trỏ đúng thì mới lấy được chứng chỉ HTTPS.

## 2. Tạo khóa SSH cho GitHub Actions

Trên máy của bạn (không đặt passphrase):

```bash
ssh-keygen -t ed25519 -N "" -C "github-actions-htx-staging" -f htx_staging_deploy
```

Đưa khóa công khai lên server:

```bash
ssh-copy-id -i htx_staging_deploy.pub deploy@<IP_SERVER>
```

Lấy dấu vân tay server (để GitHub không bị giả mạo server):

```bash
ssh-keyscan -H <IP_SERVER>
```

## 3. Khai báo secrets trên GitHub

Vào **Settings → Environments → New environment**, đặt tên `staging`. Có thể bật **Deployment branches: Selected branches → `dev`** để chỉ nhánh `dev` được deploy.

Trong environment `staging`, thêm **Environment secrets**:

| Secret                      | Bắt buộc | Giá trị                                                              |
| --------------------------- | -------- | -------------------------------------------------------------------- |
| `STAGING_SSH_HOST`          | Có       | IP hoặc tên máy chủ VPS                                              |
| `STAGING_SSH_USER`          | Có       | `deploy`                                                             |
| `STAGING_SSH_KEY`           | Có       | Toàn bộ nội dung file `htx_staging_deploy` (khóa bí mật)             |
| `STAGING_SSH_PORT`          | Không    | Cổng SSH nếu khác 22                                                 |
| `STAGING_SSH_KNOWN_HOSTS`   | Nên có   | Kết quả lệnh `ssh-keyscan` ở bước 2                                  |
| `STAGING_POSTGRES_PASSWORD` | Có       | `openssl rand -hex 24`                                               |
| `STAGING_JWT_SECRET`        | Có       | `openssl rand -hex 32` (ít nhất 32 ký tự)                            |
| `STAGING_ADMIN_PHONE`       | Nên có   | Số điện thoại đăng nhập của admin đầu tiên                           |
| `STAGING_ADMIN_PASSWORD`    | Nên có   | Mật khẩu admin đầu tiên, ít nhất 10 ký tự                            |
| `STAGING_SEED_PASSWORD`     | Không    | Mật khẩu chung cho tài khoản mẫu khi chạy seed (mặc định `Htx@2026`) |

Lưu ý:

- Không dùng dấu nháy đơn `'` trong các giá trị.
- `STAGING_POSTGRES_PASSWORD` chỉ có tác dụng lần đầu Postgres khởi tạo dữ liệu. Muốn đổi về sau phải đổi trong Postgres trước (`ALTER USER htx PASSWORD '...'`) rồi mới sửa secret.
- Đổi `STAGING_JWT_SECRET` làm mọi người phải đăng nhập lại.
- Admin đầu tiên chỉ được tạo khi số điện thoại chưa có; deploy lại không ghi đè mật khẩu.

## 4. Deploy

- Bằng tay: **Actions → Deploy staging → Run workflow** (chọn nhánh `dev`). Tick **seed** nếu muốn nạp dữ liệu mẫu (2 HTX, 4 tài khoản trong `packages/db/prisma/seed.ts`). Chỉ seed trên staging, không seed production.

Image trên GHCR thuộc tổ chức MEKONG-GREEN, workflow dùng `GITHUB_TOKEN` của chính lần chạy để server tải image, không cần tạo token riêng.

## 5. Vận hành trên server

```bash
cd /opt/htx
docker compose ps                     # trạng thái dịch vụ
docker compose logs -f api            # log API
docker compose logs -f caddy          # lỗi HTTPS, chứng chỉ
docker compose restart web            # khởi động lại một dịch vụ
docker compose exec postgres psql -U htx -d htx   # vào DB
```

Quay về bản trước: **Actions → Deploy staging**, mở lần chạy thành công trước đó, bấm **Re-run all jobs**. Migration không tự quay ngược; nếu bản mới đã chạy migration thì cần sửa bằng migration mới.

### Sao lưu

`/opt/htx/backup.sh` dump DB ra `/opt/htx/backups/`, giữ 14 bản gần nhất. Đặt cron cho user `deploy`:

```bash
crontab -e
# thêm dòng:
0 2 * * * /opt/htx/backup.sh >> /opt/htx/backups/backup.log 2>&1
```

Khôi phục:

```bash
gunzip -c backups/htx-YYYYMMDD-HHMMSS.sql.gz | docker compose exec -T postgres psql -U htx -d htx
```

Nên chép thư mục `backups/` sang nơi khác (máy khác, S3) định kỳ.

## 6. App mobile

Build app trỏ vào staging bằng `EXPO_PUBLIC_API_URL=https://demo-htx.mekonggreen.vn`. Build bản cài đặt (EAS) sẽ làm ở bước sau.
