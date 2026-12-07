package admunit

import (
	"strings"
	"testing"
)

const header = "Mã ĐVHC*,Tên*,Cấp* (TINH/XA),Loại*,Mã cấp trên,Ngày hiệu lực* (dd/mm/yyyy),Hết hiệu lực,Mã mới\n"

func TestParseDefaultFile(t *testing.T) {
	units, err := Parse(strings.NewReader(Default))
	if err != nil {
		t.Fatal(err)
	}
	provinces, communes := 0, 0
	for _, u := range units {
		if u.Province {
			provinces++
		} else {
			communes++
		}
	}
	if provinces != 34 || communes != 3321 {
		t.Errorf("tỉnh %d, xã %d", provinces, communes)
	}
}

func TestParseRejectsBadRows(t *testing.T) {
	cases := map[string]string{
		"không phải tệp mẫu": "code,name\n01,A\n",
		"mã tỉnh sai":        header + "1,Tỉnh A,TINH,TINH,,01/07/2025,,\n",
		"cấp sai":            header + "01,Tỉnh A,HUYEN,,,01/07/2025,,\n",
		"thiếu cấp trên":     header + "01,Tỉnh A,TINH,TINH,,01/07/2025,,\n00001,Xã B,XA,XA,02,01/07/2025,,\n",
		"ngày sai":           header + "01,Tỉnh A,TINH,TINH,,2025-07-01,,\n",
		"trùng mã":           header + "01,Tỉnh A,TINH,TINH,,01/07/2025,,\n01,Tỉnh B,TINH,TINH,,01/07/2025,,\n",
		"hết hạn trước":      header + "01,Tỉnh A,TINH,TINH,,01/07/2025,01/01/2025,\n",
	}
	for name, in := range cases {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Errorf("%s: không báo lỗi", name)
		}
	}
	units, err := Parse(strings.NewReader("\ufeff" + header + "01,  Tỉnh   A ,TINH,TINH,,01/07/2025,,\n,,,,,,,\n00001,Xã B,XA,XA,01,01/07/2025,01/01/2026,00002\n"))
	if err != nil || len(units) != 2 || units[0].Name != "Tỉnh A" || units[1].ExpiredOn == nil || units[1].ReplacedBy != "00002" {
		t.Fatalf("%+v %v", units, err)
	}
}
