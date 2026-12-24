import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Wizard } from '@/components/production';
import {
  AppBar,
  Empty,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useDiarySeasons } from '@/hooks/useProduction';
import { dmy, seasonName } from '@/logic/production';

const tone = {
  not_planned: 'neutral',
  draft: 'warn',
  planned: 'info',
  running: 'ok',
  closed: 'neutral',
} as const;

/** Nhật ký sản xuất bước 1/3: chọn năm và vụ; mỗi vụ có số việc đến hạn, sắp tới, đã xác nhận (FN-15 B1). */
export default function NKNam() {
  const [year, setYear] = useState<number | null>(null);
  const [picked, setPicked] = useState<string | null>(null);
  const q = useDiarySeasons(year);
  if (q.isPending) return <Loading />;
  if (q.isError) {
    return (
      <LoadError
        error={q.error}
        onRetry={() => void q.refetch()}
        action={
          year === null
            ? undefined
            : { title: vi.offline.currentYear, onPress: () => setYear(null) }
        }
      />
    );
  }
  const d = q.data;
  const cur = d.items.find((x) => x.season.seasonId === picked) ?? d.items[0];
  return (
    <Screen
      bar={
        <>
          <AppBar title={vi.diary.title} sub={vi.diary.step1Sub} />
          <View style={st.wz}>
            <Wizard items={vi.diary.wizard} active={0} />
          </View>
        </>
      }
      footer={
        cur ? (
          <Button
            title={vi.diary.nextVariety}
            onPress={() =>
              router.push({ pathname: '/NKCay', params: { seasonId: cur.season.seasonId } })
            }
          />
        ) : undefined
      }
    >
      <View style={st.field}>
        <Text style={st.label}>{vi.diary.year}</Text>
        <View style={st.years}>
          {d.years.map((y) => {
            const on = y === d.year;
            return (
              <Pressable
                key={y}
                accessibilityRole="radio"
                accessibilityState={{ selected: on }}
                onPress={() => {
                  setYear(y);
                  setPicked(null);
                }}
                style={[st.year, on && st.yearOn]}
              >
                <Text style={[st.yearText, on && st.yearTextOn]}>
                  {vi.catalog.season.yearLabel(y)}
                </Text>
              </Pressable>
            );
          })}
        </View>
      </View>
      <View style={st.field}>
        <Text style={st.label}>{vi.diary.season}</Text>
        {d.items.length === 0 ? <Empty text={vi.diary.empty} /> : null}
        {d.items.map((x) => {
          const se = x.season;
          const on = se.seasonId === cur?.season.seasonId;
          return (
            <Pressable
              key={se.seasonId}
              accessibilityRole="radio"
              accessibilityState={{ selected: on }}
              onPress={() => setPicked(se.seasonId)}
              style={[st.opt, on && st.optOn]}
            >
              <View style={[st.radio, on && st.radioOn]} />
              <View style={st.optText}>
                <Text style={st.optTitle}>{seasonName(se.kind, se.year)}</Text>
                <Text style={st.optSub}>
                  {vi.diary.seasonMeta(
                    dmy(se.startsOn ?? se.standardStartsOn),
                    dmy(se.endsOn ?? se.standardEndsOn),
                    se.planCount,
                  )}
                </Text>
              </View>
              <Badge text={vi.plan.seasonStatus[se.status]} tone={tone[se.status]} />
            </Pressable>
          );
        })}
      </View>
      {cur ? (
        <View style={st.stats}>
          <View style={st.stat}>
            <Text style={[st.statN, st.statDue]}>{cur.dueCount}</Text>
            <Text style={st.statL}>{vi.diary.due}</Text>
          </View>
          <View style={st.stat}>
            <Text style={st.statN}>{cur.upcomingCount}</Text>
            <Text style={st.statL}>{vi.diary.upcoming}</Text>
          </View>
          <View style={st.stat}>
            <Text style={[st.statN, st.statOk]}>{cur.confirmedCount}</Text>
            <Text style={st.statL}>{vi.diary.confirmed}</Text>
          </View>
        </View>
      ) : null}
      <LinkButton title={vi.harvest.title} onPress={() => router.push('/DSSanLuong')} />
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
  field: { gap: space[2] },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  years: { flexDirection: 'row', gap: space[2] },
  year: {
    flex: 1,
    minHeight: 48,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  yearOn: { borderWidth: 2, borderColor: color.primary, backgroundColor: color.rowHighlight },
  yearText: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  yearTextOn: { color: color.primary },
  opt: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 64,
    borderRadius: radius.lg,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    paddingVertical: space[3],
    paddingHorizontal: 14,
  },
  optOn: { borderWidth: 2, borderColor: color.primary, backgroundColor: color.rowHighlight },
  radio: {
    width: 22,
    height: 22,
    borderRadius: radius.pill,
    borderWidth: 2,
    borderColor: color.border,
  },
  radioOn: { borderWidth: 7, borderColor: color.primary },
  optText: { flex: 1, gap: 2 },
  optTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  optSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  stats: { flexDirection: 'row', gap: space[2] },
  stat: {
    flex: 1,
    alignItems: 'center',
    padding: 10,
    borderRadius: radius.lg,
    backgroundColor: color.surface,
    ...cardShadow,
  },
  statN: { fontSize: 22, color: color.text, fontFamily: fonts.heavy },
  statDue: { color: color.danger },
  statOk: { color: color.primary },
  statL: {
    fontSize: fontSize.small,
    textAlign: 'center',
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
});
