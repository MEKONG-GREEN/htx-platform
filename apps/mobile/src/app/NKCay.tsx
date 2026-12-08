import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Badge, Chips, Progress, s, Wizard } from '@/components/production';
import { AppBar, Empty, LoadError, Loading, Screen, Strip } from '@/components/ui';
import { useDiaryPlans } from '@/hooks/useProduction';
import { filterByGroup } from '@/logic/production';

const ALL = 'all';

/** Nhật ký sản xuất bước 2/3: chọn cây, giống (mỗi giống một quy trình); lọc theo nhóm cây (FN-15 B2, G4-14). */
export default function NKCay() {
  const { seasonId } = useLocalSearchParams<{ seasonId: string }>();
  const q = useDiaryPlans(seasonId);
  const [group, setGroup] = useState<string>(ALL);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const groups = [...new Set(q.data.map((p) => p.cropGroup))];
  const plans = filterByGroup(q.data, group === ALL ? null : group);
  const label = (g: string) => (vi.catalog.cropGroup as Record<string, string>)[g] ?? g;
  return (
    <Screen bar={<AppBar title={vi.diary.title} sub={vi.diary.step2Sub} />}>
      <Wizard items={vi.diary.wizard} active={1} />
      <Strip text={vi.diary.varietyNote} />
      <Chips
        options={[
          { value: ALL, label: vi.diary.all },
          ...groups.map((g) => ({ value: g, label: label(g) })),
        ]}
        value={group}
        onChange={setGroup}
      />
      {plans.length === 0 ? <Empty text={vi.diary.empty} /> : null}
      {plans.map((p) => (
        <Pressable
          key={p.id}
          accessibilityRole="button"
          onPress={() => router.push({ pathname: '/NKVu', params: { planId: p.id } })}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.checkLabel}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
            {p.dueCount > 0 ? <Badge text={`${vi.diary.due} ${p.dueCount}`} tone="warn" /> : null}
          </View>
          <Text style={s.muted}>{vi.diary.planMeta(formatArea(p.areaHa), p.processCode)}</Text>
          <Progress value={p.stepCount > 0 ? p.doneCount / p.stepCount : 0} />
          <Text style={s.muted}>{vi.diary.progress(p.doneCount, p.stepCount)}</Text>
        </Pressable>
      ))}
    </Screen>
  );
}
