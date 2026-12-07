// Package api chứa kiểu request/response sinh từ api/openapi.yaml. Không sửa tay api_gen.go.
package api

//go:generate go tool oapi-codegen -config oapi-codegen.yaml ../../../api/openapi.yaml
