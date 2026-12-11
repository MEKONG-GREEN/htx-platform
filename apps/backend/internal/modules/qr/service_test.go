package qr_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/qr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Luồng đầy đủ trên Postgres thật nằm ở internal/modules/sales (TestQr, TestQrTraceRules, TestLivestockContractQr).
// Ở đây kiểm nhánh lỗi: lỗi của module khác được trả nguyên, lỗi CSDL được bọc chứ không nuốt.

type fakeContracts struct {
	contract api.Contract
	err      error
}

func (f fakeContracts) Contract(context.Context, uuid.UUID, uuid.UUID) (api.Contract, error) {
	return f.contract, f.err
}

func (f fakeContracts) ContractsForQr(context.Context, uuid.UUID, *string) ([]api.Contract, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []api.Contract{f.contract}, nil
}

type fakeHtx struct{ err error }

func (f fakeHtx) Profile(context.Context, uuid.UUID, bool) (api.HtxProfile, error) {
	return api.HtxProfile{Name: "HTX Thử An"}, f.err
}

type fakePlans struct{}

func (fakePlans) SalesPlan(context.Context, uuid.UUID, uuid.UUID) (production.SalesPlan, error) {
	return production.SalesPlan{}, errors.New("không dùng")
}

func (fakePlans) TraceDiary(context.Context, uuid.UUID, uuid.UUID) ([]production.TraceStep, error) {
	return nil, errors.New("không dùng")
}

// closedPool là pool đã đóng: mọi truy vấn lỗi ngay, không cần Postgres.
func closedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://test:test@127.0.0.1:1/khong_co")
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	return pool
}

func service(t *testing.T, c fakeContracts, h fakeHtx) qr.Service {
	t.Helper()
	m := qr.New(qr.Deps{Pool: closedPool(t), Htx: h, Plans: fakePlans{}, WebURL: "https://web.test"})
	m.SetContracts(c)
	return m.Service()
}

func isCode(err error, code shared.ErrorCode) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == code
}

func TestServiceErrors(t *testing.T) {
	ctx := context.Background()
	htxID, actor, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	notFound := apperr.New(shared.CodeNotFound)
	signed := fakeContracts{contract: api.Contract{Id: id, Code: "HD-0001", Status: api.ContractStatusSigned}}
	pending := fakeContracts{contract: api.Contract{Id: id, Code: "HD-0001", Status: api.ContractStatusPending}}

	cases := []struct {
		name string
		call func(s qr.Service) error
		// code: mã lỗi nghiệp vụ mong đợi; rỗng là lỗi CSDL được bọc (không phải apperr).
		code shared.ErrorCode
		svc  qr.Service
	}{
		{"List: lỗi đọc hợp đồng trả nguyên", func(s qr.Service) error { _, err := s.List(ctx, htxID, nil); return err },
			shared.CodeNotFound, service(t, fakeContracts{err: notFound}, fakeHtx{})},
		{"List: lỗi đọc mã", func(s qr.Service) error { _, err := s.List(ctx, htxID, nil); return err },
			"", service(t, signed, fakeHtx{})},
		{"ActiveContracts: lỗi đọc mã", func(s qr.Service) error { _, err := s.ActiveContracts(ctx, htxID, []uuid.UUID{id}); return err },
			"", service(t, signed, fakeHtx{})},
		{"Create: hợp đồng HTX khác", func(s qr.Service) error { _, err := s.Create(ctx, htxID, actor, id); return err },
			shared.CodeNotFound, service(t, fakeContracts{err: notFound}, fakeHtx{})},
		{"Create: hợp đồng Chờ ký", func(s qr.Service) error { _, err := s.Create(ctx, htxID, actor, id); return err },
			shared.CodeContractNotSigned, service(t, pending, fakeHtx{})},
		{"Create: lỗi đọc hồ sơ HTX", func(s qr.Service) error { _, err := s.Create(ctx, htxID, actor, id); return err },
			shared.CodeNotFound, service(t, signed, fakeHtx{err: notFound})},
		{"Create: lỗi mở transaction", func(s qr.Service) error { _, err := s.Create(ctx, htxID, actor, id); return err },
			"", service(t, signed, fakeHtx{})},
		{"Label: hợp đồng HTX khác", func(s qr.Service) error { _, err := s.Label(ctx, htxID, id); return err },
			shared.CodeNotFound, service(t, fakeContracts{err: notFound}, fakeHtx{})},
		{"Label: lỗi đọc mã", func(s qr.Service) error { _, err := s.Label(ctx, htxID, id); return err },
			"", service(t, signed, fakeHtx{})},
		{"Trace: mã rỗng", func(s qr.Service) error { _, err := s.Trace(ctx, ""); return err },
			shared.CodeNotFound, service(t, signed, fakeHtx{})},
		{"Trace: mã quá dài", func(s qr.Service) error { _, err := s.Trace(ctx, strings.Repeat("A", 65)); return err },
			shared.CodeNotFound, service(t, signed, fakeHtx{})},
		{"Trace: lỗi đọc mã", func(s qr.Service) error { _, err := s.Trace(ctx, "HTX-TA-HD0001-0123456789ABC"); return err },
			"", service(t, signed, fakeHtx{})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.call(c.svc)
			if err == nil {
				t.Fatal("không báo lỗi")
			}
			if c.code != "" && !isCode(err, c.code) {
				t.Fatalf("lỗi %v, muốn mã %s", err, c.code)
			}
			var ae *apperr.Error
			if c.code == "" && (errors.As(err, &ae) || !strings.HasPrefix(err.Error(), "qr: ")) {
				t.Fatalf("lỗi CSDL chưa được bọc: %v", err)
			}
		})
	}
}

func TestInitialsEdgeCases(t *testing.T) {
	for name, want := range map[string]string{
		"":                               "X",
		"HTX":                            "X",
		"HTX - Ωmega":                    "X",
		"HTX 3 Nhất":                     "3N",
		"HTX Một Hai Ba Bốn Năm Sáu Bảy": "MHBBNS",
		"hợp tác xã an phú":              "AP",
	} {
		if got := qr.Initials(name); got != want {
			t.Errorf("%q: %s, muốn %s", name, got, want)
		}
	}
}
