import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { formatArea, vi } from '@htx/shared';
import { color, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Chips, s } from '@/components/production';
import { AppBar, Card, Empty, LoadError, Loading, Screen, SectionLabel } from '@/components/ui';
import { useHome, useProfile } from '@/hooks/usePlatform';
import { usePlanYear } from '@/hooks/useProduction';
import { formatThousandths, parseArea } from '@/logic/area';
import { canWrite, plansByCrop, seasonName, timelineBar } from '@/logic/production';

const tone = {
  not_planned: 'neutral',
  draft: 'warn',
  planned: 'info',
  running: 'ok',
  closed: 'neutral',
} as const;

/** Kế hoạch sản xuất năm (FN-14 B1): dòng thời gian T11–T10 theo cây, thẻ mùa vụ có trạng thái, đất đã xếp, còn trống. */
export default function KeHoachNam() {
  const [year, setYear] = useState<number | null>(null);
  const q = usePlanYear(year);
  const home = useHome();
  const profile = useProfile();
  const edit = canWrite(home.data?.modules, 'plan');
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const d = q.data;
  const total = parseArea(d.landTotalHa) ?? 0n;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.plan.title}
          sub={vi.plan.sub(profile.data?.name ?? '', formatArea(d.landTotalHa))}
        />
      }
      footer={
        edit && d.seasons.length > 0 ? (
          <Button title={vi.plan.newSeason} onPress={() => router.push('/KHBuoc1')} />
        ) : undefined
      }
    >
      <Chips
        options={d.years.map((y) => ({ value: String(y), label: vi.catalog.season.yearLabel(y) }))}
        value={String(d.year)}
        onChange={(v) => setYear(Number(v))}
      />
      <SectionLabel text={vi.plan.timeline} />
      <Card style={{ gap: space[2] }}>
        <View style={s.row}>
          {vi.plan.months.map((m) => (
            <Text key={m} style={[s.muted, { flex: 1, textAlign: 'center' }]}>
              {m}
            </Text>
          ))}
        </View>
        {plansByCrop(d.plans).map((g) => (
          <View key={g.crop} style={{ gap: 2 }}>
            <Text style={s.strong}>{g.crop}</Text>
            <View style={{ height: 10 }}>
              {g.plans.map((p) => {
                const b = timelineBar(d.year, p.startsOn, p.endsOn);
                return (
                  <View
                    key={p.id}
                    style={{
                      position: 'absolute',
                      left: `${b.left * 100}%`,
                      width: `${b.width * 100}%`,
                      height: 10,
                      borderRadius: radius.sm,
                      backgroundColor: color.brand,
                    }}
                  />
                );
              })}
            </View>
          </View>
        ))}
      </Card>
      {d.seasons.length === 0 ? <Empty text={vi.plan.empty} /> : null}
      {d.seasons.map((se) => {
        const used = parseArea(se.usedHa) ?? 0n;
        const free = formatThousandths(total > used ? total - used : 0n);
        return (
          <Pressable
            key={se.seasonId}
            accessibilityRole="button"
            onPress={() =>
              router.push({ pathname: '/TaoVuKeHoach', params: { seasonId: se.seasonId } })
            }
            style={s.item}
          >
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={s.checkLabel}>{seasonName(se.kind, se.year)}</Text>
              <Badge text={vi.plan.seasonStatus[se.status]} tone={tone[se.status]} />
            </View>
            <Text style={s.muted}>
              {vi.plan.seasonCard(se.cropCount, formatArea(se.usedHa))} ·{' '}
              {vi.plan.freeLeft(formatArea(free))}
            </Text>
          </Pressable>
        );
      })}
    </Screen>
  );
}
