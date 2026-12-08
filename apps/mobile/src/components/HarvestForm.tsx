import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, Text, View } from 'react-native';
import type { HarvestBatch, HarvestOverview, MachineUseInput } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { TextField } from './TextField';
import { DateModal, MachinesEditor } from './WorkEditor';
import { s } from './production';
import { AppBar, ErrorBanner, LinkButton, Screen, SectionLabel, Strip } from './ui';
import { useCreateHarvest, useDeleteHarvest, useUpdateHarvest } from '@/hooks/useProduction';
import { errorCount, fieldErrors, parseArea } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  dmy,
  harvestLeft,
  normalizeQty,
  quantityLabel,
  seasonName,
  showMoisture,
  todayVn,
} from '@/logic/production';

/**
 * Form ghi sản lượng ngày (KhaiBaoSanLuong) và sửa (SuaSanLuong), trạng thái lỗi SanLuongLoi (FN-16 B2–B4). Độ ẩm chỉ
 * với lúa, không bắt buộc (G4-09); kế hoạch đã chốt thì Quản lý HTX sửa kèm lý do (G4-08).
 */
export function HarvestForm({ data, batch }: { data: HarvestOverview; batch?: HarvestBatch }) {
  const p = data.plan;
  const today = todayVn();
  const create = useCreateHarvest();
  const update = useUpdateHarvest();
  const del = useDeleteHarvest();
  const [id] = useState(() => batch?.id ?? Crypto.randomUUID());
  const [date, setDate] = useState(batch?.harvestedOn ?? today);
  const [pick, setPick] = useState(false);
  const [area, setArea] = useState(batch?.areaHa ?? '');
  const [qty, setQty] = useState(batch?.quantity ?? '');
  const [moisture, setMoisture] = useState(batch?.moisturePct ?? '');
  const [machines, setMachines] = useState<MachineUseInput[]>(
    batch?.machines.map((m) => ({
      machineTypeId: m.machineTypeId,
      machineCount: m.machineCount,
      source: m.source,
      workload: m.workload,
    })) ?? [],
  );
  const [note, setNote] = useState(batch?.note ?? '');
  const [reason, setReason] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const closed = p.status === 'closed';
  const single = p.harvestMode === 'single';
  const left = harvestLeft(p.areaHa, data.harvestedHa, batch?.areaHa ?? null);
  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
  };
  const check = () => {
    const e: Record<string, string> = {};
    if ((parseArea(qty) ?? 0n) <= 0n) e.quantity = vi.common.required;
    if (single && (parseArea(area) ?? 0n) <= 0n) e.areaHa = vi.plan.err.area;
    if (closed && !reason.trim()) e.reason = vi.diary.reasonHint;
    setErrors(e);
    setBanner(Object.keys(e).length > 0 ? vi.form.errorCountSave(Object.keys(e).length) : null);
    return Object.keys(e).length === 0;
  };
  const save = () => {
    if (!check()) return;
    const body = {
      harvestedOn: date,
      quantity: normalizeQty(qty),
      machines: machines
        .filter((m) => m.machineTypeId)
        .map((m) => ({ ...m, workload: normalizeQty(m.workload) })),
      ...(area.trim() ? { areaHa: normalizeQty(area) } : {}),
      ...(showMoisture(p) && moisture.trim() ? { moisturePct: normalizeQty(moisture) } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
      ...(closed ? { reason: reason.trim() } : {}),
    };
    const done = {
      onError,
      onSuccess: (r: { status: string }) => {
        if (r.status === 'queued') {
          setQueued(true);
          return;
        }
        router.replace({
          pathname: '/SanLuongXong',
          params: {
            planId: p.id,
            qty: body.quantity,
            date,
            ...(area.trim() ? { area: body.areaHa ?? '' } : {}),
          },
        });
      },
    };
    if (batch) update.mutate({ id, body }, done);
    else create.mutate({ id, planId: p.id, ...body }, done);
  };
  const askDelete = () => {
    if (closed && !reason.trim()) {
      setErrors({ reason: vi.diary.reasonHint });
      setBanner(vi.form.errorCountSave(1));
      return;
    }
    Alert.alert(vi.harvest.remove, vi.harvest.removeNote, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.harvest.remove,
        style: 'destructive',
        onPress: () =>
          del.mutate(
            { id, ...(closed ? { reason: reason.trim() } : {}) },
            { onError, onSuccess: () => router.back() },
          ),
      },
    ]);
  };
  const harvestStep = p.stepCount;
  return (
    <Screen
      bar={
        <AppBar
          title={batch ? vi.harvest.editTitle(dmy(batch.harvestedOn)) : vi.harvest.newTitle}
          sub={vi.harvest.newSub(
            vi.plan.planRow(p.cropName, p.varietyName),
            seasonName(p.seasonKind, p.seasonYear),
            harvestStep,
          )}
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          <Button
            title={batch ? vi.harvest.saveChanges : vi.harvest.save}
            onPress={save}
            loading={create.isPending || update.isPending}
            disabled={queued}
          />
          {batch ? <LinkButton danger title={vi.harvest.remove} onPress={askDelete} /> : null}
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {batch ? (
        <Strip
          text={vi.harvest.editStrip(dmy(batch.createdAt.slice(0, 10)), batch.createdByName)}
        />
      ) : (
        <Strip text={vi.harvest.newHint} />
      )}
      {closed ? (
        <TextField
          label={vi.diary.reason}
          required
          hint={vi.diary.reasonHint}
          value={reason}
          onChangeText={setReason}
          error={errors.reason}
        />
      ) : null}
      <SectionLabel text={vi.harvest.date} />
      <Pressable accessibilityRole="button" onPress={() => setPick(true)}>
        <Text style={s.strong}>
          {date === today ? vi.harvest.todayLabel(dmy(today)) : dmy(date)}
        </Text>
      </Pressable>
      {errors.harvestedOn ? (
        <ErrorBanner title={vi.harvest.date} text={errors.harvestedOn} />
      ) : null}
      <TextField
        label={vi.harvest.area}
        required={single}
        keyboardType="decimal-pad"
        value={area}
        onChangeText={setArea}
        hint={single ? vi.harvest.areaLeft(formatArea(left)) : undefined}
        error={errors.areaHa}
        right={<Text style={s.muted}>{vi.catalog.workUnit.ha}</Text>}
      />
      <TextField
        label={quantityLabel(p)}
        required
        keyboardType="decimal-pad"
        value={qty}
        onChangeText={setQty}
        error={errors.quantity}
        right={<Text style={s.muted}>{vi.catalog.yieldUnit[p.yieldUnit]}</Text>}
      />
      {showMoisture(p) ? (
        <TextField
          label={vi.harvest.moisture}
          keyboardType="decimal-pad"
          value={moisture}
          onChangeText={setMoisture}
          hint={vi.harvest.optional}
          error={errors.moisturePct}
          right={<Text style={s.muted}>%</Text>}
        />
      ) : null}
      <SectionLabel text={vi.harvest.machines} />
      <MachinesEditor
        value={machines}
        onChange={setMachines}
        errors={errors}
        cropGroup={p.cropGroup}
      />
      <TextField
        label={vi.harvest.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
      <DateModal
        visible={pick}
        title={vi.harvest.date}
        value={date}
        onClose={() => setPick(false)}
        onPick={setDate}
      />
    </Screen>
  );
}
