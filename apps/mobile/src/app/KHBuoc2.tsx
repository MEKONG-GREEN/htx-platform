import { router } from 'expo-router';
import { useState } from 'react';
import { Text, View } from 'react-native';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { Check, RangeCalendar, s, Wizard } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  GhostButton,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useLandFree, useParcelOptions, useVarieties } from '@/hooks/useProduction';
import { parseArea } from '@/logic/area';
import {
  dmy,
  normalizeQty,
  overFree,
  selectableParcels,
  sumParcels,
  toggleParcel,
} from '@/logic/production';
import { patchDraft, usePlanDraft } from '@/lib/planDraft';

/**
 * Bước 2/3: cây, giống, thửa trồng (diện tích tự cộng, sửa được), Xen canh, lịch gieo trồng, sản lượng dự kiến;
 * hiện "Đất … còn trống" (FN-14 B3, G4-01, G4-02). Trạng thái lỗi là KHBuoc2Loi.
 */
export default function KHBuoc2() {
  const draft = usePlanDraft();
  const varieties = useVarieties();
  const [crop, setCrop] = useState<string | null>(draft?.variety?.cropId ?? null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const parcels = useParcelOptions(
    draft && draft.startsOn && draft.endsOn
      ? { seasonId: draft.seasonId, from: draft.startsOn, to: draft.endsOn }
      : null,
  );
  const firstType =
    parcels.data?.find((o) => draft?.parcels.some((c) => c.parcelId === o.id))?.landTypeId ?? '';
  const free = useLandFree(
    draft && firstType && draft.startsOn && draft.endsOn
      ? { seasonId: draft.seasonId, landTypeId: firstType, from: draft.startsOn, to: draft.endsOn }
      : null,
  );
  if (!draft) return <Empty />;
  const area = sumParcels(draft.parcels);
  const over = free.data && !draft.intercrop ? overFree(area, free.data.freeHa) : null;
  const typeName = (free.data?.landTypeName ?? '').toLowerCase();
  const crops = [...new Map((varieties.data ?? []).map((v) => [v.cropId, v.cropName])).entries()];
  const next = () => {
    const e: Record<string, string> = {};
    if (!draft.variety) e.varietyId = vi.plan.err.variety;
    if (draft.parcels.length === 0) e.parcels = vi.plan.err.parcels;
    draft.parcels.forEach((p, i) => {
      if ((parseArea(p.areaHa) ?? 0n) <= 0n) e[`parcels[${i}].areaHa`] = vi.plan.err.area;
    });
    if (!draft.startsOn || !draft.endsOn) e.endsOn = vi.plan.err.range;
    if ((parseArea(draft.expectedYield) ?? 0n) <= 0n) e.expectedYield = vi.plan.err.yield;
    if (over) e.parcels = vi.plan.overBy(formatArea(over), typeName);
    setErrors(e);
    if (Object.keys(e).length === 0) router.push('/KHBuoc3');
  };
  const n = Object.keys(errors).length;
  return (
    <Screen
      bar={<AppBar title={vi.plan.wizardTitle} sub={vi.plan.step2Sub} />}
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ width: 96 }}>
            <GhostButton title={vi.form.back} onPress={() => router.back()} />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.plan.next} onPress={next} />
          </View>
        </View>
      }
    >
      <Wizard items={vi.plan.wizard} active={1} />
      {n > 0 ? (
        <ErrorBanner
          text={over ? vi.plan.overBy(formatArea(over), typeName) : vi.form.errorCount(n)}
        />
      ) : null}
      <Strip text={vi.plan.oneVariety} />
      <SelectField
        label={vi.plan.crop}
        required
        value={crop}
        options={crops.map(([id, name]) => ({ value: id, label: name }))}
        onChange={(v) => {
          setCrop(v);
          patchDraft({ variety: null, processId: null });
        }}
      />
      <SelectField
        label={vi.plan.variety}
        required
        disabled={!crop}
        value={draft.variety?.id ?? null}
        options={(varieties.data ?? [])
          .filter((v) => v.cropId === crop)
          .map((v) => ({ value: v.id, label: v.name }))}
        onChange={(id) =>
          patchDraft({ variety: varieties.data?.find((v) => v.id === id) ?? null, processId: null })
        }
        error={errors.varietyId}
      />
      <SectionLabel text={vi.plan.schedule} />
      <RangeCalendar
        from={draft.startsOn}
        to={draft.endsOn}
        standard={{ from: draft.frameFrom, to: draft.frameTo }}
        onChange={(from, to) => patchDraft({ startsOn: from, endsOn: to })}
      />
      <Text style={s.muted}>
        {draft.startsOn ? dmy(draft.startsOn) : '—'} → {draft.endsOn ? dmy(draft.endsOn) : '—'}
      </Text>
      {errors.endsOn ? <ErrorBanner title={vi.plan.schedule} text={errors.endsOn} /> : null}
      <SectionLabel text={`${vi.plan.parcels} · ${vi.plan.parcelsHint}`} />
      {errors.parcels ? <ErrorBanner title={vi.plan.parcels} text={errors.parcels} /> : null}
      {selectableParcels(parcels.data ?? [], draft.parcels, draft.intercrop).map(
        ({ option: o, disabled, note }) => {
          const i = draft.parcels.findIndex((c) => c.parcelId === o.id);
          const chosen = draft.parcels[i];
          return (
            <View key={o.id} style={s.item}>
              <Check
                label={vi.plan.parcelArea(o.code, o.name, formatArea(o.areaHa))}
                sub={[o.landTypeName, note].filter(Boolean).join(' · ')}
                checked={chosen !== undefined}
                disabled={disabled && chosen === undefined}
                onPress={() => patchDraft({ parcels: toggleParcel(draft.parcels, o) })}
              />
              {chosen ? (
                <TextField
                  label={vi.plan.area}
                  keyboardType="decimal-pad"
                  value={chosen.areaHa}
                  onChangeText={(t) =>
                    patchDraft({
                      parcels: draft.parcels.map((c, j) =>
                        j === i ? { ...c, areaHa: normalizeQty(t) } : c,
                      ),
                    })
                  }
                  error={errors[`parcels[${i}].areaHa`]}
                />
              ) : null}
            </View>
          );
        },
      )}
      <Check
        label={vi.plan.intercrop}
        sub={vi.plan.intercropHint}
        checked={draft.intercrop}
        onPress={() => patchDraft({ intercrop: !draft.intercrop })}
      />
      <TextField
        label={vi.plan.area}
        value={formatArea(area)}
        editable={false}
        error={over ? vi.plan.overBy(formatArea(over), typeName) : undefined}
        hint={
          free.data
            ? vi.plan.freeHint(
                typeName,
                formatArea(free.data.freeHa),
                formatArea(free.data.declaredHa),
              )
            : undefined
        }
      />
      <TextField
        label={vi.plan.expectedYield}
        required
        keyboardType="decimal-pad"
        value={draft.expectedYield}
        onChangeText={(t) => patchDraft({ expectedYield: normalizeQty(t) })}
        hint={vi.plan.expectedHint}
        error={errors.expectedYield}
        right={
          draft.variety ? (
            <Text style={s.muted}>{vi.catalog.yieldUnit[draft.variety.yieldUnit]}</Text>
          ) : undefined
        }
      />
    </Screen>
  );
}
