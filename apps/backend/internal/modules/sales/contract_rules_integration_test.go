//go:build integration

// Test e2e bổ sung FN-21 (BRD v1.8): kiểm form hợp đồng, hợp đồng rơm cuộn, chuyển trạng thái không hợp lệ, gửi lại
// link, trang bên mua (OTP, ký, xác nhận hủy) và cách ly dữ liệu giữa các HTX.
package sales_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// Ngoại lệ form TaoDonBan: mỗi ô sai trả đúng câu báo lỗi, không lưu hợp đồng nào.
func TestContractValidationRules(t *testing.T) {
	e := setup(t)
	strawInput := func() api.ContractInput { return e.contractInput("10", api.ContractProductStraw) }
	cases := []struct {
		name  string
		input func() api.ContractInput
		field string
		want  string
	}{
		{"tên đơn vị mua quá dài", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.BuyerName = strings.Repeat("a", 201)
			return in
		}, "buyerName", "Tên đơn vị mua tối đa 200 ký tự"},
		{"người liên hệ quá dài", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.BuyerContact = ptr(strings.Repeat("b", 101))
			return in
		}, "buyerContact", "Người liên hệ tối đa 100 ký tự"},
		{"đơn vị phân phối quá dài", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.DistributorName = ptr(strings.Repeat("c", 201))
			return in
		}, "distributorName", "Tên đơn vị phân phối tối đa 200 ký tự"},
		{"email sai định dạng", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.BuyerEmail = "khong-phai-email"
			return in
		}, "buyerEmail", "Email không đúng định dạng"},
		{"thiếu id", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.Id = uuid.Nil
			return in
		}, "id", "Thiếu id hợp đồng"},
		{"kế hoạch không có", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.PlanId = uuid.Must(uuid.NewV7())
			return in
		}, "planId", "Chọn sản phẩm từ kế hoạch"},
		{"số lượng không phải số", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.Qty = "mười"
			return in
		}, "qty", "Nhập số lượng"},
		{"rơm cuộn số lẻ", func() api.ContractInput {
			in := strawInput()
			in.Qty = "1.5"
			return in
		}, "qty", "Số cuộn là số nguyên"},
		{"giá bằng 0", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.Price = "0"
			return in
		}, "price", "Nhập giá"},
		{"thiếu thời gian giao", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.DeliverFrom, in.DeliverTo = d("0001-01-01"), d("0001-01-01")
			return in
		}, "deliverFrom", "Chọn thời gian giao"},
		{"ngày giao cuối trước ngày đầu", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.DeliverFrom, in.DeliverTo = d("2027-03-15"), d("2027-03-01")
			return in
		}, "deliverTo", "Ngày giao cuối phải từ ngày giao đầu trở đi"},
		{"thành tiền quá lớn", func() api.ContractInput {
			in := e.contractInput("60", api.ContractProductMain)
			in.Price = "999999999999999"
			return in
		}, "qty", "Thành tiền quá lớn"},
		{"đơn vị mua chọn từ danh bạ không có", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.BuyerName, in.BuyerPartnerId = "", ptr(uuid.Must(uuid.NewV7()))
			return in
		}, "buyerName", "Chưa nhập tên đơn vị mua"},
		{"đơn vị phân phối chọn từ danh bạ không có", func() api.ContractInput {
			in := e.contractInput("10", api.ContractProductMain)
			in.DistributorName, in.DistributorPartnerId = nil, ptr(uuid.Must(uuid.NewV7()))
			return in
		}, "distributorName", "Không tìm thấy đơn vị phân phối"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			errs := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, c.input()))
			if errs[c.field] != c.want {
				t.Errorf("ô %s: %q, muốn %q (%v)", c.field, errs[c.field], c.want, errs)
			}
		})
	}
	if n := e.count(`SELECT count(*) FROM sales_contract WHERE htx_id = $1`, htxA); n != 0 {
		t.Fatalf("form sai vẫn lưu %d hợp đồng", n)
	}

	// Danh bạ chỉ có đơn vị mua hoặc đơn vị phân phối.
	e.invalid(get("/v1/sales/partners?kind=supplier", e.sA, htxA))
}

// G6-10: hợp đồng rơm cuộn theo dự báo, đơn vị cuộn, giá đ/cuộn; gửi trùng id là xung đột; đơn vị phân phối vào danh bạ.
func TestStrawContract(t *testing.T) {
	e := setup(t)
	in := e.contractInput("100", api.ContractProductStraw)
	in.Price = "50000"
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, in), http.StatusCreated, &c)
	if c.Product != api.ContractProductStraw || c.Unit != "cuộn" || c.PriceUnit != "đ/cuộn" || c.Amount != "5000000" ||
		c.ProductName != "Rơm cuộn OM18" || c.Qty != "100" {
		t.Fatalf("hợp đồng rơm: %+v", c)
	}
	// Còn 2.900 cuộn: sản phẩm chính không bị trừ.
	var opts api.ContractProductOptionList
	e.ok(get("/v1/sales/product-options", e.sA, htxA), http.StatusOK, &opts)
	if opts.Items[0].Available != "60" || opts.Items[1].Contracted != "100" || opts.Items[1].Available != "2900" {
		t.Errorf("còn bán sau hợp đồng rơm: %+v", opts.Items)
	}
	// Bỏ hợp đồng đang sửa khỏi phần đã bán: sửa giữ nguyên 100 cuộn vẫn được.
	e.ok(get("/v1/sales/product-options?excludeContractId="+c.Id.String(), e.sA, htxA), http.StatusOK, &opts)
	if opts.Items[1].Available != "3000" {
		t.Errorf("bỏ hợp đồng đang sửa: %+v", opts.Items[1])
	}
	// Cùng id, khác Idempotency-Key: xung đột, không lưu thêm.
	e.fail(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, in), http.StatusConflict, shared.CodeConflict)
	if n := e.count(`SELECT count(*) FROM sales_contract WHERE htx_id = $1`, htxA); n != 1 {
		t.Errorf("số hợp đồng: %d", n)
	}
	var partners api.PartnerList
	e.ok(get("/v1/sales/partners?kind=distributor", e.sA, htxA), http.StatusOK, &partners)
	if len(partners.Items) != 1 || partners.Items[0].Name != "Nhà phân phối Thử" {
		t.Errorf("đơn vị phân phối: %+v", partners.Items)
	}
	// Chọn lại đơn vị mua, phân phối từ danh bạ (không gõ tên): hợp đồng lấy tên trong danh bạ.
	var buyers api.PartnerList
	e.ok(get("/v1/sales/partners?kind=buyer", e.sA, htxA), http.StatusOK, &buyers)
	in2 := e.contractInput("5", api.ContractProductMain)
	in2.BuyerName, in2.BuyerPartnerId = "", &buyers.Items[0].Id
	in2.DistributorName, in2.DistributorPartnerId = nil, &partners.Items[0].Id
	var c2 api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, in2), http.StatusCreated, &c2)
	if c2.BuyerName != "Công ty Thử Gạo" || c2.DistributorName == nil || *c2.DistributorName != "Nhà phân phối Thử" {
		t.Errorf("chọn từ danh bạ: %+v", c2)
	}

	// Cách ly: HTX B không thấy danh bạ, không sửa được hợp đồng rơm của HTX A.
	e.ok(get("/v1/sales/partners?kind=distributor", e.mB, htxB), http.StatusOK, &partners)
	if len(partners.Items) != 0 {
		t.Errorf("HTX B thấy danh bạ HTX A: %+v", partners.Items)
	}
	e.fail(get("/v1/sales/contracts/"+c.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
}

// Chuyển trạng thái không hợp lệ bị chặn bằng CONTRACT_STATUS; gửi lại link làm link cũ hết hạn.
func TestContractTransitions(t *testing.T) {
	e := setup(t)
	path := func(c api.Contract, action string) string { return "/v1/sales/contracts/" + c.Id.String() + action }

	c := e.createContract(e.sA, "10")
	old := e.lastLink()
	// Chờ ký: chưa hoàn thành được; lý do hủy quá dài bị chặn.
	e.fail(write(http.MethodPost, path(c, "/complete"), e.mA, htxA, nil), http.StatusConflict, shared.CodeContractStatus)
	if got := e.invalid(write(http.MethodPost, path(c, "/cancel"), e.sA, htxA, api.CancelInput{Reason: strings.Repeat("x", 501)}))["reason"]; got != "Lý do tối đa 500 ký tự" {
		t.Errorf("lý do quá dài: %q", got)
	}
	// Chữ ký trống hoặc nét ngoài khung: không ký được.
	for _, sig := range []api.Signature{{}, {Strokes: [][][]float64{{{1.5, 0.2}}}}, {Strokes: [][][]float64{{}}}} {
		if got := e.invalid(write(http.MethodPost, path(c, "/sign"), e.mA, htxA, api.SellerSignInput{Signature: sig, Agreed: true}))["signature"]; got != "Ký tên vào khung trước khi xác nhận" {
			t.Errorf("chữ ký %+v: %q", sig, got)
		}
	}

	// Gửi lại link ký: link cũ hết hạn, link mới mở được, bên mua nhận email mới.
	sent := len(e.mailer.to(buyerEmail))
	var resent api.Contract
	e.ok(write(http.MethodPost, path(c, "/resend"), e.sA, htxA, nil), http.StatusOK, &resent)
	fresh := e.lastLink()
	if fresh == old || len(e.mailer.to(buyerEmail)) != sent+1 || resent.Status != api.ContractStatusPending {
		t.Fatalf("gửi lại link: %+v", resent)
	}
	e.fail(public(http.MethodGet, "/v1/public/contract-links/"+old, nil), http.StatusGone, shared.CodeLinkExpired)
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+old+"/otp", nil), http.StatusGone, shared.CodeLinkExpired)
	var pub api.PublicContract
	e.ok(public(http.MethodGet, "/v1/public/contract-links/"+fresh, nil), http.StatusOK, &pub)
	if pub.Purpose != api.PublicContractPurposeSign || pub.Done {
		t.Errorf("link mới: %+v", pub)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'contract.resend' AND entity_id = $1`, c.Id); n != 1 {
		t.Errorf("audit_log gửi lại: %d", n)
	}

	// Quản lý HTX ký lại khi bên mua chưa ký: ảnh chữ ký cũ bị dọn, chỉ còn một ảnh của phía HTX.
	e.sellerSign(c.Id)
	first, _ := e.signatureKeys(htxA, c.Id)
	files := e.store.files()
	e.sellerSign(c.Id)
	second, _ := e.signatureKeys(htxA, c.Id)
	if first == nil || second == nil || *first == *second || e.store.files() != files {
		t.Errorf("ký lại: %v → %v, %d → %d tệp", first, second, files, e.store.files())
	}

	// Bên mua ký → Đã ký: không gửi lại link ký được.
	e.buyerSign(fresh, e.otp(fresh))
	e.fail(write(http.MethodPost, path(c, "/resend"), e.sA, htxA, nil), http.StatusConflict, shared.CodeContractStatus)

	// Đề nghị hủy: trong lúc chờ không hoàn thành, không sửa được; gửi lại thì gửi link xác nhận hủy.
	e.ok(write(http.MethodPost, path(c, "/cancel"), e.sA, htxA, api.CancelInput{Reason: "Thời tiết xấu"}), http.StatusOK, nil)
	cancelLink := e.lastLink()
	e.fail(write(http.MethodPost, path(c, "/complete"), e.mA, htxA, nil), http.StatusConflict, shared.CodeContractStatus)
	e.fail(write(http.MethodPut, path(c, ""), e.sA, htxA, e.contractInput("10", api.ContractProductMain)), http.StatusConflict, shared.CodeContractStatus)
	e.ok(write(http.MethodPost, path(c, "/resend"), e.sA, htxA, nil), http.StatusOK, nil)
	resentCancel := e.lastLink()
	if resentCancel == cancelLink {
		t.Fatal("không gửi link xác nhận hủy mới")
	}
	msgs := e.mailer.to(buyerEmail)
	if last := msgs[len(msgs)-1]; !strings.Contains(last.Subject, "đề nghị hủy hợp đồng") || !strings.Contains(last.Body, "Lý do: Thời tiết xấu") {
		t.Errorf("email xác nhận hủy: %s", last.Subject)
	}
	e.fail(public(http.MethodGet, "/v1/public/contract-links/"+cancelLink, nil), http.StatusGone, shared.CodeLinkExpired)

	// Link xác nhận hủy không dùng để ký; OTP sai định dạng, OTP sai đều bị chặn, hợp đồng vẫn Đã ký.
	otp := e.otp(resentCancel)
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+resentCancel+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "X", Signature: signature, Agreed: true}), http.StatusGone, shared.CodeLinkExpired)
	if got := e.invalid(public(http.MethodPost, "/v1/public/contract-links/"+resentCancel+"/confirm-cancel", api.BuyerOtpInput{Otp: "12ab"}))["otp"]; got != "Mã xác nhận gồm 6 số" {
		t.Errorf("OTP sai định dạng: %q", got)
	}
	wrong := "000000"
	if otp == wrong {
		wrong = "111111"
	}
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+resentCancel+"/confirm-cancel", api.BuyerOtpInput{Otp: wrong}),
		http.StatusBadRequest, shared.CodeOtpInvalid)
	if n := e.count(`SELECT otp_attempts FROM contract_link WHERE contract_id = $1 AND purpose = 'cancel' AND revoked_at IS NULL`, c.Id); n != 1 {
		t.Errorf("đếm OTP sai: %d", n)
	}
	var got api.Contract
	e.ok(get(path(c, ""), e.sA, htxA), http.StatusOK, &got)
	if got.Status != api.ContractStatusSigned || !got.CancelRequested {
		t.Fatalf("OTP sai vẫn hủy: %+v", got)
	}
	// Đồng ý hủy → Đã hủy: không hủy lại, không sửa được nữa.
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+resentCancel+"/confirm-cancel", api.BuyerOtpInput{Otp: otp}), http.StatusOK, &pub)
	if pub.Status != api.ContractStatusCancelled || !pub.Done {
		t.Fatalf("đồng ý hủy: %+v", pub)
	}
	e.fail(write(http.MethodPost, path(c, "/cancel"), e.sA, htxA, api.CancelInput{Reason: "x"}), http.StatusConflict, shared.CodeContractStatus)
	e.fail(write(http.MethodPut, path(c, ""), e.sA, htxA, e.contractInput("10", api.ContractProductMain)), http.StatusConflict, shared.CodeContractStatus)

	// Link ký không dùng để xác nhận hủy.
	c2 := e.createContract(e.sA, "5")
	signLink := e.lastLink()
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+signLink+"/confirm-cancel", api.BuyerOtpInput{Otp: e.otp(signLink)}),
		http.StatusGone, shared.CodeLinkExpired)
	// Hợp đồng Hoàn thành không hủy được.
	e.sellerSign(c2.Id)
	*e.clock = e.clock.Add(61 * time.Second) // OTP gửi lại sau 60 giây
	e.buyerSign(signLink, e.otp(signLink))
	e.ok(write(http.MethodPost, path(c2, "/complete"), e.mA, htxA, nil), http.StatusOK, nil)
	e.fail(write(http.MethodPost, path(c2, "/cancel"), e.sA, htxA, api.CancelInput{Reason: "x"}), http.StatusConflict, shared.CodeContractStatus)
	e.fail(write(http.MethodPost, path(c2, "/complete"), e.mA, htxA, nil), http.StatusConflict, shared.CodeContractStatus)

	// Danh sách theo tab và tìm kiếm; hợp đồng đã hủy không hiện.
	var list api.ContractList
	e.ok(get("/v1/sales/contracts?tab=signed", e.sA, htxA), http.StatusOK, &list)
	if list.Counts.All != 1 || list.Counts.Completed != 1 || list.Total != 0 || len(list.Items) != 0 {
		t.Errorf("tab Đã ký: %+v", list)
	}
	e.ok(get("/v1/sales/contracts?q=HD-0002", e.sA, htxA), http.StatusOK, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != c2.Id {
		t.Errorf("tìm HD-0002: %+v", list)
	}

	// Cách ly: HTX B không gửi lại, không hủy được hợp đồng của HTX A.
	e.fail(write(http.MethodPost, path(c2, "/resend"), e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, path(c2, "/complete"), e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
}

// Trang bên mua: kiểm form ký, giới hạn gửi OTP mỗi giờ (chống spam email).
func TestPublicSignRules(t *testing.T) {
	e := setup(t)
	e.createContract(e.sA, "10")
	link := e.lastLink()
	base := api.BuyerSignInput{Otp: "123456", SignerName: "Người ký", Signature: signature, Agreed: true}
	cases := []struct {
		name  string
		edit  func(in *api.BuyerSignInput)
		field string
		want  string
	}{
		{"thiếu họ tên", func(in *api.BuyerSignInput) { in.SignerName = "  " }, "signerName", "Nhập họ tên người ký"},
		{"họ tên quá dài", func(in *api.BuyerSignInput) { in.SignerName = strings.Repeat("a", 101) }, "signerName", "Họ tên tối đa 100 ký tự"},
		{"OTP không đủ 6 số", func(in *api.BuyerSignInput) { in.Otp = "12345" }, "otp", "Mã xác nhận gồm 6 số"},
		{"chưa ký", func(in *api.BuyerSignInput) { in.Signature = api.Signature{} }, "signature", "Ký tên vào khung trước khi xác nhận"},
		{"chưa đồng ý", func(in *api.BuyerSignInput) { in.Agreed = false }, "agreed", "Tích đồng ý các điều khoản trước khi ký"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := base
			c.edit(&in)
			if got := e.invalid(public(http.MethodPost, "/v1/public/contract-links/"+link+"/sign", in))[c.field]; got != c.want {
				t.Errorf("ô %s: %q, muốn %q", c.field, got, c.want)
			}
		})
	}
	// Chưa xin OTP: mã bất kỳ là sai, không ghi ảnh chữ ký lên kho.
	files := e.store.files()
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link+"/sign", base), http.StatusBadRequest, shared.CodeOtpInvalid)
	if e.store.files() != files {
		t.Error("OTP sai vẫn ghi ảnh chữ ký")
	}

	// Tối đa 5 OTP mỗi giờ; lần thứ 6 không gửi, báo số giây chờ tới hết giờ.
	for range 5 {
		e.otp(link)
		*e.clock = e.clock.Add(61 * time.Second)
	}
	before := len(e.mailer.to(buyerEmail))
	var sent api.OtpSent
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+link+"/otp", nil), http.StatusOK, &sent)
	if len(e.mailer.to(buyerEmail)) != before || sent.ResendAfterSeconds <= 60 || sent.SentTo != "mu***@example.test" {
		t.Errorf("quá 5 OTP/giờ: %+v", sent)
	}
	// Qua một giờ thì gửi lại được.
	*e.clock = e.clock.Add(time.Hour)
	e.otp(link)

	// Link hết hạn sau 7 ngày.
	*e.clock = e.clock.Add(8 * 24 * time.Hour)
	e.fail(public(http.MethodGet, "/v1/public/contract-links/"+link, nil), http.StatusGone, shared.CodeLinkExpired)
}
