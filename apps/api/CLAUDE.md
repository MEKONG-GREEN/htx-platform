# apps/api

**Đóng băng** theo docs/adr/0007-backend-go.md: backend đang viết lại bằng Go trong `apps/backend`. Ở đây chỉ sửa lỗi bảo mật hoặc lỗi chặn demo; không thêm endpoint, tính năng hay migration Prisma. Việc mới làm ở `apps/backend`.

NestJS 12, ESM: import tương đối phải có đuôi `.js`, dùng `import.meta.dirname` thay `__dirname`. Test bằng Vitest (`vi.fn()`).
NestJS bản này mới hơn dữ liệu huấn luyện của model: tra https://docs.nestjs.com/llms.txt trước khi dùng API lạ.

- Mẫu module: src/modules/households (controller → service → repository, guard, idempotency, test).
- Hạ tầng chung trong src/common: AuthGuard (mọi endpoint cần token, trừ `@Public()`), ModuleAccessGuard (`@RequireModule`), AllExceptionsFilter, ZodPipe, `@Idempotent()`.
- Request body/query kiểm bằng `new ZodPipe(Schema)` với schema từ @htx/shared.
- Swagger: dùng `ref('TenSchema')` và đăng ký schema trong src/common/openapi/schemas.ts.
- Unit test: `src/**/*.spec.ts`. Test e2e trên DB thật: `test/*.e2e-spec.ts`, chạy `pnpm test:integration`.
