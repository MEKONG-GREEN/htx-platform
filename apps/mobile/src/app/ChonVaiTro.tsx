import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { fonts, LinkButton, Loading, Screen } from '@/components/ui';
import { submit } from '@/lib/outbox';
import { loadSession, setRoleChosen, signOut } from '@/lib/session';
import { roleCards, type RoleCard } from '@/logic/auth';

/** Artboard ChonVaiTro (FN-11): vai trò được gán chọn được; vai trò chưa gán hiện cảnh báo (AC-01). */
export default function ChonVaiTro() {
  const session = useQuery({ queryKey: ['session'], queryFn: loadSession });
  const qc = useQueryClient();
  const [warn, setWarn] = useState<string | null>(null);
  if (!session.data) return <Loading />;
  const s = session.data;
  const cards = roleCards(s.memberships);
  const assigned = cards.filter((c) => c.membership);

  const choose = async (c: RoleCard) => {
    if (!c.membership) {
      setWarn(c.label);
      return;
    }
    const htxId = c.membership.htxId;
    await setRoleChosen(htxId);
    // Ghi "Lần trước" (FN-11 B1); mất mạng thì outbox gửi sau, không chặn vào trang chủ.
    void submit({ htxId, method: 'PUT', path: '/v1/me/last-role', body: { htxId } }).catch(
      () => undefined,
    );
    await qc.invalidateQueries();
    router.replace('/TrangChu');
  };

  return (
    <Screen>
      <View style={{ gap: space[1], paddingTop: space[6] }}>
        <Text style={styles.hello}>{vi.chooseRole.hello(s.user.fullName)}</Text>
        <Text style={styles.title}>{vi.chooseRole.title}</Text>
        <Text style={styles.sub}>
          {assigned.length > 0
            ? vi.chooseRole.assigned(assigned.map((c) => c.label).join(', '))
            : vi.chooseRole.noneAssigned}
        </Text>
      </View>
      {cards.map((c) => (
        <Pressable
          key={c.role}
          accessibilityRole="button"
          onPress={() => void choose(c)}
          style={[styles.card, c.membership ? styles.cardOn : styles.cardOff]}
        >
          <View style={{ flexDirection: 'row', alignItems: 'center', gap: space[2] }}>
            <Text style={[styles.role, !c.membership && { color: color.textMuted }]}>
              {c.label}
            </Text>
            {c.last ? (
              <View style={styles.badge}>
                <Text style={styles.badgeText}>{vi.chooseRole.last}</Text>
              </View>
            ) : null}
          </View>
          {c.sub ? <Text style={styles.sub}>{c.sub}</Text> : null}
        </Pressable>
      ))}
      {warn ? (
        <View accessibilityRole="alert" style={styles.warn}>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={styles.warnTitle}>{vi.chooseRole.notAssigned(warn)}</Text>
            <Text style={styles.warnText}>{vi.chooseRole.askAdmin}</Text>
          </View>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={vi.chooseRole.closeWarning}
            onPress={() => setWarn(null)}
            style={styles.close}
          >
            <Text style={styles.warnTitle}>×</Text>
          </Pressable>
        </View>
      ) : null}
      <View style={{ alignItems: 'center' }}>
        <LinkButton
          title={vi.chooseRole.signOut}
          onPress={() => void signOut().then(() => router.replace('/Main'))}
        />
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  hello: {
    fontSize: fontSize.caption,
    color: color.primary,
    fontFamily: fonts.bold,
    letterSpacing: 1,
  },
  title: { fontSize: fontSize.heading, color: color.text, fontFamily: fonts.heavy },
  sub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    gap: space[1],
    minHeight: 72,
  },
  cardOn: { borderWidth: 2, borderColor: color.primary },
  cardOff: { borderWidth: 1, borderColor: color.border },
  role: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  badge: {
    backgroundColor: color.primarySoft,
    borderRadius: radius.pill,
    paddingHorizontal: space[2],
    paddingVertical: 2,
  },
  badgeText: { fontSize: fontSize.caption, color: color.primary, fontFamily: fonts.bold },
  warn: {
    flexDirection: 'row',
    gap: space[2],
    backgroundColor: color.warningSoft,
    borderRadius: radius.md,
    padding: space[3],
  },
  warnTitle: { fontSize: fontSize.small, color: color.warning, fontFamily: fonts.bold },
  warnText: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  close: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
});
