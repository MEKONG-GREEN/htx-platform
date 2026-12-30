import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { PlanDetail } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { Check, RangeCalendar, s, Wizard } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  fonts,
} from '@/components/ui';
import {
  useCopySources,
  useLivestockBreeds,
  usePlanYear,
  useSaveSeason,
  useVarieties,
} from '@/hooks/useProduction';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { planAmount } from '@/logic/livestock';
import { dm, dmy, seasonName } from '@/logic/production';
import { setDraft } from '@/lib/planDraft';

/** Sang năm sau (Chép từ cùng vụ năm trước). */
const nextYear = (iso: string) => `${Number(iso.slice(0, 4)) + 1}${iso.slice(4)}`;

/** Bước 1/3: chọn mùa vụ Admin tạo sẵn, khung vụ HTX trong khung chuẩn (FN-14 B2, G4-03); chép kế hoạch năm trước. */
export default function KHBuoc1() {
  const year = usePlanYear(null);
  const varieties = useVarieties();
  const breeds = useLivestockBreeds();
  const save = useSaveSeason();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [range, setRange] = useState({ from: '', to: '' });
  const [copy, setCopy] = useState(false);
  const [source, setSource] = useState<PlanDetail | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const sources = useCopySources(seasonId, copy);
  if (year.isPending) return <Loading />;
  if (year.isLoadingError) return <LoadError onRetry={() => void year.refetch()} />;
  const seasons = year.data.seasons.filter((x) => !x.seasonClosed);
  const se = seasons.find((x) => x.seasonId === seasonId);
  const choose = (id: string) => {
    const x = seasons.find((y) => y.seasonId === id);
    setSeasonId(id);
    setSource(null);
    setRange({
      from: x?.startsOn ?? x?.standardStartsOn ?? '',
      to: x?.endsOn ?? x?.standardEndsOn ?? '',
    });
  };
  const next = () => {
    const e: Record<string, string> = {};
    if (!se) e.seasonId = vi.plan.err.season;
    if (!range.from || !range.to) e.endsOn = vi.plan.err.range;
    setErrors(e);
    if (!se || Object.keys(e).length > 0) return;
    save.mutate(
      { id: se.seasonId, body: { startsOn: range.from, endsOn: range.to } },
      {
        onError: (err) => setErrors(fieldErrors(err)),
        onSuccess: () => {
          const p = source?.plan;
          setDraft({
            id: Crypto.randomUUID(),
            seasonId: se.seasonId,
            frameFrom: range.from,
            frameTo: range.to,
            kind: p?.kind ?? 'crop',
            variety: (p && varieties.data?.find((v) => v.id === p.varietyId)) ?? null,
            breed: (p && breeds.data?.find((b) => b.id === p.livestockBreedId)) ?? null,
            members: source
              ? source.members.map((x) => ({
                  staffId: x.staffId,
                  areaHa: p?.kind === 'livestock' ? '' : x.areaHa,
                  headCount: x.headCount ? String(x.headCount) : '',
                }))
              : [],
            startsOn: p ? nextYear(p.startsOn) : range.from,
            endsOn: p ? nextYear(p.endsOn) : range.to,
            expectedYield: p?.expectedYield ?? '',
            processId: p?.processId ?? null,
            copiedFromId: p?.id ?? null,
          });
          router.push('/KHBuoc2');
        },
      },
    );
  };
  const n = Object.keys(errors).length;
  const pickingEnd = Boolean(range.from && !range.to);
  return (
    <Screen
      bar={
        <>
          <AppBar title={vi.plan.wizardTitle} sub={vi.plan.step1Sub} />
          <View style={st.wz}>
            <Wizard items={vi.plan.wizard} active={0} />
          </View>
        </>
      }
      footer={
        <View style={st.foot}>
          <View style={st.cancel}>
            <GhostButton title={vi.common.cancel} onPress={() => router.back()} />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.plan.next} onPress={next} loading={save.isPending} />
          </View>
        </View>
      }
    >
      {n > 0 ? (
        <ErrorBanner text={Object.values(errors).join(' · ')} />
      ) : save.error ? (
        <ErrorBanner text={loginErrorText(save.error)} />
      ) : null}
      <SelectField
        label={vi.plan.season}
        required
        value={seasonId}
        options={seasons.map((x) => ({
          value: x.seasonId,
          label: `${seasonName(x.kind, x.year)} · ${vi.plan.seasonOption(dm(x.standardStartsOn), dm(x.standardEndsOn), vi.plan.seasonStatus[x.status])}`,
        }))}
        onChange={choose}
        error={errors.seasonId}
      />
      {se ? (
        <>
          <Card style={st.panel}>
            <View style={st.range}>
              <View style={[st.rangeBox, !pickingEnd && st.rangeOn]}>
                <Text style={st.rangeLabel}>{vi.plan.start}</Text>
                <Text style={st.rangeValue}>{range.from ? dmy(range.from) : '—'}</Text>
              </View>
              <View style={[st.rangeBox, pickingEnd && st.rangeOn]}>
                <Text style={st.rangeLabel}>{vi.plan.end}</Text>
                <Text style={st.rangeValue}>{range.to ? dmy(range.to) : '—'}</Text>
              </View>
            </View>
            <RangeCalendar
              from={range.from}
              to={range.to}
              standard={{ from: se.standardStartsOn, to: se.standardEndsOn }}
              onChange={(from, to) => setRange({ from, to })}
            />
            <Text style={st.note}>
              {vi.plan.standardNote(
                dm(se.standardStartsOn),
                dm(se.standardEndsOn),
                pickingEnd ? vi.plan.pickEnd : vi.plan.pickStart,
              )}
            </Text>
          </Card>
          <Card style={st.copy}>
            <Check
              label={vi.plan.copyPrev}
              sub={vi.plan.copyPrevHint}
              checked={copy}
              onPress={() => setCopy((c) => !c)}
            />
          </Card>
          {copy ? (
            <View style={{ gap: space[2] }}>
              <SectionLabel text={vi.plan.copyPick} />
              {sources.isPending ? <Loading /> : null}
              {sources.data?.length === 0 ? <Text style={s.muted}>{vi.plan.copyNone}</Text> : null}
              {sources.data?.map((x) => (
                <Pressable
                  key={x.plan.id}
                  accessibilityRole="radio"
                  accessibilityState={{ selected: source?.plan.id === x.plan.id }}
                  onPress={() => setSource(x)}
                  style={[s.item, source?.plan.id === x.plan.id && s.itemOn]}
                >
                  <Text style={s.strong}>
                    {vi.plan.planRow(x.plan.cropName, x.plan.varietyName)}
                  </Text>
                  <Text style={s.muted}>
                    {planAmount(x.plan)} · {x.members.map((m) => m.fullName).join(', ')}
                  </Text>
                </Pressable>
              ))}
            </View>
          ) : null}
        </>
      ) : null}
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
  foot: { flexDirection: 'row', gap: space[2] },
  cancel: { width: 110 },
  panel: { gap: space[2] },
  range: { flexDirection: 'row', gap: space[2] },
  rangeBox: {
    flex: 1,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    paddingVertical: 6,
    paddingHorizontal: 10,
  },
  rangeOn: { borderWidth: 2, borderColor: color.primary },
  rangeLabel: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  rangeValue: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  note: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  copy: { paddingVertical: space[1] },
});
