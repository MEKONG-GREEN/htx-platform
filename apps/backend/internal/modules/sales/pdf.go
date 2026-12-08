package sales

import (
	"bytes"
	_ "embed"
	"fmt"

	"github.com/go-pdf/fpdf"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Phông Be Vietnam Pro (SIL Open Font License 1.1, fonts/OFL.txt) để in đủ dấu tiếng Việt trong bản hợp đồng PDF (G6-21).
var (
	//go:embed fonts/BeVietnamPro-Regular.ttf
	fontRegular []byte
	//go:embed fonts/BeVietnamPro-Bold.ttf
	fontBold []byte
)

const pdfFont = "bevietnampro"

// contractPDF dựng bản hợp đồng có chữ ký hai bên (FN-21 B5: "bản có chữ ký gửi email hai bên").
func contractPDF(htx api.HtxProfile, c api.Contract, buyerSig api.Signature) ([]byte, error) {
	f := fpdf.New("P", "mm", "A4", "")
	f.AddUTF8FontFromBytes(pdfFont, "", fontRegular)
	f.AddUTF8FontFromBytes(pdfFont, "B", fontBold)
	f.SetTitle("Hợp đồng "+c.Code, true)
	if c.SellerSignedAt != nil {
		f.SetCreationDate(*c.SellerSignedAt)
		f.SetModificationDate(*c.SellerSignedAt)
	}
	f.SetMargins(18, 18, 18)
	f.SetAutoPageBreak(true, 18)
	f.AddPage()

	f.SetFont(pdfFont, "B", 15)
	f.CellFormat(0, 9, "HỢP ĐỒNG MUA BÁN", "", 1, "C", false, 0, "")
	f.SetFont(pdfFont, "", 11)
	f.CellFormat(0, 6, "Số "+c.Code, "", 1, "C", false, 0, "")
	f.Ln(4)

	row := func(label, value string) {
		f.SetFont(pdfFont, "B", 10.5)
		f.CellFormat(48, 6, label, "", 0, "L", false, 0, "")
		f.SetFont(pdfFont, "", 10.5)
		f.MultiCell(0, 6, value, "", "L", false)
	}
	seller := htx.Name
	if htx.RegistrationNo != "" {
		seller += " · ĐKKD " + htx.RegistrationNo
	}
	row("Bên bán", seller)
	if htx.Address != "" {
		row("Địa chỉ", htx.Address)
	}
	buyer := c.BuyerName
	if c.BuyerContact != nil {
		buyer += " · " + *c.BuyerContact
	}
	row("Bên mua", buyer)
	if c.DistributorName != nil {
		row("Đơn vị phân phối", *c.DistributorName)
	}
	row("Hàng hóa", c.ProductName)
	row("Số lượng", vnQty(c.Qty)+" "+c.Unit)
	row("Giá", vnMoney(mustInt(c.Price))+" "+c.PriceUnit)
	row("Thành tiền", vnMoney(mustInt(c.Amount))+" đ")
	row("Thời gian giao", vnDate(c.DeliverFrom.Time)+" → "+vnDate(c.DeliverTo.Time))
	if c.EffectiveOn != nil {
		row("Hiệu lực từ", vnDate(c.EffectiveOn.Time))
	}
	f.Ln(3)
	f.SetFont(pdfFont, "", 10)
	f.MultiCell(0, 5.5, "Hai bên đã đọc và đồng ý các điều khoản giao hàng, chất lượng và thanh toán của hợp đồng. "+
		"Hợp đồng có hiệu lực khi được ký đủ hai bên.", "", "L", false)
	f.Ln(6)

	const boxW, boxH = 80.0, 40.0
	y := f.GetY()
	left, right := 18.0, 18.0+boxW+14
	sigBox(f, left, y, boxW, boxH, "BÊN BÁN", c.SellerSignature, c.SellerSignerName, c.SellerSignedAt != nil)
	sigBox(f, right, y, boxW, boxH, "BÊN MUA", &buyerSig, c.BuyerSignerName, c.BuyerSignedAt != nil)
	if err := f.Error(); err != nil {
		return nil, fmt.Errorf("sales: dựng PDF: %w", err)
	}
	var buf bytes.Buffer
	if err := f.Output(&buf); err != nil {
		return nil, fmt.Errorf("sales: xuất PDF: %w", err)
	}
	return buf.Bytes(), nil
}

// sigBox vẽ khung chữ ký: nét vẽ tay (tọa độ 0..1 trong khung) và tên người ký.
func sigBox(f *fpdf.Fpdf, x, y, w, h float64, title string, sig *api.Signature, name *string, signed bool) {
	f.SetXY(x, y)
	f.SetFont(pdfFont, "B", 10.5)
	f.CellFormat(w, 6, title, "", 2, "C", false, 0, "")
	top := y + 7
	f.SetDrawColor(200, 200, 200)
	f.SetLineWidth(0.2)
	f.Rect(x, top, w, h, "D")
	if signed && sig != nil {
		f.SetDrawColor(20, 40, 90)
		f.SetLineWidth(0.5)
		f.SetLineCapStyle("round")
		pad := 2.0
		for _, st := range sig.Strokes {
			for i := 1; i < len(st); i++ {
				f.Line(x+pad+st[i-1][0]*(w-2*pad), top+pad+st[i-1][1]*(h-2*pad), x+pad+st[i][0]*(w-2*pad), top+pad+st[i][1]*(h-2*pad))
			}
		}
	}
	f.SetXY(x, top+h+1)
	f.SetFont(pdfFont, "", 10)
	label := "Chưa ký"
	if signed && name != nil {
		label = *name
	}
	f.CellFormat(w, 6, label, "", 0, "C", false, 0, "")
}
