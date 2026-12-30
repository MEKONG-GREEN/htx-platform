import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { AppBar, Card, Empty, fonts, LoadError, Loading, Screen, Strip } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useTeams } from '@/hooks/useStaff';
import { isManager } from '@/logic/production';

/** Danh sách tổ (G5-05, chưa có thiết kế): tên, tổ trưởng, số thành viên; chỉ Quản lý HTX thêm, sửa. */
export default function DSTo() {
  const home = useHome();
  const q = useTeams();
  const manager = isManager(home.data);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return (
    <Screen
      bar={<AppBar title={vi.team.title} sub={vi.team.sub(q.data.length)} />}
      footer={
        manager ? <Button title={vi.team.add} onPress={() => router.push('/SuaTo')} /> : undefined
      }
    >
      {manager ? null : <Strip text={vi.team.managerOnly} />}
      {q.data.length === 0 ? (
        <Empty text={vi.team.empty} />
      ) : (
        <Card style={styles.list}>
          {q.data.map((t, i) => (
            <Pressable
              key={t.id}
              accessibilityRole="button"
              disabled={!manager}
              onPress={() => router.push({ pathname: '/SuaTo', params: { id: t.id } })}
              style={({ pressed }) => [styles.row, i > 0 && styles.line, pressed && styles.pressed]}
            >
              <View style={styles.text}>
                <Text style={styles.title}>{t.name}</Text>
                <Text style={styles.sub}>
                  {vi.team.row(t.leader?.fullName ?? null, t.members.length)}
                </Text>
              </View>
              {manager ? <Icon name="chevron" size={20} color={color.textMuted} /> : null}
            </Pressable>
          ))}
        </Card>
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  list: { gap: 0, paddingVertical: space[1] },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 64,
    paddingVertical: 10,
  },
  line: { borderTopWidth: 1, borderTopColor: color.divider },
  pressed: { opacity: 0.7 },
  text: { flex: 1, gap: 2 },
  title: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
