import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, Text, View } from 'react-native';
import type { PlanDetail, PlanParcelInput } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { RangeCalendar, s } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { usePlan, useRemovePlan, useUpdatePlan } from '@/hooks/useProduction';
import { fieldErrors, parseArea } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canWrite, dmy, normalizeQty, seasonName, sumParcels } from '@/logic/production';

/**
 * Sửa cây trong kế hoạch (FN-14 luồng phụ, AC-03): đã có nhật ký thì chỉ sửa thời gian; chưa có thì sửa được diện tích
 * trên thửa, sản lượng dự kiến hoặc bỏ khỏi kế hoạch. Kế hoạch đã chốt thì chỉ xem.
 */
export default function SuaVuKeHoach() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = usePlan(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <EditPlan key={q.data.plan.id} d={q.data} />;
}

function EditPlan({ d }: { d: PlanDetail }) {
  const home = useHome();
  const update = useUpdatePlan();
  const remove = useRemovePlan();
  const [range, setRange] = useState({ from: d.plan.startsOn, to: d.plan.endsOn });
  const [parcels, setParcels] = useState<PlanParcelInput[]>(() =>
    d.parcels.map((p) => ({ parcelId: p.parcelId, areaHa: p.areaHa })),
  );
  const [yieldQty, setYield] = useState(d.plan.expectedYield);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [queued, setQueued] = useState(false);
  const p = d.plan;
  const closed = p.status === 'closed';
  const edit = canWrite(home.data?.modules, 'plan') && !closed;
  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(Object.keys(f).length > 0 ? f : { _: loginErrorText(e) });
  };
  const save = () => {
    const e: Record<string, string> = {};
    if (!range.from || !range.to) e.endsOn = vi.plan.err.range;
    parcels.forEach((x, i) => {
      if ((parseArea(x.areaHa) ?? 0n) <= 0n) e[`parcels[${i}].areaHa`] = vi.plan.err.area;
    });
    if ((parseArea(yieldQty) ?? 0n) <= 0n) e.expectedYield = vi.plan.err.yield;
    setErrors(e);
    if (Object.keys(e).length > 0) return;
    update.mutate(
      {
        id: p.id,
        body: {
          seasonId: p.seasonId,
          varietyId: p.varietyId,
          processId: p.processId,
          parcels,
          intercrop: p.intercrop,
          startsOn: range.from,
          endsOn: range.to,
          expectedYield: yieldQty,
        },
      },
      {
        onError,
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(true);
          else router.back();
        },
      },
    );
  };
  const askRemove = () =>
    Alert.alert(vi.plan.remove, vi.plan.planRow(p.cropName, p.varietyName), [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.plan.remove,
        style: 'destructive',
        onPress: () => remove.mutate(p.id, { onError, onSuccess: () => router.back() }),
      },
    ]);
  const n = Object.keys(errors).length;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.plan.editTitle}
          sub={vi.plan.editSub(
            seasonName(p.seasonKind, p.seasonYear),
            formatArea(d.landFree.freeHa),
          )}
        />
      }
      footer={
        edit ? (
          <View style={{ gap: space[2] }}>
            <Button
              title={vi.plan.saveChanges}
              onPress={save}
              loading={update.isPending}
              disabled={queued}
            />
            {!d.hasDiary ? <LinkButton danger title={vi.plan.remove} onPress={askRemove} /> : null}
          </View>
        ) : undefined
      }
    >
      {n > 0 ? <ErrorBanner text={errors._ ?? vi.form.errorCountSave(n)} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {closed ? <Strip text={vi.diary.closedNote} /> : null}
      {d.hasDiary ? <Strip text={vi.plan.hasDiaryStrip(p.cropName, formatArea(p.areaHa))} /> : null}
      <Card style={{ gap: space[1] }}>
        <Text style={s.strong}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
        <Text style={s.muted}>{vi.plan.processSteps(p.processCode, p.stepCount)}</Text>
      </Card>
      <SectionLabel text={vi.plan.time} />
      {edit ? (
        <RangeCalendar
          from={range.from}
          to={range.to}
          onChange={(from, to) => setRange({ from, to })}
        />
      ) : null}
      <Text style={s.muted}>
        {range.from ? dmy(range.from) : '—'} → {range.to ? dmy(range.to) : '—'}
      </Text>
      {errors.endsOn || errors.startsOn ? (
        <ErrorBanner title={vi.plan.time} text={errors.endsOn ?? errors.startsOn ?? ''} />
      ) : null}
      <SectionLabel text={vi.plan.parcels} />
      {d.parcels.map((x, i) => (
        <TextField
          key={x.parcelId}
          label={vi.plan.parcelArea(x.code, x.name, formatArea(x.areaHa))}
          keyboardType="decimal-pad"
          editable={edit && !d.hasDiary}
          value={parcels[i]?.areaHa ?? ''}
          onChangeText={(t) =>
            setParcels(parcels.map((c, j) => (j === i ? { ...c, areaHa: normalizeQty(t) } : c)))
          }
          error={errors[`parcels[${i}].areaHa`]}
        />
      ))}
      <TextField
        label={vi.plan.area}
        value={formatArea(sumParcels(parcels))}
        editable={false}
        error={errors.parcels}
      />
      <TextField
        label={vi.plan.expectedYield}
        keyboardType="decimal-pad"
        editable={edit && !d.hasDiary}
        value={yieldQty}
        onChangeText={(t) => setYield(normalizeQty(t))}
        error={errors.expectedYield}
        right={<Text style={s.muted}>{vi.catalog.yieldUnit[p.yieldUnit]}</Text>}
      />
      <TextField
        label={vi.plan.processAdmin}
        value={vi.plan.processCode(p.processCode, p.processVersion)}
        editable={false}
      />
      {edit ? <Text style={s.muted}>{vi.plan.removeNote}</Text> : null}
    </Screen>
  );
}
