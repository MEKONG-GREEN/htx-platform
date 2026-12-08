import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Badge, Chips, s, Wizard } from '@/components/production';
import {
  AppBar,
  Empty,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { useDiarySeasons } from '@/hooks/useProduction';
import { dmy, seasonName } from '@/logic/production';

/** Nhật ký sản xuất bước 1/3: chọn năm và vụ; mỗi vụ có số việc đến hạn, sắp tới, đã xác nhận (FN-15 B1). */
export default function NKNam() {
  const [year, setYear] = useState<number | null>(null);
  const q = useDiarySeasons(year);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const d = q.data;
  return (
    <Screen bar={<AppBar title={vi.diary.title} sub={vi.diary.step1Sub} />}>
      <Wizard items={vi.diary.wizard} active={0} />
      <SectionLabel text={vi.diary.year} />
      <Chips
        options={d.years.map((y) => ({ value: String(y), label: vi.catalog.season.yearLabel(y) }))}
        value={String(d.year)}
        onChange={(v) => setYear(Number(v))}
      />
      <SectionLabel text={vi.diary.season} />
      {d.items.length === 0 ? <Empty text={vi.diary.empty} /> : null}
      {d.items.map((x) => {
        const se = x.season;
        return (
          <Pressable
            key={se.seasonId}
            accessibilityRole="button"
            onPress={() => router.push({ pathname: '/NKCay', params: { seasonId: se.seasonId } })}
            style={[s.item, { gap: space[1] }]}
          >
            <Text style={s.checkLabel}>{seasonName(se.kind, se.year)}</Text>
            <Text style={s.muted}>
              {vi.diary.seasonMeta(
                dmy(se.startsOn ?? se.standardStartsOn),
                dmy(se.endsOn ?? se.standardEndsOn),
                se.planCount,
              )}
            </Text>
            <View style={s.row}>
              {x.dueCount > 0 ? <Badge text={`${vi.diary.due} ${x.dueCount}`} tone="warn" /> : null}
              <Badge text={`${vi.diary.upcoming} ${x.upcomingCount}`} tone="info" />
              <Badge text={`${vi.diary.confirmed} ${x.confirmedCount}`} tone="ok" />
            </View>
          </Pressable>
        );
      })}
      <LinkButton title={vi.harvest.title} onPress={() => router.push('/DSSanLuong')} />
    </Screen>
  );
}
