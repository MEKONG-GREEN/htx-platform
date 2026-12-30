import { useLocalSearchParams } from 'expo-router';
import { IssueForm } from '@/components/IssueForm';
import { Loading } from '@/components/ui';
import { useRedo } from '@/hooks/useFailed';

/** Lập phiếu xuất (FN-19 B2–B4); trạng thái lỗi PhieuXuatLoi, xong sang PhieuXuatXong. */
export default function PhieuXuat() {
  const { materialId, redo } = useLocalSearchParams<{ materialId?: string; redo?: string }>();
  const { op, ready } = useRedo(redo);
  if (!ready) return <Loading />;
  return <IssueForm {...(materialId ? { materialId } : {})} redo={op} />;
}
