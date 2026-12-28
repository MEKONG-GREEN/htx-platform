import { Redirect, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import type { ModuleKey } from '@htx/api-client';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { moduleAccess } from '@/logic/home';

/**
 * Cửa vào module từ lưới, thanh dưới, thông báo hoặc đường dẫn. Không đủ quyền thì sang KhongCoQuyen trước khi gọi
 * dữ liệu module (FN-28 AC-02). Kế hoạch, nhật ký sang màn G4; dịch vụ, bán hàng, QR sang màn G6; giao việc, liên kết HTX sang màn G7.
 */
export default function ModuleEntry() {
  const { module } = useLocalSearchParams<{ module: string }>();
  const home = useHome();
  if (home.isPending) return <Loading />;
  if (home.isLoadingError)
    return <LoadError error={home.error} onRetry={() => void home.refetch()} />;
  if (moduleAccess(home.data, module) !== 'ok') {
    return <Redirect href={{ pathname: '/KhongCoQuyen', params: { module } }} />;
  }
  if (module === 'plan') return <Redirect href="/KeHoachNam" />;
  if (module === 'diary') return <Redirect href="/NKNam" />;
  if (module === 'staff') return <Redirect href="/HoXaVien" />;
  if (module === 'inventory') return <Redirect href="/TonVatTu" />;
  if (module === 'service') return <Redirect href="/DSDichVu" />;
  if (module === 'sales') return <Redirect href="/DSSanPham" />;
  if (module === 'qr') return <Redirect href="/DSLoQR" />;
  if (module === 'task') return <Redirect href="/DSGiaoViec" />;
  if (module === 'linking') return <Redirect href="/DSLienKet" />;
  if (module === 'report') return <Redirect href="/BaoCaoMenu" />;
  return (
    <Screen bar={<AppBar title={vi.home.tile[module as ModuleKey]} />}>
      <Empty text={vi.home.comingSoon} />
    </Screen>
  );
}
