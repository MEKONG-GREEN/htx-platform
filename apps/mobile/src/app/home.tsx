import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { MODULES, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { pendingCount } from '@/lib/outbox';
import { clearSession, loadSession } from '@/lib/session';

export default function HomeScreen() {
  const session = useQuery({ queryKey: ['session'], queryFn: loadSession });
  const pending = useQuery({ queryKey: ['outbox', 'pending'], queryFn: pendingCount });

  const signOut = async () => {
    await clearSession();
    router.replace('/login');
  };

  const htx = session.data?.memberships.find((m) => m.htxId === session.data?.htxId);
  const modules = MODULES.filter((m) => htx?.permissions[m]);

  return (
    <SafeAreaView style={styles.safe}>
      <View style={styles.bar}>
        <View style={{ flex: 1 }}>
          <Text style={styles.title}>{htx?.htxName ?? vi.auth.chooseHtx}</Text>
          <Text style={styles.sub}>
            {session.data?.user.fullName}
            {htx ? ` · ${vi.position[htx.position]}` : ''}
          </Text>
        </View>
        <Pressable accessibilityRole="button" onPress={signOut} style={styles.signOut}>
          <Text style={styles.signOutText}>{vi.auth.signOut}</Text>
        </Pressable>
      </View>
      {(pending.data ?? 0) > 0 ? (
        <Text style={styles.pending}>
          {vi.common.offlinePending}: {pending.data}
        </Text>
      ) : null}
      <FlatList
        contentContainerStyle={styles.list}
        data={modules}
        keyExtractor={(m) => m}
        ListEmptyComponent={<Text style={styles.sub}>{vi.common.empty}</Text>}
        renderItem={({ item }) => (
          <View style={styles.card}>
            <Text style={styles.cardTitle}>{vi.module[item]}</Text>
            <Text style={styles.sub}>{vi.permission[htx?.permissions[item] ?? 'none']}</Text>
          </View>
        )}
      />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  bar: {
    minHeight: size.appBarHeight,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: space[4],
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  title: { fontSize: fontSize.title, color: color.text, fontFamily: 'BeVietnamPro_800ExtraBold' },
  sub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: 'BeVietnamPro_400Regular' },
  signOut: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[2] },
  signOutText: {
    color: color.primary,
    fontSize: fontSize.small,
    fontFamily: 'BeVietnamPro_700Bold',
  },
  pending: {
    margin: space[4],
    marginBottom: 0,
    padding: space[3],
    borderRadius: radius.md,
    backgroundColor: color.warningSoft,
    color: color.warning,
    fontFamily: 'BeVietnamPro_700Bold',
  },
  list: { padding: space[4], gap: space[3] },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    minHeight: 56,
    gap: 2,
  },
  cardTitle: { fontSize: fontSize.body, color: color.text, fontFamily: 'BeVietnamPro_700Bold' },
});
