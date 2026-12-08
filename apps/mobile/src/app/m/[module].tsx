import { Redirect, useLocalSearchParams } from 'expo-router';
import { vi } from '@htx/shared';
import type { ModuleKey } from '@htx/api-client';
import { AppBar, Empty, LoadError, Loading, Screen } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { moduleAccess } from '@/logic/home';

/**
 * Cửa vào module từ lưới, thanh dưới, thông báo hoặc đường dẫn. Không đủ quyền thì sang KhongCoQuyen trước khi gọi
 * dữ liệu module (FN-28 AC-02). Màn của từng module làm ở G4–G7.
 */
export default function ModuleEntry() {
  const { module } = useLocalSearchParams<{ module: string }>();
  const home = useHome();
  if (home.isPending) return <Loading />;
  if (home.isError) return <LoadError onRetry={() => void home.refetch()} />;
  if (moduleAccess(home.data, module) !== 'ok') {
    return <Redirect href={{ pathname: '/KhongCoQuyen', params: { module } }} />;
  }
  return (
    <Screen bar={<AppBar title={vi.home.tile[module as ModuleKey]} />}>
      <Empty text={vi.home.comingSoon} />
    </Screen>
  );
}
