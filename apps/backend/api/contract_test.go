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

// walk gọi fn với mọi enum khai báo tại chỗ trong schema, kèm đường dẫn dạng Schema/properties/field.
// Schema con dùng $ref thuộc về schema được trỏ tới nên bỏ qua.
func walk(path string, ref *openapi3.SchemaRef, fn func(path string, enum []string)) {
	if ref == nil || ref.Value == nil || (ref.Ref != "" && strings.Contains(path, "/")) {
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
		"ErrorCode":       strs(shared.ErrorCodes()),
		"Position":        strs(shared.Positions()),
		"ModuleKey":       strs(shared.Modules()),
		"PermissionLevel": strs(shared.PermissionLevels()),
	}
	for name, w := range want {
		ref := doc.Components.Schemas[name]
		if ref == nil {
			t.Errorf("thiếu schema %s", name)
			continue
		}
		walk(name, ref, func(path string, enum []string) {
			if path == name && !slices.Equal(enum, w) {
				t.Errorf("%s = %v; phải khớp shared.json: %v", name, enum, w)
			}
		})
	}
	// Không khai báo lại các enum trên ở chỗ khác: phải dùng $ref.
	// Enum danh mục (shared.json mục enums, ADR 0010): schema tên PascalCase khớp đúng thứ tự.
	for enumName, values := range shared.Enums() {
		name := strings.ToUpper(enumName[:1]) + enumName[1:]
		ref := doc.Components.Schemas[name]
		if ref == nil {
			t.Errorf("thiếu schema %s cho enum %s của shared.json", name, enumName)
			continue
		}
		walk(name, ref, func(path string, enum []string) {
			if path == name && !slices.Equal(enum, values) {
				t.Errorf("%s = %v; phải khớp shared.json enums.%s: %v", name, enum, enumName, values)
			}
		})
		want[name] = values
	}
	for name, ref := range doc.Components.Schemas {
		if _, isShared := want[name]; isShared {
			continue
		}
		walk(name, ref, func(path string, enum []string) {
			for shName, w := range want {
				if slices.Equal(enum, w) {
					t.Errorf("%s khai báo lại enum %s; dùng $ref: '#/components/schemas/%s'", path, shName, shName)
				}
			}
		})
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
