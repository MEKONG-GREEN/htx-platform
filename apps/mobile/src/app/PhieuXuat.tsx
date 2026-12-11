import { useLocalSearchParams } from 'expo-router';
import { IssueForm } from '@/components/IssueForm';

/** Lập phiếu xuất (FN-19 B2–B4); trạng thái lỗi PhieuXuatLoi, xong sang PhieuXuatXong. */
export default function PhieuXuat() {
  const { materialId } = useLocalSearchParams<{ materialId?: string }>();
  return <IssueForm {...(materialId ? { materialId } : {})} />;
}
