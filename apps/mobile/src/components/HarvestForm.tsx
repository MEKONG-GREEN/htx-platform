import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert } from 'react-native';
import type { HarvestBatch, HarvestOverview, MachineUseInput } from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { Button } from './Button';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { CancelSaveFooter, DangerZone, MutedNote, FieldBox, Unit } from './listParts';
import { AppBar, Card, ErrorBanner, Screen, Strip } from './ui';
import { ReviewMine } from './Review';
import { useEditBase } from '@/hooks/useEditBase';
import { useCreateHarvest, useDeleteHarvest, useUpdateHarvest } from '@/hooks/useProduction';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoChange } from '@/logic/failedOps';
import { harvestErrors, harvestRemaining } from '@/logic/harvest';
import { isLivestock, parseHeads } from '@/logic/livestock';
import {
  dmy,
  normalizeQty,
  quantityLabel,
  seasonName,
  showMoisture,
  todayVn,
} from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { OutboxItem, SubmitResult } from '@/lib/outbox';

/**
 * Form ghi sản lượng ngày (KhaiBaoSanLuong) và sửa (SuaSanLuong), trạng thái lỗi SanLuongLoi (FN-16 B2–B4). Độ ẩm chỉ
 * với lúa, không bắt buộc (G4-09); kế hoạch đã chốt thì Quản lý HTX sửa kèm lý do (G4-08). Kế hoạch vật nuôi là
 * "Xuất chuồng": ngày, số con, khối lượng; không có diện tích, độ ẩm.
 */
export function HarvestForm({
  data,
  batch,
  reviewId,
  redo,
}: {
  data: HarvestOverview;
  batch?: HarvestBatch;
  /** Mục "Cần xem lại" mà lần sửa này thay thế. */
  reviewId?: string | undefined;
  /** Lần ghi bị máy chủ từ chối, mở lại với nội dung đã nhập. */
  redo?: OutboxItem | undefined;
}) {
  const p = data.plan;
  const today = todayVn();
  const before = redoChange(redo, batch ? 'harvestEdit' : 'harvestNew')?.body;
  const from = before ?? batch;
  const replaces = reviewId ?? redo?.id;
  const create = useCreateHarvest();
  const update = useUpdateHarvest();
  const del = useDeleteHarvest();
  const [id] = useState(() => batch?.id ?? before?.id ?? Crypto.randomUUID());
  const [date, setDate] = useState(from?.harvestedOn ?? today);
  const [pick, setPick] = useState(false);
  const [area, setArea] = useState(from?.areaHa ?? '');
  const [heads, setHeads] = useState(from?.headCount ? String(from.headCount) : '');
  const [qty, setQty] = useState(from?.quantity ?? '');
  const [moisture, setMoisture] = useState(from?.moisturePct ?? '');
  // Màn ghi sản lượng không có mục Máy sử dụng (thiết kế KhaiBaoSanLuong); khi sửa đợt cũ vẫn gửi lại máy đã ghi.
  const machines: MachineUseInput[] =
    from?.machines.map((m) => ({
      machineTypeId: m.machineTypeId,
      machineCount: m.machineCount,
      source: m.source,
      workload: m.workload,
    })) ?? [];
  const [note, setNote] = useState(from?.note ?? '');
  const [reason, setReason] = useState(before?.reason ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const edit = useEditBase(batch?.updatedAt ?? '', before?.baseUpdatedAt);
  const closed = p.status === 'closed';
  const livestock = isLivestock(p);
  const single = !livestock && p.harvestMode === 'single';
  const left = harvestRemaining(data, batch);
  const t = livestock ? vi.harvest.out : vi.harvest;
  const onError = (e: unknown) => {
    edit.onError(e);
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(e));
  };
  const check = () => {
    const v = { date, area, heads, quantity: qty, moisture, reason };
    const e = harvestErrors(v, data, today, batch);
    setErrors(e);
    setBanner(Object.keys(e).length > 0 ? vi.form.errorCountSave(Object.keys(e).length) : null);
    return Object.keys(e).length === 0;
  };
  const save = () => {
    if (!check()) return;
    const body = {
      harvestedOn: date,
      quantity: normalizeQty(qty),
      machines,
      ...(!livestock && area.trim() ? { areaHa: normalizeQty(area) } : {}),
      ...(livestock ? { headCount: parseHeads(heads) ?? 0 } : {}),
      ...(showMoisture(p) && moisture.trim() ? { moisturePct: normalizeQty(moisture) } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
      ...(closed ? { reason: reason.trim() } : {}),
    };
    const done = {
      onError,
      onSuccess: (r: SubmitResult<unknown>) => {
        if (r.status === 'queued') {
          // Đợt mới đã hiện "Chờ gửi" trong danh sách; đợt đang sửa thì ở lại màn báo cho người dùng.
          if (batch) setQueued(r.reason);
          else router.back();
          return;
        }
        router.replace({
          pathname: '/SanLuongXong',
          params: {
            planId: p.id,
            qty: body.quantity,
            date,
            ...(!livestock && area.trim() ? { area: normalizeQty(area) } : {}),
            ...(livestock ? { heads: String(parseHeads(heads) ?? 0) } : {}),
          },
        });
      },
    };
    if (batch) update.mutate({ id, body: { ...body, baseUpdatedAt: edit.base }, replaces }, done);
    else create.mutate({ body: { id, planId: p.id, ...body }, replaces }, done);
  };
  const askDelete = () => {
    if (!batch) return;
    if (closed && !reason.trim()) {
      setErrors({ reason: vi.diary.reasonHint });
      setBanner(vi.form.errorCountSave(1));
      return;
    }
    Alert.alert(t.remove, vi.harvest.removeNote, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: t.remove,
        style: 'destructive',
        onPress: () =>
          del.mutate(
            {
              id,
              baseUpdatedAt: edit.base,
              replaces,
              ...(closed ? { reason: reason.trim() } : {}),
            },
            {
              onError,
              onSuccess: () => router.back(),
            },
          ),
      },
    ]);
  };
  const harvestStep = p.stepCount;
  const saving = create.isPending || update.isPending;
  return (
    <Screen
      bar={
        <AppBar
          title={batch ? t.editTitle(dmy(batch.harvestedOn)) : t.newTitle}
          sub={t.newSub(
            vi.plan.planRow(p.cropName, p.varietyName),
            seasonName(p.seasonKind, p.seasonYear),
            harvestStep,
          )}
        />
      }
      footer={
        batch ? (
          <Button
            title={vi.harvest.saveChanges}
            onPress={save}
            loading={saving}
            disabled={queued !== null}
          />
        ) : (
          <CancelSaveFooter
            onCancel={() => router.back()}
            title={t.save}
            onPress={save}
            loading={saving}
            disabled={queued !== null}
          />
        )
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <ReviewMine reviewId={reviewId} plan={p} machines={batch?.machines ?? []} />
      {batch ? (
        <MutedNote
          text={vi.harvest.editStrip(dmy(batch.createdAt.slice(0, 10)), batch.createdByName)}
        />
      ) : (
        <Strip text={t.newHint} />
      )}
      <Card>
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
        <FieldBox
          label={t.date}
          required
          value={date === today ? vi.harvest.todayLabel(dmy(today)) : dmy(date)}
          error={errors.harvestedOn}
          onPress={() => setPick(true)}
        />
        {livestock ? (
          <TextField
            label={vi.harvest.out.heads}
            required
            keyboardType="number-pad"
            value={heads}
            onChangeText={(v) => setHeads(v.replace(/\D/g, ''))}
            hint={vi.harvest.out.headsLeft(formatNumber(String(left.heads)))}
            error={errors.headCount}
            right={<Unit text={vi.plan.headUnit} />}
          />
        ) : (
          <TextField
            label={vi.harvest.area}
            required={single}
            keyboardType="decimal-pad"
            value={area}
            onChangeText={setArea}
            hint={single ? vi.harvest.areaLeft(formatArea(left.areaHa)) : undefined}
            error={errors.areaHa}
            right={<Unit text={vi.catalog.workUnit.ha} />}
          />
        )}
        <TextField
          label={livestock ? vi.harvest.out.quantity : quantityLabel(p)}
          required
          keyboardType="decimal-pad"
          value={qty}
          onChangeText={setQty}
          error={errors.quantity}
          right={<Unit text={vi.catalog.yieldUnit[p.yieldUnit]} />}
        />
        {showMoisture(p) ? (
          <TextField
            label={vi.harvest.moisture}
            keyboardType="decimal-pad"
            value={moisture}
            onChangeText={setMoisture}
            placeholder={vi.harvest.optional}
            error={errors.moisturePct}
            right={<Unit text="%" />}
          />
        ) : null}
        <TextField
          label={vi.harvest.note}
          multiline
          value={note}
          onChangeText={setNote}
          placeholder={vi.harvest.optional}
          error={errors.note}
        />
      </Card>
      {batch ? (
        <DangerZone note={vi.harvest.removeNote} title={t.remove} onPress={askDelete} />
      ) : null}
      <DateModal
        visible={pick}
        title={t.date}
        value={date}
        onClose={() => setPick(false)}
        onPick={setDate}
      />
    </Screen>
  );
}
