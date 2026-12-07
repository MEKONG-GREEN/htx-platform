// Package api_test kiểm hợp đồng api/openapi.yaml: hợp lệ theo OpenAPI và enum khớp dữ liệu dùng chung
// (packages/shared/data/shared.json), để không khai báo lệch ở hai nơi.
package api_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

func load(t *testing.T) *openapi3.T {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("openapi.yaml không hợp lệ: %v", err)
	}
	return doc
}

func strs[T ~string](vs []T) []string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = string(v)
	}
	return out
}

// walk gọi fn với mọi enum trong schema, kèm đường dẫn dạng Schema/properties/field.
func walk(path string, ref *openapi3.SchemaRef, fn func(path string, enum []string)) {
	if ref == nil || ref.Value == nil {
		return
	}
	s := ref.Value
	if len(s.Enum) > 0 {
		var enum []string
		for _, v := range s.Enum {
			if str, ok := v.(string); ok {
				enum = append(enum, str)
			}
		}
		fn(path, enum)
	}
	for name, p := range s.Properties {
		walk(path+"/properties/"+name, p, fn)
	}
	walk(path+"/items", s.Items, fn)
	walk(path+"/additionalProperties", s.AdditionalProperties.Schema, fn)
}

func TestEnumsMatchSharedData(t *testing.T) {
	doc := load(t)
	want := map[string][]string{
		"/properties/code":                             strs(shared.ErrorCodes()),
		"/properties/position":                         strs(shared.Positions()),
		"/properties/module":                           strs(shared.Modules()),
		"/properties/permissions/additionalProperties": strs(shared.PermissionLevels()),
	}
	checked := 0
	for name, ref := range doc.Components.Schemas {
		walk(name, ref, func(path string, enum []string) {
			for suffix, w := range want {
				if strings.HasSuffix(path, suffix) {
					checked++
					if !slices.Equal(enum, w) {
						t.Errorf("%s = %v; phải khớp shared.json: %v", path, enum, w)
					}
				}
			}
		})
	}
	if checked == 0 {
		t.Fatal("không tìm thấy enum nào để kiểm; đường dẫn schema đã đổi?")
	}
}

func TestHealthIsPublicAndOutsideV1(t *testing.T) {
	doc := load(t)
	if doc.Paths.Find("/health") == nil {
		t.Fatal("thiếu /health")
	}
	for path := range doc.Paths.Map() {
		if path != "/health" && !strings.HasPrefix(path, "/v1/") {
			t.Errorf("%s: route nghiệp vụ phải nằm dưới /v1", path)
		}
	}
}
