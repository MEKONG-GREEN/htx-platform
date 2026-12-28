// Package textfold bỏ dấu tiếng Việt để tìm kiếm trong dữ liệu đã đọc lên bộ nhớ; tìm trong SQL dùng hàm search_fold cùng
// quy tắc.
package textfold

import "strings"

// Nguyên âm có dấu dạng dựng sẵn, theo chữ gốc.
var letters = map[rune]string{
	'a': "àáảãạăằắẳẵặâầấẩẫậ",
	'e': "èéẻẽẹêềếểễệ",
	'i': "ìíỉĩị",
	'o': "òóỏõọôồốổỗộơờớởỡợ",
	'u': "ùúủũụưừứửữự",
	'y': "ỳýỷỹỵ",
	'd': "đ",
}

var base = func() map[rune]rune {
	out := make(map[rune]rune)
	for to, from := range letters {
		for _, r := range from {
			out[r] = to
		}
	}
	return out
}()

// Dấu rời (chữ gõ ở dạng tổ hợp NFD).
const markFirst, markLast = '\u0300', '\u036f'

// Fold đổi về chữ thường không dấu: "Giống Lúa Đài Thơm" thành "giong lua dai thom".
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= markFirst && r <= markLast {
			return -1
		}
		if b, ok := base[r]; ok {
			return b
		}
		return r
	}, strings.ToLower(s))
}
