package main

import (
	"strings"
	"testing"
)

const valid = `{
  "$comment": "x",
  "modules": ["plan", "diary"],
  "coreModules": ["plan"],
  "permissionLevels": ["none", "view", "edit"],
  "roles": ["manager", "staff"],
  "positions": ["director", "member"],
  "defaultPermissions": {"director": {"plan": "edit", "diary": "edit"}, "member": {"diary": "view"}},
  "enums": {"cropGroup": ["rice", "fruit_tree"]},
  "errors": [{"code": "NOT_FOUND", "status": 404, "message": "Không tìm thấy"}]
}`

func TestParseValid(t *testing.T) {
	d, err := parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := renderGo(d); err != nil {
		t.Fatal(err)
	}
	ts, err := renderTS(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ts), "export const ROLES = ['manager', 'staff'] as const;") {
		t.Errorf("TS thiếu ROLES:\n%s", ts)
	}
	if !strings.Contains(string(ts), "cropGroup: ['rice', 'fruit_tree'],") {
		t.Errorf("TS thiếu ENUMS:\n%s", ts)
	}
	if !strings.Contains(string(ts), "member: { diary: 'view' }") {
		t.Errorf("TS sinh sai:\n%s", ts)
	}
}

func TestParseRejects(t *testing.T) {
	tests := map[string]struct{ from, to, want string }{
		"module lạ trong quyền":   {`"member": {"diary": "view"}`, `"member": {"kho": "view"}`, `module "kho"`},
		"module lõi lạ":           {`"coreModules": ["plan"]`, `"coreModules": ["kho"]`, `coreModules: module "kho"`},
		"mức quyền lạ":            {`"member": {"diary": "view"}`, `"member": {"diary": "admin"}`, `mức quyền "admin"`},
		"thiếu quyền của chức vụ": {`, "member": {"diary": "view"}`, ``, `thiếu chức vụ "member"`},
		"status không phải lỗi":   {`"status": 404`, `"status": 200`, "status 200"},
		"mã trùng":                {`"errors": [{"code": "NOT_FOUND"`, `"errors": [{"code": "NOT_FOUND", "status": 404, "message": "a"}, {"code": "NOT_FOUND"`, "trùng"},
		"vai trò sai dạng":        {`"manager", "staff"]`, `"Manager", "staff"]`, "sai dạng"},
		"khóa sai dạng":           {`"plan", "diary"]`, `"Plan", "diary"]`, "sai dạng"},
		"giá trị enum sai dạng":   {`["rice", "fruit_tree"]`, `["rice", "Fruit"]`, "sai dạng"},
		"giá trị enum trùng":      {`["rice", "fruit_tree"]`, `["rice", "rice"]`, "trùng"},
		"tên enum sai dạng":       {`"cropGroup":`, `"crop_group":`, "sai dạng"},
		"trường lạ":               {`"$comment": "x",`, `"$comment": "x", "thua": 1,`, "unknown field"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			in := strings.Replace(valid, tt.from, tt.to, 1)
			if in == valid {
				t.Fatal("test sai: không thay được chuỗi")
			}
			_, err := parse([]byte(in))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("lỗi = %v, muốn chứa %q", err, tt.want)
			}
		})
	}
}

func TestGoName(t *testing.T) {
	for in, want := range map[string]string{"plan": "Plan", "VALIDATION_FAILED": "ValidationFailed", "qr": "Qr"} {
		if got := goName(in); got != want {
			t.Errorf("goName(%q) = %q, muốn %q", in, got, want)
		}
	}
}
