import { router } from 'expo-router';
import { Text } from 'react-native';
import { formatDateTime, vi } from '@htx/shared';
import { Button } from '@/components/Button';
import {
  AppBar,
  Card,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
  styles as ui,
} from '@/components/ui';
import { useAcceptTerms, useHome, useTerms } from '@/hooks/usePlatform';
import { loginErrorText } from '@/logic/auth';

/**
 * Điều khoản chia sẻ dữ liệu (FN-12 B1, BR-05). Chưa có artboard; văn bản lấy từ API theo phiên bản (G3-05, bản
 * giữ chỗ tới khi có văn bản chính thức). Chỉ Quản lý HTX đồng ý.
 */
export default function DieuKhoan() {
  const terms = useTerms();
  const home = useHome();
  const accept = useAcceptTerms();
  if (terms.isPending) return <Loading />;
  if (terms.isLoadingError) return <LoadError onRetry={() => void terms.refetch()} />;
  const t = terms.data;
  const manager = home.data?.role === 'manager';
  const accepted = t.acceptedAt != null && t.acceptedVersion === t.version;

  const agree = () =>
    accept.mutate(
      { version: t.version },
      { onSuccess: () => router.replace(home.data?.declared ? '/TrangChu' : '/KhaiBaoHTX') },
    );

  return (
    <Screen
      bar={<AppBar title={vi.terms.title} sub={vi.terms.sub} />}
      footer={
        manager && !accepted ? (
          <Button title={vi.terms.agree} onPress={agree} loading={accept.isPending} />
        ) : undefined
      }
    >
      {accept.isError ? <ErrorBanner text={loginErrorText(accept.error)} /> : null}
      {accepted && t.acceptedAt ? (
        <Strip text={vi.terms.acceptedAt(t.version, formatDateTime(t.acceptedAt))} />
      ) : !manager ? (
        <Strip text={vi.terms.waitManager} />
      ) : null}
      <Card>
        <Text style={[ui.muted, { textAlign: 'left' }]}>{vi.terms.version(t.version)}</Text>
        <Text style={[ui.stepText]}>{t.content}</Text>
      </Card>
    </Screen>
  );
}
