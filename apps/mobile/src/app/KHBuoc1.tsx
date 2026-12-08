import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { PlanDetail } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { Check, RangeCalendar, s, Wizard } from '@/components/production';
import {
  AppBar,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { useCopySources, usePlanYear, useSaveSeason, useVarieties } from '@/hooks/useProduction';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dm, dmy, seasonName } from '@/logic/production';
import { setDraft } from '@/lib/planDraft';

/** Sang năm sau (Chép từ cùng vụ năm trước). */
const nextYear = (iso: string) => `${Number(iso.slice(0, 4)) + 1}${iso.slice(4)}`;

/** Bước 1/3: chọn mùa vụ Admin tạo sẵn, khung vụ HTX trong khung chuẩn (FN-14 B2, G4-03); chép kế hoạch năm trước. */
export default function KHBuoc1() {
  const year = usePlanYear(null);
  const varieties = useVarieties();
  const save = useSaveSeason();
  const [seasonId, setSeasonId] = useState<string | null>(null);
  const [range, setRange] = useState({ from: '', to: '' });
  const [copy, setCopy] = useState(false);
  const [source, setSource] = useState<PlanDetail | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const sources = useCopySources(seasonId, copy);
  if (year.isPending) return <Loading />;
  if (year.isError) return <LoadError onRetry={() => void year.refetch()} />;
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
            variety: (p && varieties.data?.find((v) => v.id === p.varietyId)) ?? null,
            parcels: source
              ? source.parcels.map((x) => ({ parcelId: x.parcelId, areaHa: x.areaHa }))
              : [],
            intercrop: p?.intercrop ?? false,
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
  return (
    <Screen
      bar={<AppBar title={vi.plan.wizardTitle} sub={vi.plan.step1Sub} />}
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ width: 96 }}>
            <GhostButton title={vi.common.cancel} onPress={() => router.back()} />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.plan.next} onPress={next} loading={save.isPending} />
          </View>
        </View>
      }
    >
      <Wizard items={vi.plan.wizard} active={0} />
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
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>
              {vi.plan.start} {range.from ? dmy(range.from) : '—'}
            </Text>
            <Text style={s.muted}>
              {vi.plan.end} {range.to ? dmy(range.to) : '—'}
            </Text>
          </View>
          <RangeCalendar
            from={range.from}
            to={range.to}
            standard={{ from: se.standardStartsOn, to: se.standardEndsOn }}
            onChange={(from, to) => setRange({ from, to })}
          />
          <Text style={s.muted}>
            {vi.plan.standardNote(
              dm(se.standardStartsOn),
              dm(se.standardEndsOn),
              range.from && !range.to ? vi.plan.pickEnd : vi.plan.pickStart,
            )}
          </Text>
          <Check
            label={vi.plan.copyPrev}
            sub={vi.plan.copyPrevHint}
            checked={copy}
            onPress={() => setCopy((c) => !c)}
          />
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
                    {formatArea(x.plan.areaHa)} · {x.parcels.map((p) => p.code).join(', ')}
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
