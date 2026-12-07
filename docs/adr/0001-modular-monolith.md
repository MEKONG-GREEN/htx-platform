# 0001. Modular monolith TypeScript

- Trạng thái: Bị thay một phần bởi [0007](0007-backend-go.md) (ngôn ngữ backend, hàng đợi)
- Ngày: 05/12/2026

## Bối cảnh

Team nhỏ, cần ra MVP nhanh cho 10 module nghiệp vụ dùng chung dữ liệu (kế hoạch, nhật ký, kho, bán hàng…). Microservice sẽ tốn công vận hành và khó giữ dữ liệu nhất quán.

## Quyết định

- Một API NestJS, chia module theo nghiệp vụ; module chỉ gọi nhau qua service được export, không import repository của nhau.
- TypeScript cho cả API, web, mobile để dùng chung schema (Zod) và kiểu dữ liệu.
- Một PostgreSQL (thêm PostGIS cho thửa đất), một Redis cho hàng đợi job.

## Hệ quả

- Triển khai và debug đơn giản; transaction xuyên module dễ.
- Ranh giới module do ESLint và review giữ; khi một module cần tách riêng (tải lớn, team riêng) thì tách theo ranh giới sẵn có.
