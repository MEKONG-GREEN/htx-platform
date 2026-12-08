// Lệnh genshared sinh code Go và TypeScript từ tệp dữ liệu dùng chung (packages/shared/data/shared.json):
// mã lỗi kèm HTTP status và câu tiếng Việt, module, mức quyền, chức vụ, quyền mặc định theo chức vụ.
// Khai báo một lần, hai phía dùng cùng giá trị (docs/adr/0007-backend-go.md, mục 5).
//
// Chạy qua `go generate ./...` trong apps/backend.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"text/template"
)

type errorDef struct {
	Code    string `json:"code"`
	Status  int    `json:"status"`
	Message string `json:"message"`
}

type data struct {
	Comment            string                       `json:"$comment"`
	Modules            []string                     `json:"modules"`
	CoreModules        []string                     `json:"coreModules"`
	PermissionLevels   []string                     `json:"permissionLevels"`
	Roles              []string                     `json:"roles"`
	Positions          []string                     `json:"positions"`
	DefaultPermissions map[string]map[string]string `json:"defaultPermissions"`
	AccountRoleLabels  map[string]string            `json:"accountRoleLabels"`
	PositionLabels     map[string]string            `json:"positionLabels"`
	Enums              map[string][]string          `json:"enums"`
	Errors             []errorDef                   `json:"errors"`
}

func main() {
	dataPath := flag.String("data", "", "tệp shared.json")
	goOut := flag.String("go", "", "tệp Go sinh ra")
	tsOut := flag.String("ts", "", "tệp TypeScript sinh ra")
	flag.Parse()
	if err := run(*dataPath, *goOut, *tsOut); err != nil {
		slog.Error("genshared", "err", err)
		os.Exit(1)
	}
}

func run(dataPath, goOut, tsOut string) error {
	if dataPath == "" || goOut == "" || tsOut == "" {
		return errors.New("cần đủ -data, -go, -ts")
	}
	raw, err := os.ReadFile(dataPath)
	if err != nil {
		return err
	}
	d, err := parse(raw)
	if err != nil {
		return err
	}
	goSrc, err := renderGo(d)
	if err != nil {
		return err
	}
	tsSrc, err := renderTS(d)
	if err != nil {
		return err
	}
	if err := os.WriteFile(goOut, goSrc, 0o644); err != nil {
		return err
	}
	return os.WriteFile(tsOut, tsSrc, 0o644)
}

var (
	keyRe       = regexp.MustCompile(`^[a-z][a-z0-9]*$`)
	codeRe      = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	enumNameRe  = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	enumValueRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// parse đọc và kiểm dữ liệu: khóa đúng dạng, không trùng, quyền mặc định chỉ dùng module/mức đã khai báo.
func parse(raw []byte) (data, error) {
	var d data
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("đọc dữ liệu: %w", err)
	}
	var errs []error
	modules := checkKeys("modules", d.Modules, keyRe, &errs)
	levels := checkKeys("permissionLevels", d.PermissionLevels, keyRe, &errs)
	checkKeys("coreModules", d.CoreModules, keyRe, &errs)
	for _, m := range d.CoreModules {
		if !modules[m] {
			errs = append(errs, fmt.Errorf("coreModules: module %q chưa khai báo", m))
		}
	}
	checkKeys("roles", d.Roles, keyRe, &errs)
	positions := checkKeys("positions", d.Positions, keyRe, &errs)
	for _, p := range d.Positions {
		if _, ok := d.DefaultPermissions[p]; !ok {
			errs = append(errs, fmt.Errorf("defaultPermissions thiếu chức vụ %q", p))
		}
	}
	for p, perms := range d.DefaultPermissions {
		if !positions[p] {
			errs = append(errs, fmt.Errorf("defaultPermissions: chức vụ %q chưa khai báo", p))
		}
		for m, l := range perms {
			if !modules[m] {
				errs = append(errs, fmt.Errorf("defaultPermissions.%s: module %q chưa khai báo", p, m))
			}
			if !levels[l] {
				errs = append(errs, fmt.Errorf("defaultPermissions.%s.%s: mức quyền %q chưa khai báo", p, m, l))
			}
		}
	}
	accountRoles := append([]string{"admin"}, d.Roles...)
	checkLabels("accountRoleLabels", accountRoles, d.AccountRoleLabels, &errs)
	checkLabels("positionLabels", d.Positions, d.PositionLabels, &errs)
	if len(d.Enums) == 0 {
		errs = append(errs, errors.New("enums rỗng"))
	}
	for name, values := range d.Enums {
		if !enumNameRe.MatchString(name) {
			errs = append(errs, fmt.Errorf("enums: tên %q sai dạng %s", name, enumNameRe))
		}
		checkKeys("enums."+name, values, enumValueRe, &errs)
	}
	codes := make([]string, 0, len(d.Errors))
	for _, e := range d.Errors {
		codes = append(codes, e.Code)
		if e.Status < 400 || e.Status > 599 {
			errs = append(errs, fmt.Errorf("errors.%s: status %d không phải mã lỗi HTTP", e.Code, e.Status))
		}
		if strings.TrimSpace(e.Message) == "" {
			errs = append(errs, fmt.Errorf("errors.%s: thiếu message", e.Code))
		}
	}
	checkKeys("errors", codes, codeRe, &errs)
	return d, errors.Join(errs...)
}

func checkKeys(field string, keys []string, re *regexp.Regexp, errs *[]error) map[string]bool {
	seen := make(map[string]bool, len(keys))
	if len(keys) == 0 {
		*errs = append(*errs, fmt.Errorf("%s rỗng", field))
	}
	for _, k := range keys {
		if !re.MatchString(k) {
			*errs = append(*errs, fmt.Errorf("%s: %q sai dạng %s", field, k, re))
		}
		if seen[k] {
			*errs = append(*errs, fmt.Errorf("%s: %q trùng", field, k))
		}
		seen[k] = true
	}
	return seen
}

// goName đổi "plan" → "Plan", "VALIDATION_FAILED" → "ValidationFailed".
func goName(s string) string {
	var b strings.Builder
	for part := range strings.SplitSeq(strings.ToLower(s), "_") {
		if part != "" {
			b.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return b.String()
}

// tsString trả chuỗi TypeScript nháy đơn.
func tsString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// sortedPerms trả quyền mặc định của một chức vụ theo thứ tự module đã khai báo, để code sinh ổn định.
func (d data) sortedPerms(position string) [][2]string {
	var out [][2]string
	for _, m := range d.Modules {
		if l, ok := d.DefaultPermissions[position][m]; ok {
			out = append(out, [2]string{m, l})
		}
	}
	return out
}

// pascal đổi "cropGroup" → "CropGroup".
func pascal(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var funcs = template.FuncMap{"goName": goName, "pascal": pascal, "ts": tsString, "quote": func(s string) string { return fmt.Sprintf("%q", s) }}

const header = "Code generated by tools/genshared from packages/shared/data/shared.json. DO NOT EDIT."

var goTmpl = template.Must(template.New("go").Funcs(funcs).Parse(`// ` + header + `

// Package shared chứa dữ liệu dùng chung với TypeScript: mã lỗi, module, mức quyền, vai trò, chức vụ.
package shared

// ErrorCode là mã lỗi API; client dựa vào mã để xử lý, câu tiếng Việt để hiển thị.
type ErrorCode string

// Mã lỗi.
const (
{{- range .Errors}}
	Code{{goName .Code}} ErrorCode = {{quote .Code}}
{{- end}}
)

var errorStatus = map[ErrorCode]int{
{{- range .Errors}}
	Code{{goName .Code}}: {{.Status}},
{{- end}}
}

var errorMessage = map[ErrorCode]string{
{{- range .Errors}}
	Code{{goName .Code}}: {{quote .Message}},
{{- end}}
}

// ErrorCodes trả mọi mã lỗi theo thứ tự khai báo.
func ErrorCodes() []ErrorCode {
	return []ErrorCode{ {{- range $i, $e := .Errors}}{{if $i}}, {{end}}Code{{goName $e.Code}}{{end -}} }
}

// Status trả HTTP status của mã lỗi; mã lạ trả 500.
func (c ErrorCode) Status() int {
	if s, ok := errorStatus[c]; ok {
		return s
	}
	return 500
}

// Message trả câu tiếng Việt của mã lỗi; mã lạ trả câu của INTERNAL_ERROR.
func (c ErrorCode) Message() string {
	if m, ok := errorMessage[c]; ok {
		return m
	}
	return errorMessage[CodeInternalError]
}

// ModuleKey là module nghiệp vụ HTX bật/tắt được.
type ModuleKey string

// Module, theo thứ tự hiển thị.
const (
{{- range .Modules}}
	Module{{goName .}} ModuleKey = {{quote .}}
{{- end}}
)

// Modules trả mọi module theo thứ tự hiển thị.
func Modules() []ModuleKey {
	return []ModuleKey{ {{- range $i, $m := .Modules}}{{if $i}}, {{end}}Module{{goName $m}}{{end -}} }
}

// AccountRoleLabels trả tên hiển thị của vai trò tài khoản (FN-08 B2): admin và các vai trò trong HTX.
func AccountRoleLabels() map[string]string {
	return map[string]string{
{{- range $r := .AccountRoles}}
		{{quote $r}}: {{quote (index $.AccountRoleLabels $r)}},
{{- end}}
	}
}

// PositionLabels trả tên hiển thị của chức vụ Cán bộ HTX.
func PositionLabels() map[Position]string {
	return map[Position]string{
{{- range $p := .Positions}}
		Position{{goName $p}}: {{quote (index $.PositionLabels $p)}},
{{- end}}
	}
}

// CoreModules trả module lõi luôn bật với mọi HTX, không tắt được (BRD FN-06 BR-06).
func CoreModules() []ModuleKey {
	return []ModuleKey{ {{- range $i, $m := .CoreModules}}{{if $i}}, {{end}}Module{{goName $m}}{{end -}} }
}

// IsCore cho biết module là module lõi.
func (m ModuleKey) IsCore() bool {
	switch m {
	case {{range $i, $m := .CoreModules}}{{if $i}}, {{end}}Module{{goName $m}}{{end}}:
		return true
	}
	return false
}

// PermissionLevel là quyền của người dùng trên một module; edit bao gồm view.
type PermissionLevel string

// Mức quyền, từ thấp tới cao.
const (
{{- range .PermissionLevels}}
	Level{{goName .}} PermissionLevel = {{quote .}}
{{- end}}
)

// PermissionLevels trả mọi mức quyền từ thấp tới cao.
func PermissionLevels() []PermissionLevel {
	return []PermissionLevel{ {{- range $i, $l := .PermissionLevels}}{{if $i}}, {{end}}Level{{goName $l}}{{end -}} }
}

// Role là vai trò của tài khoản trong HTX (Admin là cờ riêng, không thuộc HTX).
type Role string

// Vai trò.
const (
{{- range .Roles}}
	Role{{goName .}} Role = {{quote .}}
{{- end}}
)

// Roles trả mọi vai trò trong HTX.
func Roles() []Role {
	return []Role{ {{- range $i, $r := .Roles}}{{if $i}}, {{end}}Role{{goName $r}}{{end -}} }
}

// Position là chức vụ của Cán bộ HTX, chỉ dùng để gợi ý quyền mặc định.
type Position string

// Chức vụ.
const (
{{- range .Positions}}
	Position{{goName .}} Position = {{quote .}}
{{- end}}
)

// Positions trả mọi chức vụ.
func Positions() []Position {
	return []Position{ {{- range $i, $p := .Positions}}{{if $i}}, {{end}}Position{{goName $p}}{{end -}} }
}

// DefaultPermissions trả quyền gợi ý khi chọn chức vụ (bản sao, sửa không ảnh hưởng lần gọi sau).
func DefaultPermissions(p Position) map[ModuleKey]PermissionLevel {
	switch p {
{{- range $p := .Positions}}
	case Position{{goName $p}}:
		return map[ModuleKey]PermissionLevel{ {{- range $i, $kv := $.SortedPerms $p}}{{if $i}}, {{end}}Module{{goName (index $kv 0)}}: Level{{goName (index $kv 1)}}{{end -}} }
{{- end}}
	}
	return map[ModuleKey]PermissionLevel{}
}
{{range $name, $values := .Enums}}
// {{pascal $name}} là giá trị của enum {{$name}} (danh mục dùng chung, ADR 0010).
type {{pascal $name}} string

// Giá trị của {{pascal $name}}, theo thứ tự hiển thị.
const (
{{- range $values}}
	{{pascal $name}}{{goName .}} {{pascal $name}} = {{quote .}}
{{- end}}
)

// {{pascal $name}}Values trả mọi giá trị của {{pascal $name}} theo thứ tự hiển thị.
func {{pascal $name}}Values() []{{pascal $name}} {
	return []{{pascal $name}}{ {{- range $i, $v := $values}}{{if $i}}, {{end}}{{pascal $name}}{{goName $v}}{{end -}} }
}

// Valid cho biết v có trong {{pascal $name}}.
func (v {{pascal $name}}) Valid() bool {
	switch v {
	case {{range $i, $v := $values}}{{if $i}}, {{end}}{{pascal $name}}{{goName $v}}{{end}}:
		return true
	}
	return false
}
{{end}}
// Enums trả mọi enum danh mục theo tên (cho test hợp đồng API).
func Enums() map[string][]string {
	return map[string][]string{
{{- range $name, $values := .Enums}}
		{{quote $name}}: { {{- range $i, $v := $values}}{{if $i}}, {{end}}{{quote $v}}{{end -}} },
{{- end}}
	}
}
`))

var tsTmpl = template.Must(template.New("ts").Funcs(funcs).Parse(`// ` + header + `
// Sinh lại: ` + "`go generate ./...`" + ` trong apps/backend.

export const MODULES = [{{range $i, $m := .Modules}}{{if $i}}, {{end}}{{ts $m}}{{end}}] as const;

export const CORE_MODULES = [{{range $i, $m := .CoreModules}}{{if $i}}, {{end}}{{ts $m}}{{end}}] as const;

export const PERMISSION_LEVELS = [{{range $i, $l := .PermissionLevels}}{{if $i}}, {{end}}{{ts $l}}{{end}}] as const;

export const ROLES = [{{range $i, $r := .Roles}}{{if $i}}, {{end}}{{ts $r}}{{end}}] as const;

export const POSITIONS = [{{range $i, $p := .Positions}}{{if $i}}, {{end}}{{ts $p}}{{end}}] as const;

export const ACCOUNT_ROLE_LABELS = {
{{- range $r := .AccountRoles}}
  {{$r}}: {{ts (index $.AccountRoleLabels $r)}},
{{- end}}
} as const;

export const POSITION_LABELS = {
{{- range $p := .Positions}}
  {{$p}}: {{ts (index $.PositionLabels $p)}},
{{- end}}
} as const;

export const DEFAULT_PERMISSIONS_DATA = {
{{- range $p := .Positions}}
  {{$p}}: { {{- range $i, $kv := $.SortedPerms $p}}{{if $i}},{{end}} {{index $kv 0}}: {{ts (index $kv 1)}}{{end}} },
{{- end}}
} as const;

export const ENUMS = {
{{- range $name, $values := .Enums}}
  {{$name}}: [{{range $i, $v := $values}}{{if $i}}, {{end}}{{ts $v}}{{end}}],
{{- end}}
} as const;

export const ERROR_CODES = [
{{- range .Errors}}
  {{ts .Code}},
{{- end}}
] as const;

export const ERROR_STATUS = {
{{- range .Errors}}
  {{.Code}}: {{.Status}},
{{- end}}
} as const;

export const ERROR_MESSAGES_VI = {
{{- range .Errors}}
  {{.Code}}: {{ts .Message}},
{{- end}}
} as const;
`))

// checkLabels: mỗi khóa có đúng một nhãn khác rỗng, không trùng nhãn (nhãn dùng để đọc ngược từ file Excel).
func checkLabels(field string, keys []string, labels map[string]string, errs *[]error) {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
		if strings.TrimSpace(labels[k]) == "" {
			*errs = append(*errs, fmt.Errorf("%s thiếu nhãn cho %q", field, k))
		}
	}
	seen := map[string]bool{}
	for k, l := range labels {
		if !want[k] {
			*errs = append(*errs, fmt.Errorf("%s: khóa %q chưa khai báo", field, k))
		}
		if seen[l] {
			*errs = append(*errs, fmt.Errorf("%s: nhãn %q bị trùng", field, l))
		}
		seen[l] = true
	}
}

// AccountRoles là vai trò tài khoản theo thứ tự hiển thị: admin rồi các vai trò trong HTX.
func (v view) AccountRoles() []string { return append([]string{"admin"}, v.Roles...) }

// view gói dữ liệu cho template, thêm SortedPerms.
type view struct {
	data
}

func (v view) SortedPerms(p string) [][2]string { return v.sortedPerms(p) }

func renderGo(d data) ([]byte, error) {
	var buf bytes.Buffer
	if err := goTmpl.Execute(&buf, view{d}); err != nil {
		return nil, err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gofmt code sinh: %w\n%s", err, buf.String())
	}
	return out, nil
}

func renderTS(d data) ([]byte, error) {
	var buf bytes.Buffer
	if err := tsTmpl.Execute(&buf, view{d}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
