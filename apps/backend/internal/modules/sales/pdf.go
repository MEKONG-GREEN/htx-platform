package sales

import (
	"bytes"
	_ "embed"
	"fmt"

	"github.com/go-pdf/fpdf"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/vnfmt"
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
// sellerPNG, buyerPNG là ảnh chữ ký đọc từ kho tệp (G6-24); thiếu ảnh thì khung để trống, vẫn in tên người ký.
func contractPDF(htx api.HtxProfile, c api.Contract, sellerPNG, buyerPNG []byte) ([]byte, error) {
	price, err := moneyInt(c.Price)
	if err != nil {
		return nil, fmt.Errorf("sales: giá hợp đồng: %w", err)
	}
	amount, err := moneyInt(c.Amount)
	if err != nil {
		return nil, fmt.Errorf("sales: thành tiền hợp đồng: %w", err)
	}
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
	row("Giá", vnfmt.Int(price)+" "+c.PriceUnit)
	row("Thành tiền", vnfmt.VND(amount))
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
	sigBox(f, left, y, boxW, boxH, "BÊN BÁN", "sig-seller", sellerPNG, c.SellerSignerName, c.SellerSignedAt != nil)
	sigBox(f, right, y, boxW, boxH, "BÊN MUA", "sig-buyer", buyerPNG, c.BuyerSignerName, c.BuyerSignedAt != nil)
	if err := f.Error(); err != nil {
		return nil, fmt.Errorf("sales: dựng PDF: %w", err)
	}
	var buf bytes.Buffer
	if err := f.Output(&buf); err != nil {
		return nil, fmt.Errorf("sales: xuất PDF: %w", err)
	}
	return buf.Bytes(), nil
}

// sigBox vẽ khung chữ ký: ảnh PNG chữ ký (giữ tỉ lệ, canh giữa khung) và tên người ký.
func sigBox(f *fpdf.Fpdf, x, y, w, h float64, title, imgName string, png []byte, name *string, signed bool) {
	f.SetXY(x, y)
	f.SetFont(pdfFont, "B", 10.5)
	f.CellFormat(w, 6, title, "", 2, "C", false, 0, "")
	top := y + 7
	f.SetDrawColor(200, 200, 200)
	f.SetLineWidth(0.2)
	f.Rect(x, top, w, h, "D")
	if signed && len(png) > 0 {
		opt := fpdf.ImageOptions{ImageType: "PNG"}
		info := f.RegisterImageOptionsReader(imgName, opt, bytes.NewReader(png))
		if f.Ok() && info != nil && info.Width() > 0 && info.Height() > 0 {
			pad := 2.0
			bw, bh := w-2*pad, h-2*pad
			iw, ih := bw, bw*info.Height()/info.Width()
			if ih > bh {
				ih, iw = bh, bh*info.Width()/info.Height()
			}
			f.ImageOptions(imgName, x+(w-iw)/2, top+(h-ih)/2, iw, ih, false, opt, 0, "")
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
