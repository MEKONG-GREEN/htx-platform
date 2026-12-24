# Triển khai máy demo

Chạy toàn bộ HTX Platform trên một máy Linux có Docker, sau reverse proxy có sẵn của máy (nginx giữ TLS). Đây là cách triển khai đang dùng cho https://demo-htx.mekonggreen.vn (máy dùng chung nginx với dự án khác). Bộ `infra/deploy` + workflow deploy-staging (docs/deploy-staging.md) dành cho VPS riêng, nơi Caddy được chiếm 80/443.

```
Internet → nginx của máy (TLS) → 127.0.0.1:${HTTP_PORT} → caddy ─┬─ /v1/*, /health  → api:4000 → postgres, minio
                                                                ├─ /htx-photos/*  → minio:9000 (link ký sẵn)
                                                                └─ còn lại         → web:3000
```

| Tệp                  | Việc                                                             |
| -------------------- | ---------------------------------------------------------------- |
| `docker-compose.yml` | postgres, migrate, minio, api (image backend Go), web, caddy     |
| `Caddyfile`          | Định tuyến trong máy; chỉ HTTP                                   |
| `.env.example`       | Biến cấu hình; `gen-secrets.sh` chép thành `.env` và sinh bí mật |
| `gen-secrets.sh`     | Sinh mật khẩu Postgres, khóa ký token, khóa kho ảnh              |
| `smtp-config.sh`     | Kiểm tra, cấu hình và gửi thử SMTP (email mật khẩu tạm, OTP)     |

Cần: Docker Engine và Docker Compose v2.20 trở lên, khoảng 4 GB RAM trống lúc build, `openssl` không bắt buộc.

## Lần đầu

Các lệnh dưới chạy trên máy chủ, tại gốc repo.

1. Lấy code theo tag (tạo tag trên `dev` trước khi deploy, để biết máy đang chạy bản nào):

   ```bash
   git clone --branch <tag> https://github.com/MEKONG-GREEN/htx-platform.git /opt/stacks/htx-platform
   cd /opt/stacks/htx-platform
   ```

2. Sinh cấu hình và bí mật, rồi điền `BOOTSTRAP_ADMIN_PHONE` (SĐT của admin đầu tiên) và sửa `PUBLIC_URL`, `HTTP_PORT` trong `infra/deploy/demo/.env` nếu khác mặc định. Mật khẩu admin (`BOOTSTRAP_ADMIN_PASSWORD`) và mật khẩu chung của tài khoản mẫu (`SEED_PASSWORD`) do script sinh, đọc trong tệp `.env` đó:

   ```bash
   sh infra/deploy/demo/gen-secrets.sh
   ```

3. Build và chạy. Lần đầu build mất vài phút. `migrate` chạy migration rồi dừng; `seed` tạo admin đầu tiên và dữ liệu mẫu rồi dừng; `api` chỉ bật khi hai bước này thành công:

   ```bash
   docker compose -f infra/deploy/demo/docker-compose.yml up -d --build --wait
   ```

4. Kiểm tra trên máy chủ rồi qua tên miền:

   ```bash
   curl -s http://127.0.0.1:9086/health
   curl -s https://<tên miền>/health
   ```

   Cả hai trả `{"db":true,"status":"ok"}`. Mở `https://<tên miền>/admin`, đăng nhập bằng SĐT admin hoặc tài khoản mẫu (0907555123 Quản lý HTX Cây Trôm, 0939117871 Quản lý HTX Tân Phú, 0916404515 Cán bộ HTX) với `SEED_PASSWORD`.

   Admin đầu tiên chỉ được tạo khi SĐT chưa có tài khoản; sửa `BOOTSTRAP_ADMIN_PASSWORD` sau đó không đổi mật khẩu đã tạo. Không muốn dữ liệu mẫu thì đặt `SEED_DEMO=false` trước lần `up` đầu.

App mobile trỏ `EXPO_PUBLIC_API_URL=https://<tên miền>` (API nằm dưới `/v1`).

## Gửi email (SMTP)

Email mang mật khẩu tạm khi Admin tạo hoặc đặt lại tài khoản (công tắc "Gửi OTP và email kích hoạt" đang Bật), OTP quên mật khẩu và link ký hợp đồng. Thiếu SMTP thì API vẫn chạy nhưng không gửi được email nào; log api lúc khởi động có dòng `chưa cấu hình SMTP_HOST`.

```bash
bash infra/deploy/demo/smtp-config.sh                       # kiểm tra; thiếu thì hỏi để cấu hình, gửi thử, lưu, bật lại api
bash infra/deploy/demo/smtp-config.sh --check               # chỉ kiểm tra (mã thoát 1 khi chưa dùng được)
bash infra/deploy/demo/smtp-config.sh --test ban@ten-mien   # gửi email thử bằng cấu hình đang có
```

Script không in mật khẩu SMTP, sao lưu `.env` trước khi sửa và chỉ bật lại dịch vụ `api`. Dùng cổng 587 (STARTTLS); cổng 465 chưa được API hỗ trợ. Không đặt `SMTP_HOST=localhost`: api chạy trong container. Tên miền trong `SMTP_FROM` cần SPF, DKIM, DMARC theo hướng dẫn của nhà cung cấp email để thư không vào mục thư rác.

## Thời tiết (Open-Meteo)

Máy demo dùng Open-Meteo.com gói miễn phí (`WEATHER_PROVIDER=openmeteo`): chỉ cho mục đích phi thương mại, dưới 10.000 lượt/ngày. Image chạy `APP_ENV=production` vốn chặn gói này; `docker-compose.yml` của máy demo mở riêng bằng `WEATHER_ALLOW_NONCOMMERCIAL=true`. Không chép biến này sang production thật: khi bắt đầu dùng thương mại phải mua gói trả phí hoặc đổi nguồn (G3-06).

Container `api` cần ra được `api.open-meteo.com` và `archive-api.open-meteo.com` (cổng 443), và HTX phải có vị trí trụ sở. Muốn tắt thì đặt `WEATHER_PROVIDER=` (để trống) trong `.env` rồi bật lại `api`.

## Kho ảnh (MinIO)

Ảnh nhật ký, ảnh việc, ảnh cân, ảnh hóa đơn và chữ ký hợp đồng nằm trong volume `minio-data`, bucket `htx-photos` (tự tạo lúc bật, riêng tư). App và trình duyệt tải ảnh qua `https://<tên miền>/htx-photos/...` bằng link ký sẵn có hạn của API; MinIO không mở cổng và tắt trang quản trị. `Host` nằm trong chữ ký nên nginx phải giữ nguyên `Host` như cấu hình dưới, không thì mọi link trả 403 `SignatureDoesNotMatch`.

Nhà phát hành MinIO chỉ còn cấp mã nguồn, không còn image dựng sẵn và không còn bảo trì bản cộng đồng. `infra/docker/minio.Dockerfile` build từ mã nguồn, cố định theo commit; lần build đầu tốn thêm vài phút.

Kiểm tra: lệnh dưới phải trả `403` (có kho, chặn người không có link). `404` là đường dẫn chưa tới MinIO.

```bash
curl -s -o /dev/null -w '%{http_code}\n' https://<tên miền>/htx-photos/kiem-tra
```

## Reverse proxy của máy (nginx)

Site của tên miền chuyển mọi đường dẫn vào Caddy và giữ nguyên `Host`. Next.js từ chối Server Action (đăng nhập web) khi `Origin` không khớp `Host`/`X-Forwarded-Host`.

```nginx
location / {
    proxy_pass http://127.0.0.1:9086;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Real-IP $remote_addr;
    client_max_body_size 20m;
}
```

## Cập nhật bản mới

Cách nhanh: script `deploy.sh` làm từng bước, hỏi trước mỗi bước (sao lưu DB và ảnh, lấy code, bổ sung `.env`, build và chạy, kiểm tra `/health` và kho ảnh); lỗi thì in log và lệnh quay lại bản cũ. Mặc định lên bản mới nhất của `dev`; truyền tag hoặc commit làm tham số thứ hai:

```bash
bash infra/deploy/demo/deploy.sh /opt/stacks/htx-platform origin/dev
```

Hoặc làm tay:

```bash
git fetch --tags && git checkout <tag mới>
sh infra/deploy/demo/gen-secrets.sh          # bổ sung biến mới nếu .env.example đổi
docker compose -f infra/deploy/demo/docker-compose.yml up -d --build --wait
docker compose -f infra/deploy/demo/docker-compose.yml up -d --no-deps --force-recreate caddy   # nạp Caddyfile mới
```

Migration chạy tự động trước khi api mới bật. Máy từng chạy bản NestJS (DB tạo bằng Prisma, chỉ có dữ liệu mẫu) thì xóa dữ liệu một lần trước khi lên bản Go: `docker compose -f infra/deploy/demo/docker-compose.yml down -v`. Migration là forward-only: quay lại tag cũ không hoàn tác được thay đổi DB, nên sao lưu trước khi cập nhật bản có migration.

## Vận hành

| Việc                   | Lệnh (thêm `-f infra/deploy/demo/docker-compose.yml` sau `docker compose`)                |
| ---------------------- | ----------------------------------------------------------------------------------------- |
| Trạng thái             | `docker compose ps`                                                                       |
| Log                    | `docker compose logs -f --tail=200 api web`                                               |
| Sao lưu DB             | `docker compose exec -T postgres pg_dump -U htx -Fc htx > htx-$(date +%F).dump`           |
| Khôi phục DB           | `docker compose exec -T postgres pg_restore -U htx -d htx --clean --if-exists < tệp.dump` |
| Dừng                   | `docker compose down` (giữ dữ liệu)                                                       |
| Xóa sạch kể cả dữ liệu | `docker compose down -v --rmi local`                                                      |

Sao lưu, khôi phục ảnh (khôi phục khi đã dừng `minio`):

```bash
docker run --rm -v htx-platform-demo_minio-data:/data:ro caddy:2.10-alpine tar -C /data -cf - . > htx-photos-$(date +%F).tar
```

```bash
docker run --rm -i -v htx-platform-demo_minio-data:/data caddy:2.10-alpine tar -C /data -xf - < htx-photos.tar
```

`.env` chứa bí mật: quyền 600, không commit, không gửi qua chat. Đổi `POSTGRES_PASSWORD` sau khi DB đã tạo thì phải đổi cả mật khẩu vai `htx` trong Postgres.
