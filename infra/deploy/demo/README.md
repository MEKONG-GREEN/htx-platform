# Triển khai máy demo

Chạy toàn bộ HTX Platform trên một máy Linux có Docker, sau reverse proxy có sẵn của máy (nginx giữ TLS). Đây là cách triển khai đang dùng cho https://demo-htx.mekonggreen.vn (máy dùng chung nginx với dự án khác). Bộ `infra/deploy` + workflow deploy-staging (docs/deploy-staging.md) dành cho VPS riêng, nơi Caddy được chiếm 80/443.

```
Internet → nginx của máy (TLS) → 127.0.0.1:${HTTP_PORT} → caddy ─┬─ /v1/*, /health, /docs → api:4000 → postgres
                                                                └─ còn lại              → web:3000
                                                       worker → redis
```

| Tệp                  | Việc                                                                                  |
| -------------------- | ------------------------------------------------------------------------------------- |
| `docker-compose.yml` | postgres, redis, migrate, api, worker, web, caddy; `seed`, `bootstrap-admin` chạy tay |
| `Caddyfile`          | Định tuyến trong máy; chỉ HTTP                                                        |
| `.env.example`       | Biến cấu hình; `gen-secrets.sh` chép thành `.env` và sinh bí mật                      |
| `gen-secrets.sh`     | Sinh mật khẩu Postgres, `API_JWT_SECRET`, `SEED_PASSWORD` (chạy lại an toàn)          |

Cần: Docker Engine và Docker Compose v2.20 trở lên, khoảng 4 GB RAM trống lúc build, `openssl` không bắt buộc.

## Lần đầu

Các lệnh dưới chạy trên máy chủ, tại gốc repo.

1. Lấy code theo tag (tạo tag trên `dev` trước khi deploy, để biết máy đang chạy bản nào):

   ```bash
   git clone --branch <tag> https://github.com/MEKONG-GREEN/htx-platform.git /opt/stacks/htx-platform
   cd /opt/stacks/htx-platform
   ```

2. Sinh cấu hình và bí mật, rồi sửa `PUBLIC_URL`, `HTTP_PORT` trong `infra/deploy/demo/.env` nếu khác mặc định:

   ```bash
   sh infra/deploy/demo/gen-secrets.sh
   ```

3. Build và chạy. Lần đầu build mất vài phút. `migrate` chạy migration rồi dừng; `api` chỉ bật khi migration thành công:

   ```bash
   docker compose -f infra/deploy/demo/docker-compose.yml up -d --build --wait
   ```

4. Dữ liệu mẫu (4 tài khoản, 2 HTX; mật khẩu là `SEED_PASSWORD` trong `.env`):

   ```bash
   docker compose -f infra/deploy/demo/docker-compose.yml run --rm seed
   ```

   Admin nền tảng thật (không dùng mật khẩu chung của dữ liệu mẫu): đặt `BOOTSTRAP_ADMIN_PHONE`, `BOOTSTRAP_ADMIN_PASSWORD` trong `.env` rồi chạy:

   ```bash
   docker compose -f infra/deploy/demo/docker-compose.yml run --rm bootstrap-admin
   ```

5. Kiểm tra trên máy chủ rồi qua tên miền:

   ```bash
   curl -s http://127.0.0.1:9086/health
   curl -s https://<tên miền>/health
   ```

   Cả hai trả `{"status":"ok","db":true}`. Mở `https://<tên miền>/admin` và đăng nhập bằng tài khoản mẫu.

Swagger tắt mặc định; đặt `API_ENABLE_DOCS=true` trong `.env` rồi chạy lại `up` để mở `/docs`.

App mobile trỏ `EXPO_PUBLIC_API_URL=https://<tên miền>` (API nằm dưới `/v1`).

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

```bash
git fetch --tags && git checkout <tag mới>
sh infra/deploy/demo/gen-secrets.sh          # bổ sung biến mới nếu .env.example đổi
docker compose -f infra/deploy/demo/docker-compose.yml up -d --build --wait
```

Migration chạy tự động trước khi api mới bật. Migration là forward-only: quay lại tag cũ không hoàn tác được thay đổi DB, nên sao lưu trước khi cập nhật bản có migration.

## Vận hành

| Việc                   | Lệnh (thêm `-f infra/deploy/demo/docker-compose.yml` sau `docker compose`)                |
| ---------------------- | ----------------------------------------------------------------------------------------- |
| Trạng thái             | `docker compose ps`                                                                       |
| Log                    | `docker compose logs -f --tail=200 api web worker`                                        |
| Sao lưu DB             | `docker compose exec -T postgres pg_dump -U htx -Fc htx > htx-$(date +%F).dump`           |
| Khôi phục DB           | `docker compose exec -T postgres pg_restore -U htx -d htx --clean --if-exists < tệp.dump` |
| Dừng                   | `docker compose down` (giữ dữ liệu)                                                       |
| Xóa sạch kể cả dữ liệu | `docker compose down -v --rmi local`                                                      |

`.env` chứa bí mật: quyền 600, không commit, không gửi qua chat. Đổi `POSTGRES_PASSWORD` sau khi DB đã tạo thì phải đổi cả mật khẩu vai `htx` trong Postgres.
