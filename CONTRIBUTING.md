# Quy trình làm việc

Trunk-based: `main` luôn chạy được, nhánh tính năng sống ngắn (vài ngày).

1. `git switch main && git pull`, rồi tạo nhánh theo việc: `feat/kho-phieu-nhap`, `fix/otp-het-han`, `chore/nang-cap-expo`.
2. Commit theo [Conventional Commits](https://www.conventionalcommits.org/), scope là tên module:
   `feat(kho): thêm phiếu nhập nhiều dòng`, `fix(auth): khóa tạm sau 5 lần sai`. Hook `commit-msg` kiểm tra; hook `pre-commit` tự lint và format phần file đã sửa.
3. Đổi DB: sửa `packages/db/prisma/schema.prisma` → `pnpm db:migrate --name <ten>` → commit cả thư mục migration. Không sửa migration đã merge.
4. Đổi API: sửa schema trong `packages/shared` → controller → `pnpm api:gen` → commit `packages/api-client`.
5. Mở pull request theo template. Cần CI xanh và 1 người duyệt (CODEOWNERS); merge kiểu squash, nhánh tự xóa.

Quy ước chi tiết (đặt tên, backend, mobile, web, test, review): [docs/conventions.md](docs/conventions.md).

## Cài đặt GitHub cho repo (admin làm một lần)

- Branch protection cho `main`: bắt buộc pull request, 1 approval, review từ CODEOWNERS, status check `Lint, typecheck, test, build` và `Secret scan` xanh, không cho force push.
- Settings → General: chỉ bật Squash merge, bật "Automatically delete head branches".
- Settings → Code security: bật Dependabot alerts, secret scanning, push protection.
- Tạo các team `backend`, `mobile`, `web`, `leads` trong organization (CODEOWNERS dùng các team này).
