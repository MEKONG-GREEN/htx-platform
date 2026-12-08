-- G8-15 (Diệu chọn 08/12/2026): "Ghi đã thu" cho hợp đồng bán để báo cáo bán hàng có Đã thu, Khách còn nợ (FN-30 B6).
-- Khoản thu không sửa, không xóa; hợp đồng hủy thì khoản đã thu giữ lịch sử, ra khỏi công nợ (như FN-13 BR-03).
CREATE TABLE "contract_payment" (
    "id" UUID NOT NULL,
    "htx_id" UUID NOT NULL,
    "contract_id" UUID NOT NULL,
    "amount" BIGINT NOT NULL,
    "paid_on" DATE NOT NULL,
    "created_by" UUID NOT NULL,
    "created_at" TIMESTAMPTZ(3) NOT NULL,

    CONSTRAINT "contract_payment_pkey" PRIMARY KEY ("id"),
    CONSTRAINT "contract_payment_amount_check" CHECK ("amount" > 0),
    CONSTRAINT "contract_payment_htx_id_fkey" FOREIGN KEY ("htx_id") REFERENCES "htx"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "contract_payment_contract_id_fkey" FOREIGN KEY ("contract_id") REFERENCES "sales_contract"("id") ON DELETE RESTRICT ON UPDATE CASCADE,
    CONSTRAINT "contract_payment_created_by_fkey" FOREIGN KEY ("created_by") REFERENCES "user"("id") ON DELETE RESTRICT ON UPDATE CASCADE
);
CREATE INDEX "contract_payment_htx_id_contract_id_idx" ON "contract_payment"("htx_id", "contract_id");
