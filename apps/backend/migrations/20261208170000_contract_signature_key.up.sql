-- G6-24 (Diệu chốt 08/12/2026): ảnh chữ ký hợp đồng lưu ở kho MinIO, bảng hợp đồng chỉ giữ khóa tệp ảnh.
-- Thay hai cột nét ký JSONB của 20261208160000 (chưa phát hành) bằng khóa tệp PNG trên kho.
ALTER TABLE "sales_contract"
    ADD COLUMN "seller_signature_key" TEXT,
    ADD COLUMN "buyer_signature_key" TEXT,
    DROP COLUMN "seller_signature",
    DROP COLUMN "buyer_signature";
