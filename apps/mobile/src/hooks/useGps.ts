import * as Location from 'expo-location';
import { useState } from 'react';

/** Lấy vị trí tại chỗ (G3-02: GPS trên máy, không bản đồ). Trả vĩ độ, kinh độ dạng chuỗi 6 chữ số lẻ. */
export function useGps() {
  const [busy, setBusy] = useState(false);
  const [denied, setDenied] = useState(false);
  const get = async (): Promise<{ lat: string; lng: string } | null> => {
    setBusy(true);
    try {
      const perm = await Location.requestForegroundPermissionsAsync();
      if (perm.status !== Location.PermissionStatus.GRANTED) {
        setDenied(true);
        return null;
      }
      setDenied(false);
      const pos = await Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.High });
      // Định dạng tọa độ để gửi API (chuỗi), không dùng cho tính toán nghiệp vụ.
      return { lat: pos.coords.latitude.toFixed(6), lng: pos.coords.longitude.toFixed(6) };
    } catch {
      return null;
    } finally {
      setBusy(false);
    }
  };
  return { get, busy, denied };
}
