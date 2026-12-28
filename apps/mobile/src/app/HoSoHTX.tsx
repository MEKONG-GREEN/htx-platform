import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { formatArea, formatDate, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import {
  AppBar,
  Card,
  cardShadow,
  Empty,
  fonts,
  KV,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { Icon } from '@/components/icons';
import { useLandHistory, useProfile } from '@/hooks/usePlatform';

/** Artboard HoSoHTX (FN-12 B6). Nút "Sửa" chỉ hiện với Quản lý HTX (BR-02, AC-03). */
export default function HoSoHTX() {
  const profile = useProfile();
  const history = useLandHistory();
  if (profile.isPending) return <Loading />;
  if (profile.isLoadingError) return <LoadError onRetry={() => void profile.refetch()} />;
  const p = profile.data;

  return (
    <Screen
      bar={
        <AppBar
          title={vi.profile.title}
          sub={vi.profile.sub(p.registrationNo ?? '', formatDate(p.createdAt))}
          right={
            p.canEdit ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => router.push('/KhaiBaoHTX')}
                style={styles.edit}
              >
                <Text style={styles.editText}>{vi.profile.edit}</Text>
              </Pressable>
            ) : null
          }
        />
      }
    >
      {!p.declaredAt ? (
        <Card>
          <Empty text={vi.profile.notDeclared} />
          {p.canEdit ? (
            <Button title={vi.profile.declareNow} onPress={() => router.push('/KhaiBaoHTX')} />
          ) : null}
        </Card>
      ) : null}
      <Card style={styles.idCard}>
        <Text style={styles.name}>{p.name}</Text>
        <Text style={styles.muted}>{p.address}</Text>
        {p.representative ? (
          <View style={styles.rep}>
            <View style={styles.avatar}>
              <Text style={styles.avatarText}>{initials(p.representative)}</Text>
            </View>
            <View style={{ flex: 1 }}>
              <Text style={styles.repName}>{p.representative}</Text>
              <Text style={styles.caption}>
                {vi.profile.representativeLine(p.representativePhone ?? '')}
              </Text>
            </View>
          </View>
        ) : null}
      </Card>
      <View style={styles.stats}>
        <Stat value={formatArea(p.totalAreaHa)} label={vi.profile.totalArea} />
        <Stat
          value={
            p.householdCount != null ? vi.profile.householdsValue(p.householdCount) : vi.admin.none
          }
          label={vi.profile.households}
        />
      </View>
      {p.areas.length > 0 ? (
        <>
          <SectionLabel text={vi.declare.areaTitle} />
          <KV rows={p.areas.map((a) => [a.cropName, formatArea(a.areaHa)])} />
        </>
      ) : null}
      <Card style={styles.links}>
        <LinkRow
          title={vi.report.menu.stats.title}
          sub={vi.report.menu.stats.sub}
          onPress={() => router.push('/ThongKeVu')}
        />
      </Card>
      <Card style={{ gap: space[2] }}>
        <SectionLabel text={vi.profile.history} />
        {history.isPending ? <Loading /> : null}
        {history.isError ? <LoadError onRetry={() => void history.refetch()} /> : null}
        {history.data?.length === 0 ? <Empty /> : null}
        {history.data?.map((h) => (
          <View key={h.id} style={styles.hist}>
            <Text style={styles.strong}>{formatArea(h.totalHa)}</Text>
            <Text style={styles.muted}>
              {vi.profile.historyItem(formatDate(h.effectiveOn), h.createdByName)}
            </Text>
          </View>
        ))}
      </Card>
    </Screen>
  );
}

/** Chữ viết tắt người đại diện: chữ đầu của từ đầu và từ cuối ("Trần Văn Hùng" thành "TH"). */
function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return '';
  const first = words[0]?.charAt(0) ?? '';
  const last = words.length > 1 ? (words.at(-1)?.charAt(0) ?? '') : '';
  return (first + last).toUpperCase();
}

function Stat({ value, label }: { value: string; label: string }) {
  return (
    <View style={styles.stat}>
      <Text style={styles.statValue}>{value}</Text>
      <Text style={styles.caption}>{label}</Text>
    </View>
  );
}

/** Dòng liên kết (.lk): tiêu đề đậm, dòng phụ, mũi tên xám; `line` vẽ vạch ngăn phía trên. */
function LinkRow({
  title,
  sub,
  line = false,
  onPress,
}: {
  title: string;
  sub: string;
  line?: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [styles.lk, line && styles.lkLine, pressed && styles.pressed]}
    >
      <View style={{ flex: 1, gap: 2 }}>
        <Text style={styles.lkTitle}>{title}</Text>
        <Text style={styles.caption}>{sub}</Text>
      </View>
      <Icon name="chevron" size={20} color={color.textMuted} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  edit: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[3] },
  editText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.bold },
  idCard: { paddingVertical: space[3], gap: space[1] },
  name: { fontSize: 20, letterSpacing: -0.4, color: color.text, fontFamily: fonts.bold },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  caption: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  strong: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  rep: {
    flexDirection: 'row',
    gap: 10,
    alignItems: 'center',
    marginTop: 6,
    paddingTop: 10,
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  avatar: {
    width: 40,
    height: 40,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.heavy },
  repName: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  stats: { flexDirection: 'row', gap: 10 },
  stat: {
    flex: 1,
    gap: 2,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    ...cardShadow,
  },
  statValue: { fontSize: 22, letterSpacing: -0.4, color: color.text, fontFamily: fonts.heavy },
  links: { gap: 0, paddingVertical: space[1] },
  lk: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 56,
    paddingVertical: space[2],
  },
  lkLine: { borderTopWidth: 1, borderTopColor: color.divider },
  lkTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  pressed: { opacity: 0.7 },
  hist: { borderTopWidth: 1, borderTopColor: color.divider, paddingTop: space[2], gap: 2 },
});
