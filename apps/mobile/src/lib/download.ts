import { Directory, File, Paths } from 'expo-file-system';
import { API_URL } from './config';
import { getAccessToken, getHtxId } from './session';

/**
 * Tải tệp từ API (Excel báo cáo) về thư mục app rồi mở xem bằng trình xem của máy (Quick Look trên iOS, ứng dụng
 * mở được tệp trên Android); từ đó người dùng chia sẻ, lưu tiếp. Dùng expo-file-system có sẵn, không thêm thư viện.
 * Trả tên tệp đã lưu.
 */
export async function downloadAndOpen(path: string, name: string): Promise<string> {
  const dir = new Directory(Paths.document, 'bao-cao');
  dir.create({ idempotent: true, intermediates: true });
  const dest = new File(dir, name);
  if (dest.exists) dest.delete();
  const token = getAccessToken();
  const htxId = getHtxId();
  const file = await File.downloadFileAsync(`${API_URL}${path}`, dest, {
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(htxId ? { 'X-Htx-Id': htxId } : {}),
    },
  });
  if (await File.canPreview(file)) await File.preview(file);
  return name;
}
