# Deploy staging qua GitHub Actions

> **Hiện chưa dùng cho demo-htx.mekonggreen.vn.** Máy đó dùng chung nginx (giữ 80/443) với dự án khác nên triển khai bằng tay theo [infra/deploy/demo/README.md](../infra/deploy/demo/README.md). Bước deploy của workflow chỉ chạy bằng tay (**Run workflow**); push vào `dev` chỉ build và đẩy image lên GHCR. Tài liệu dưới đây dành cho một VPS riêng, nơi Caddy được chiếm 80/443.

Khi chạy workflow [deploy-staging.yml](../.github/workflows/deploy-staging.yml) bằng tay, nó:

1. Build 2 image Docker (`backend`: lệnh `api` và `migrate` của Go; `web`) và đẩy lên `ghcr.io/mekong-green/htx-*`, tag theo commit và `dev`.
2. SSH vào server, chép `infra/deploy/*` và file `.env` (tạo từ GitHub secrets) vào `/opt/htx`.
3. `docker compose up -d --wait`: `migrate` áp migration rồi dừng, `seed` tạo admin đầu tiên và dữ liệu mẫu (nếu có secret) rồi dừng, `api` chỉ bật khi hai bước đó thành công, `web` chờ `api` khỏe.
4. Gọi `https://demo-htx.mekonggreen.vn/health` để chắc chắn API đã lên.

PR vào `dev` có sửa `infra/`, `apps/backend/go.mod`, `package.json` hoặc lockfile chỉ chạy bước build để kiểm tra Dockerfile, không deploy.

```
Internet ──443──► Caddy (HTTPS tự động)
                   ├─ /v1/*, /health ─► api:4000 ─► postgres:5432
                   └─ còn lại ────────► web:3000 ─► api:4000
```

Chỉ Caddy mở cổng 80/443. Postgres, API, web không mở cổng ra ngoài.

| Đường dẫn                              | Nội dung                      |
| -------------------------------------- | ----------------------------- |
| https://demo-htx.mekonggreen.vn/admin  | Web Admin                     |
| https://demo-htx.mekonggreen.vn/t/{mã} | Trang truy xuất QR công khai  |
| https://demo-htx.mekonggreen.vn/v1/... | REST API (mobile gọi vào đây) |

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

| Secret                             | Bắt buộc       | Giá trị                                                            |
| ---------------------------------- | -------------- | ------------------------------------------------------------------ |
| `STAGING_SSH_HOST`                 | Có             | IP hoặc tên máy chủ VPS                                            |
| `STAGING_SSH_USER`                 | Có             | `deploy`                                                           |
| `STAGING_SSH_KEY`                  | Có             | Toàn bộ nội dung file `htx_staging_deploy` (khóa bí mật)           |
| `STAGING_SSH_PORT`                 | Không          | Cổng SSH nếu khác 22                                               |
| `STAGING_SSH_KNOWN_HOSTS`          | Nên có         | Kết quả lệnh `ssh-keyscan` ở bước 2                                |
| `STAGING_POSTGRES_PASSWORD`        | Có             | `openssl rand -hex 24`                                             |
| `STAGING_JWT_SECRET`               | Có             | `openssl rand -hex 32` (ít nhất 32 ký tự), khóa ký token đăng nhập |
| `STAGING_BOOTSTRAP_ADMIN_PHONE`    | Không          | SĐT admin đầu tiên (quản trị nền tảng); trống thì không tạo        |
| `STAGING_BOOTSTRAP_ADMIN_PASSWORD` | Không          | Mật khẩu admin đầu tiên, ít nhất 10 ký tự                          |
| `STAGING_SEED_PASSWORD`            | Không          | Có thì thêm dữ liệu mẫu (2 HTX, 4 tài khoản giả) với mật khẩu này  |
| `STAGING_SMTP_HOST`                | Nên có         | Máy chủ SMTP; trống thì API tắt gửi email (mật khẩu tạm, OTP)      |
| `STAGING_SMTP_PORT`                | Không          | Mặc định 587 (STARTTLS); 465 chưa hỗ trợ                           |
| `STAGING_SMTP_FROM`                | Có khi có host | Người gửi, ví dụ `App HTX <no-reply@ten-mien>`                     |
| `STAGING_SMTP_USERNAME`            | Không          | Tài khoản SMTP; có thì phải có cả `STAGING_SMTP_PASSWORD`          |
| `STAGING_SMTP_PASSWORD`            | Không          | Mật khẩu SMTP (Gmail, Google Workspace: App Password)              |

Lưu ý:

- Không dùng dấu nháy đơn `'` trong các giá trị: workflow bỏ dấu này đi; riêng secret `STAGING_SMTP_*` có dấu `'` thì workflow dừng với lỗi.
- `STAGING_POSTGRES_PASSWORD` chỉ có tác dụng lần đầu Postgres khởi tạo dữ liệu. Muốn đổi về sau phải đổi trong Postgres trước (`ALTER USER htx PASSWORD '...'`) rồi mới sửa secret.
- Đổi `STAGING_JWT_SECRET` làm mọi người phải đăng nhập lại.
- Admin đầu tiên chỉ được tạo khi SĐT chưa có tài khoản; đổi secret mật khẩu sau đó không đổi mật khẩu đã tạo.
- Workflow ghi đè `.env` trên server mỗi lần deploy: SMTP phải đặt bằng các secret `STAGING_SMTP_*`, sửa tay trên server sẽ mất. Thiếu `STAGING_SMTP_HOST` thì lần chạy workflow có cảnh báo, Admin tạo tài khoản vẫn được nhưng không ai nhận mật khẩu tạm.

## 4. Deploy

- Bằng tay: **Actions → Deploy staging → Run workflow** (chọn nhánh `dev`).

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
