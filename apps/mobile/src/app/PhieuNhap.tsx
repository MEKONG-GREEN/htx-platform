import { useLocalSearchParams } from 'expo-router';
import { ReceiptForm } from '@/components/ReceiptForm';
import { Loading } from '@/components/ui';
import { useRedo } from '@/hooks/useFailed';

/** Lập phiếu nhập vật tư (FN-18 B2–B4); trạng thái lỗi PhieuNhapLoi, xong sang PhieuNhapXong. */
export default function PhieuNhap() {
  const { redo } = useLocalSearchParams<{ redo?: string }>();
  const { op, ready } = useRedo(redo);
  return ready ? <ReceiptForm redo={op} /> : <Loading />;
}
