package htx

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FN-12 B4, BR-04: thửa / khu đồng. Một thửa thuộc một loại đất; không xóa, chỉ ngừng. Cán bộ phụ trách bổ sung ở
// G5 cùng hồ sơ Cán bộ HTX (G3-03).

type parcelValues struct {
	name     string
	hamlet   *string
	landType uuid.UUID
	area     *big.Rat
	lat, lng *string
}

// checkParcel kiểm thửa (ngoại lệ FN-12: thửa chưa có diện tích hoặc loại đất thì chặn). keepType là loại đất
// hiện tại của thửa khi sửa: loại đã bị Admin ẩn vẫn giữ được.
func checkParcel(in api.ParcelInput, names map[uuid.UUID]string, visible map[uuid.UUID]bool, keepType *uuid.UUID) (parcelValues, error) {
	var fe httpx.FieldErrors
	v := parcelValues{name: httpx.CleanText(in.Name), hamlet: httpx.OptionalText(in.Hamlet), landType: in.LandTypeId}
	switch {
	case v.name == "":
		fe.Add("name", "Nhập tên hoặc số thửa")
	case tooLong(v.name, 100):
		fe.Add("name", "Tên thửa tối đa 100 ký tự")
	}
	if v.hamlet != nil && tooLong(*v.hamlet, 200) {
		fe.Add("hamlet", "Ấp tối đa 200 ký tự")
	}
	_, known := names[in.LandTypeId]
	if !known || (!visible[in.LandTypeId] && (keepType == nil || *keepType != in.LandTypeId)) {
		fe.Add("landTypeId", "Chọn loại đất")
	}
	area, ok := parseArea(in.AreaHa)
	if !ok {
		fe.Add("areaHa", "Nhập diện tích thửa lớn hơn 0")
	}
	v.area = area
	v.lat, v.lng = parseGPS(&fe, "lat", "lng", in.Lat, in.Lng)
	return v, fe.Err()
}

func (s *service) ListParcels(ctx context.Context, htxID uuid.UUID, status *api.RecordStatus) (api.ParcelList, error) {
	if status != nil && !status.Valid() {
		return api.ParcelList{}, httpx.InvalidField("status", "Giá trị không hợp lệ")
	}
	names, _, err := s.landTypeNames(ctx)
	if err != nil {
		return api.ParcelList{}, err
	}
	items, err := s.repo.listParcels(ctx, htxID, status, names)
	if err != nil {
		return api.ParcelList{}, err
	}
	return api.ParcelList{Items: items}, nil
}

func (s *service) CreateParcel(ctx context.Context, htxID, actor uuid.UUID, in api.CreateParcel) (api.Parcel, error) {
	names, visible, err := s.landTypeNames(ctx)
	if err != nil {
		return api.Parcel{}, err
	}
	v, err := checkParcel(api.ParcelInput{
		Name: in.Name, Hamlet: in.Hamlet, LandTypeId: in.LandTypeId, AreaHa: in.AreaHa, Lat: in.Lat, Lng: in.Lng,
	}, names, visible, nil)
	if err != nil {
		return api.Parcel{}, err
	}
	if in.Id == uuid.Nil {
		return api.Parcel{}, httpx.InvalidField("id", "Thiếu id thửa")
	}
	return s.repo.createParcel(ctx, htxID, actor, in.Id, v, names, s.now())
}

func (s *service) UpdateParcel(ctx context.Context, htxID, actor, id uuid.UUID, in api.ParcelInput) (api.Parcel, error) {
	names, visible, err := s.landTypeNames(ctx)
	if err != nil {
		return api.Parcel{}, err
	}
	cur, err := s.repo.parcel(ctx, s.repo.pool, htxID, id, names)
	if err != nil {
		return cur, err
	}
	v, err := checkParcel(in, names, visible, &cur.LandTypeId)
	if err != nil {
		return api.Parcel{}, err
	}
	return s.repo.updateParcel(ctx, htxID, actor, id, v, names, s.now())
}

func (s *service) SetParcelStatus(ctx context.Context, htxID, actor, id uuid.UUID, status api.RecordStatus) (api.Parcel, error) {
	if !status.Valid() {
		return api.Parcel{}, httpx.InvalidField("status", "Trạng thái không hợp lệ")
	}
	names, _, err := s.landTypeNames(ctx)
	if err != nil {
		return api.Parcel{}, err
	}
	return s.repo.setParcelStatus(ctx, htxID, actor, id, status, names, s.now())
}
