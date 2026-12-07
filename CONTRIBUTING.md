# Quy trình làm việc

Hai nhánh dài hạn:

| Nhánh  | Vai trò                                                | Ai được merge vào                                       |
| ------ | ------------------------------------------------------ | ------------------------------------------------------- |
| `dev`  | Nhánh tích hợp hằng ngày; mỗi lần merge tự lên staging | PR từ nhánh tính năng, sau khi CI xanh và 1 người duyệt |
| `main` | Code đã phát hành, luôn chạy được trên production      | Chỉ PR phát hành `dev` → `main` và PR `hotfix/*`        |

Nhánh tính năng sống ngắn (vài ngày), luôn tạo từ `dev`.

## Làm một việc

1. `git switch dev && git pull`, rồi tạo nhánh theo việc: `feat/kho-phieu-nhap`, `fix/otp-het-han`, `chore/nang-cap-expo`.
2. Commit theo [Conventional Commits](https://www.conventionalcommits.org/), scope là tên module:
   `feat(kho): thêm phiếu nhập nhiều dòng`, `fix(auth): khóa tạm sau 5 lần sai`. Hook `commit-msg` kiểm tra; hook `pre-commit` tự lint và format phần file đã sửa.
3. Đổi DB: trong `apps/backend` chạy `migrate create -ext sql -dir migrations -tz UTC <ten>`, viết tệp `.up.sql` → commit. Không sửa migration đã merge, không thêm migration Prisma (bản NestJS đóng băng, [ADR 0007](docs/adr/0007-backend-go.md)).
4. Đổi API: sửa `apps/backend/api/openapi.yaml` → `go generate ./...` trong `apps/backend` → viết handler/service → `pnpm api:gen` → commit cả code sinh và `packages/api-client`.
5. Mở pull request **vào `dev`** theo template. Cần CI xanh và 1 người duyệt; merge kiểu **squash**, nhánh tự xóa.

## Phát hành (dev → main)

1. QA kiểm tra trên staging.
2. Mở PR `dev` → `main`, tiêu đề `release: vX.Y.Z`, mô tả liệt kê thay đổi chính.
3. Merge kiểu **merge commit** (không squash, để `dev` và `main` giữ cùng lịch sử, lần sau không bị conflict).
4. Tạo tag `vX.Y.Z` trên `main` để triển khai production.

## Sửa gấp trên production (hotfix)

1. Tạo `hotfix/<mo-ta>` từ `main`, sửa kèm test tái hiện lỗi.
2. PR vào `main` (squash), tạo tag phát hành.
3. Merge `main` ngược vào `dev` ngay sau đó để `dev` có bản sửa.

Quy ước chi tiết (đặt tên, backend, mobile, web, test, review): [docs/conventions.md](docs/conventions.md).

## Cài đặt GitHub cho repo (admin làm một lần)

Bảo vệ nhánh cho repo private cần org dùng gói GitHub Team trở lên.

- Settings → Branches, rule cho `main`:
  - Require a pull request before merging: 1 approval, dismiss stale approvals. Không bật "Require review from Code Owners" (repo chưa có file CODEOWNERS).
  - Require status checks: `Lint, typecheck, test, build` và `Secret scan`, bật "Require branches to be up to date".
  - Require conversation resolution.
  - Không bật "Require linear history" (PR phát hành `dev` → `main` dùng merge commit).
  - Không cho force push, không cho xóa nhánh.
- Rule cho `dev`: giống `main`, có thể bỏ "Require branches to be up to date" cho nhanh.
- Settings → General: bật Squash merge và Merge commit, tắt Rebase merge; bật "Automatically delete head branches".
- Settings → Code security: bật Dependabot alerts, secret scanning, push protection.
- Muốn GitHub tự gợi ý người duyệt theo thư mục: tạo team trong organization (có quyền Write vào repo), rồi thêm lại `.github/CODEOWNERS` trỏ tới các team đó.
