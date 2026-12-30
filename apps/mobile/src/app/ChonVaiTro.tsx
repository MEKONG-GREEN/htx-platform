import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Redirect, router, useLocalSearchParams } from 'expo-router';
import { useEffect, useRef, useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import Svg, { Circle, Path } from 'react-native-svg';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { fonts, LinkButton, LoadError, Loading } from '@/components/ui';
import { submit } from '@/lib/outbox';
import { unsentCount } from '@/lib/unsent';
import { loadSession, setRoleChosen, signOut } from '@/lib/session';
import { onlyRole, roleCards, type RoleCard } from '@/logic/auth';

/** Còn dữ liệu chưa lên máy chủ thì hỏi trước khi đăng xuất; đọc hàng đợi lỗi thì vẫn cho đăng xuất. */
async function askSignOut(leave: () => void): Promise<void> {
  const n = await unsentCount().catch(() => 0);
  if (n === 0) return leave();
  Alert.alert(vi.offline.signOutTitle, vi.offline.signOutBody(n), [
    { text: vi.common.cancel, style: 'cancel' },
    { text: vi.chooseRole.signOut, style: 'destructive', onPress: leave },
  ]);
}

/**
 * Artboard ChonVaiTro (FN-11): thẻ vai trò được gán (ô biểu tượng, tên vai trò, "Lần trước", HTX). Tài khoản chỉ
 * có một vai trò thì vào thẳng trang chủ, trừ khi mở từ trang chủ để đổi vai trò (`manual=1`).
 */
export default function ChonVaiTro() {
  const { manual } = useLocalSearchParams<{ manual?: string }>();
  const session = useQuery({ queryKey: ['session'], queryFn: loadSession });
  const qc = useQueryClient();
  const auto = useRef(false);
  const [failed, setFailed] = useState(false);
  const cards = session.data ? roleCards(session.data.memberships) : [];
  const single = manual === '1' ? null : onlyRole(cards);

  // Lưu lựa chọn lỗi (SecureStore) hoặc HTX không còn trong phiên: báo lỗi, bấm thử lại chứ không treo ở màn tải.
  const choose = async (c: RoleCard) => {
    if (!c.membership) return;
    const htxId = c.membership.htxId;
    const before = session.data?.htxId;
    try {
      const saved = await setRoleChosen(htxId);
      if (saved?.htxId !== htxId) throw new Error('role not saved');
      // Ghi "Lần trước" (FN-11 B1); mất mạng thì outbox gửi sau, không chặn vào trang chủ.
      void submit({ htxId, method: 'PUT', path: '/v1/me/last-role', body: { htxId } }).catch(
        () => undefined,
      );
      // Đổi HTX: bỏ hẳn dữ liệu HTX cũ đang giữ, kẻo mất mạng thì màn hình dùng tên, quyền của HTX cũ. Không chờ tải
      // lại, để sóng yếu không giữ người dùng ở màn này.
      if (htxId !== before) {
        void qc.resetQueries({ predicate: (q) => q.queryKey[0] !== 'session' });
        void qc.invalidateQueries({ queryKey: ['session'] });
      } else void qc.invalidateQueries();
      router.replace('/TrangChu');
    } catch {
      setFailed(true);
    }
  };

  const leave = () =>
    void signOut()
      .then(() => {
        qc.clear();
        router.replace('/Main');
      })
      .catch(() => setFailed(true));

  useEffect(() => {
    if (single && !auto.current) {
      auto.current = true;
      void choose(single);
    }
  });

  if (session.isLoadingError) return <LoadError onRetry={() => void session.refetch()} />;
  // Không còn phiên (đã đăng xuất, hết hạn): về màn đăng nhập.
  if (session.isSuccess && !session.data) return <Redirect href="/Main" />;
  if (failed) {
    return (
      <LoadError
        onRetry={() => {
          auto.current = false;
          setFailed(false);
          void session.refetch();
        }}
      />
    );
  }
  if (!session.data || single) return <Loading />;
  const s = session.data;
  const assigned = cards.filter((c) => c.membership);

  return (
    <SafeAreaView style={styles.safe} edges={['top', 'bottom']}>
      <View style={styles.head}>
        <Text style={styles.hello}>{vi.chooseRole.hello(s.user.fullName)}</Text>
        <Text accessibilityRole="header" style={styles.title}>
          {vi.chooseRole.title}
        </Text>
        <Text style={styles.sub}>
          {assigned.length > 0
            ? vi.chooseRole.assigned(assigned.map((c) => c.label).join(', '))
            : vi.chooseRole.noneAssigned}
        </Text>
      </View>
      <View style={styles.list}>
        {assigned.map((c) => (
          <Pressable
            key={c.role}
            accessibilityRole="button"
            accessibilityLabel={[c.label, c.last ? vi.chooseRole.last : '', c.sub ?? '']
              .filter(Boolean)
              .join(', ')}
            onPress={() => void choose(c)}
            style={({ pressed }) => [
              styles.card,
              c.last && styles.cardLast,
              pressed && styles.pressed,
            ]}
          >
            <View style={styles.icon}>
              <RoleIcon role={c.role} />
            </View>
            <View style={{ flex: 1, gap: 2 }}>
              <View style={{ flexDirection: 'row', alignItems: 'center', gap: space[2] }}>
                <Text style={styles.role}>{c.label}</Text>
                {c.last ? (
                  <View style={styles.badge}>
                    <Text style={styles.badgeText}>{vi.chooseRole.last}</Text>
                  </View>
                ) : null}
              </View>
              {c.sub ? <Text style={styles.cardSub}>{c.sub}</Text> : null}
            </View>
            <Svg width={22} height={22} viewBox="0 0 24 24" fill="none">
              <Path
                d="M9 5l7 7-7 7"
                stroke={color.textMuted}
                strokeWidth={1.8}
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </Svg>
          </Pressable>
        ))}
      </View>
      <View style={styles.foot}>
        <LinkButton title={vi.chooseRole.signOut} onPress={() => void askSignOut(leave)} />
      </View>
    </SafeAreaView>
  );
}

/** Quản lý HTX: nhóm người; Cán bộ HTX: một người. */
function RoleIcon({ role }: { role: RoleCard['role'] }) {
  const p = {
    stroke: color.primary,
    strokeWidth: 1.8,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
  };
  return (
    <Svg width={24} height={24} viewBox="0 0 24 24" fill="none">
      {role === 'manager' ? (
        <>
          <Circle cx={9} cy={8} r={3.5} {...p} />
          <Path d="M2.5 20c.8-3.5 3.3-5.5 6.5-5.5s5.7 2 6.5 5.5" {...p} />
          <Path d="M16 4.5a3.5 3.5 0 0 1 0 7M18 14.8c1.8.8 3 2.5 3.5 5.2" {...p} />
        </>
      ) : (
        <>
          <Circle cx={12} cy={8} r={3.5} {...p} />
          <Path d="M5 20c.8-3.5 3.5-5.5 7-5.5s6.2 2 7 5.5" {...p} />
        </>
      )}
    </Svg>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  head: { paddingTop: space[8], paddingHorizontal: space[6], paddingBottom: space[3], gap: 6 },
  hello: {
    fontSize: fontSize.caption,
    color: color.primary,
    fontFamily: fonts.bold,
    letterSpacing: 1.6,
  },
  title: { fontSize: 28, lineHeight: 34, color: color.text, fontFamily: fonts.heavy },
  sub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  list: { flex: 1, paddingHorizontal: space[4], paddingTop: space[2], gap: 10 },
  card: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 14,
    minHeight: 76,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    borderWidth: 1,
    borderColor: color.primaryBorder,
    paddingHorizontal: space[4],
    paddingVertical: 14,
  },
  cardLast: { borderWidth: 2, borderColor: color.brand },
  pressed: { opacity: 0.85 },
  icon: {
    width: 48,
    height: 48,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  role: { fontSize: 17, color: color.text, fontFamily: fonts.heavy },
  cardSub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  badge: {
    backgroundColor: color.successSoft,
    borderRadius: radius.sm,
    paddingHorizontal: 9,
    paddingVertical: 2,
  },
  badgeText: { fontSize: fontSize.caption, color: color.primary, fontFamily: fonts.bold },
  foot: {
    alignItems: 'center',
    paddingHorizontal: space[6],
    paddingTop: space[3],
    paddingBottom: space[6],
  },
});
