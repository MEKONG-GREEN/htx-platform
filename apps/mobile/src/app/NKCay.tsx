import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Icon } from '@/components/icons';
import { Badge, Chips, Wizard } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen, cardShadow, fonts } from '@/components/ui';
import { useCropGroups } from '@/hooks/usePlatform';
import { useDiaryPlans } from '@/hooks/useProduction';
import { LIVESTOCK, planAmount } from '@/logic/livestock';
import { filterByGroup } from '@/logic/production';

const ALL = 'all';

/** Màu theo cây: viền trái thẻ và thanh tiến độ. */
const cropColors = [
  color.primary,
  color.warning,
  color.secondary,
  color.brand,
  color.textSecondary,
] as const;

/**
 * Nhật ký sản xuất bước 2/3: chọn cây, giống (mỗi giống một quy trình); lọc theo nhóm cây (FN-15 B2, G4-14), chip
 * "Vật nuôi" lọc kế hoạch vật nuôi.
 */
export default function NKCay() {
  const { seasonId } = useLocalSearchParams<{ seasonId: string }>();
  const q = useDiaryPlans(seasonId);
  const [group, setGroup] = useState<string>(ALL);
  const groupQ = useCropGroups();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  // Thứ tự, tên nhóm theo danh mục nhóm cây; chip hiện khi đã tải được danh mục.
  const used = new Set(q.data.map((p) => p.cropGroup));
  const groups = (groupQ.data ?? []).filter((g) => used.has(g.code));
  const hasLivestock = q.data.some((p) => p.kind === 'livestock');
  const crops = [...new Set(q.data.map((p) => p.cropName))];
  const plans = filterByGroup(q.data, group === ALL ? null : group);
  const tint = (crop: string) =>
    cropColors[Math.max(crops.indexOf(crop), 0) % cropColors.length] ?? color.primary;
  return (
    <Screen
      bar={
        <>
          <AppBar title={vi.diary.title} sub={vi.diary.step2Sub} />
          <View style={st.wz}>
            <Wizard items={vi.diary.wizard} active={1} />
          </View>
        </>
      }
    >
      <Text style={st.note}>{vi.diary.varietyNote}</Text>
      <Chips
        options={[
          { value: ALL, label: vi.diary.all },
          ...groups.map((g) => ({ value: g.code, label: g.name })),
          ...(hasLivestock ? [{ value: LIVESTOCK, label: vi.catalog.planKind.livestock }] : []),
        ]}
        value={group}
        onChange={setGroup}
      />
      {plans.length === 0 ? <Empty text={vi.diary.empty} /> : null}
      {plans.map((p) => {
        const c = tint(p.cropName);
        const pct = p.stepCount > 0 ? Math.round((p.doneCount / p.stepCount) * 100) : 0;
        return (
          <Pressable
            key={p.id}
            accessibilityRole="button"
            onPress={() => router.push({ pathname: '/NKVu', params: { planId: p.id } })}
            style={({ pressed }) => [st.card, { borderLeftColor: c }, pressed && st.pressed]}
          >
            <View style={st.body}>
              <View style={st.head}>
                <Text style={st.title}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
                {p.dueCount > 0 ? (
                  <Badge text={`${vi.diary.due} ${p.dueCount}`} tone="danger" />
                ) : null}
              </View>
              <Text style={st.sub}>{vi.diary.planMeta(planAmount(p), p.processCode)}</Text>
              <View style={st.track}>
                <View style={[st.fill, { width: `${pct}%`, backgroundColor: c }]} />
              </View>
              <Text style={st.sub}>{vi.diary.progress(p.doneCount, p.stepCount)}</Text>
            </View>
            <Icon name="chevron" size={20} strokeWidth={2} color={color.textMuted} />
          </Pressable>
        );
      })}
    </Screen>
  );
}

const st = StyleSheet.create({
  wz: {
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
    paddingHorizontal: space[4],
    paddingTop: space[2],
    paddingBottom: space[3],
  },
  note: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  card: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    borderLeftWidth: 4,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    ...cardShadow,
  },
  pressed: { backgroundColor: color.surfaceAlt },
  body: { flex: 1, gap: 3 },
  head: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  title: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  track: {
    height: 6,
    marginTop: 2,
    borderRadius: 3,
    backgroundColor: color.neutralSoft,
    overflow: 'hidden',
  },
  fill: { height: 6, borderRadius: 3 },
});
