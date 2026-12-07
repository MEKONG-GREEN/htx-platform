// Package migrations nhúng các tệp SQL golang-migrate vào binary.
//
// Tạo tệp mới: `migrate create -ext sql -dir migrations -tz UTC <ten_ngan>`. Chỉ viết tệp .up.sql (forward-only),
// tệp .down.sql để trống. Không sửa tệp đã merge.
package migrations

import "embed"

// FS chứa mọi tệp .sql trong thư mục này.
//
//go:embed *.sql
var FS embed.FS
