# apps/web

Next.js 16 App Router + Tailwind v4 (theme lấy từ @htx/ui-tokens/tailwind.css).

- Mặc định Server Components; chỉ `'use client'` khi cần tương tác.
- Gọi API từ phía server (Server Component, Server Action) qua @htx/api-client và src/lib/api.ts; token nằm trong cookie httpOnly, không đưa token ra trình duyệt.
- Dùng class Tailwind theo token (`bg-primary`, `text-text-muted`…), không viết mã màu.
- Trang /t/[code] công khai: không dùng cookie, chỉ hiện dữ liệu đã công khai của lô.
