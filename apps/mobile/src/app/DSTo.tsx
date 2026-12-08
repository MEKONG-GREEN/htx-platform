import { router } from 'expo-router';
import { Pressable, Text } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { s } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useTeams } from '@/hooks/useStaff';
import { isManager } from '@/logic/production';

/** Danh sách tổ (G5-05, chưa có thiết kế): tên, tổ trưởng, số thành viên; chỉ Quản lý HTX thêm, sửa. */
export default function DSTo() {
  const home = useHome();
  const q = useTeams();
  const manager = isManager(home.data);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return (
    <Screen
      bar={<AppBar title={vi.team.title} sub={vi.team.sub(q.data.length)} />}
      footer={
        manager ? <Button title={vi.team.add} onPress={() => router.push('/SuaTo')} /> : undefined
      }
    >
      {manager ? null : <Strip text={vi.team.managerOnly} />}
      {q.data.length === 0 ? <Empty text={vi.team.empty} /> : null}
      {q.data.map((t) => (
        <Pressable
          key={t.id}
          accessibilityRole="button"
          disabled={!manager}
          onPress={() => router.push({ pathname: '/SuaTo', params: { id: t.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <Text style={s.checkLabel}>{t.name}</Text>
          <Text style={s.muted}>{vi.team.row(t.leader?.fullName ?? null, t.members.length)}</Text>
        </Pressable>
      ))}
    </Screen>
  );
}
