package api

// Viết tay, không sinh: CropGroup là mã trong danh mục nhóm cây (bảng crop_group, Admin thêm được). Ba nhóm gốc giữ
// mã cố định vì nghiệp vụ dựa vào chúng (hệ số rơm, thu gom rơm chỉ cho Lúa).
const (
	CropGroupRice      CropGroup = "rice"
	CropGroupVegetable CropGroup = "vegetable"
	CropGroupFruit     CropGroup = "fruit"
)
