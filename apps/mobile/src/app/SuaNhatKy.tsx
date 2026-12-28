import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import type { DiaryStepDetail } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import { ReviewMine } from '@/components/Review';
import { DateModal, WorkEditor } from '@/components/WorkEditor';
import {
  AppBar,
  Card,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useEditBase } from '@/hooks/useEditBase';
import { useRedo } from '@/hooks/useFailed';
import { useHome } from '@/hooks/usePlatform';
import { useStep, useUnconfirm, useUpdateStep } from '@/hooks/useProduction';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoChange } from '@/logic/failedOps';
import { canAdjust, canWrite, dmy, isManager, todayVn } from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import { doneOnError, workBody, workErrors, workOf, type WorkValue } from '@/logic/work';
import type { OutboxItem } from '@/lib/outbox';

/**
 * Sửa việc đã xác nhận (FN-15 luồng phụ): sửa nội dung, Ngày làm, hoặc Bỏ xác nhận. Kế hoạch đã chốt thì chỉ Quản lý
 * HTX sửa, kèm Lý do điều chỉnh (G4-08).
 */
export default function SuaNhatKy() {
  const { id, review, redo } = useLocalSearchParams<{
    id: string;
    review?: string;
    redo?: string;
  }>();
  const q = useStep(id);
  const failed = useRedo(redo);
  if (q.isPending || !failed.ready) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  return <EditStep key={q.data.step.id} d={q.data} reviewId={review} redo={failed.op} />;
}

/** Nội dung đang có của việc, làm giá trị ban đầu của form. */
function initial(d: DiaryStepDetail): WorkValue {
  const st = d.step;
  return {
    areaHa: st.areaHa ?? d.plan.areaHa,
    materials: st.materials.map((m) => ({ materialId: m.materialId, qty: m.qty })),
    machines: st.machines.map((m) => ({
      machineTypeId: m.machineTypeId,
      machineCount: m.machineCount,
      source: m.source,
      workload: m.workload,
    })),
    deviation: st.deviation,
    note: st.note ?? '',
  };
}

function EditStep({
  d,
  reviewId,
  redo,
}: {
  d: DiaryStepDetail;
  reviewId: string | undefined;
  /** Lần sửa bị máy chủ từ chối, mở lại với nội dung đã nhập. */
  redo: OutboxItem | undefined;
}) {
  const before = redoChange(redo, 'stepEdit')?.body;
  const replaces = reviewId ?? redo?.id;
  const home = useHome();
  const update = useUpdateStep();
  const unconfirm = useUnconfirm();
  const [value, setValue] = useState<WorkValue>(() => (before ? workOf(before) : initial(d)));
  const [doneOn, setDoneOn] = useState(before?.doneOn ?? d.step.doneOn ?? '');
  const [pick, setPick] = useState(false);
  const [reason, setReason] = useState(before?.reason ?? '');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const { plan, step: st } = d;
  const edit = useEditBase(st.updatedAt, before?.baseUpdatedAt);
  const closed = plan.status === 'closed';
  const allowed = canAdjust(plan, canWrite(home.data?.modules, 'diary'), isManager(home.data));
  const onError = (e: unknown) => {
    edit.onError(e);
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(e));
  };
  const needReason = () => {
    if (closed && !reason.trim()) {
      setErrors({ reason: vi.diary.reasonHint });
      setBanner(vi.form.errorCountSave(1));
      return true;
    }
    return false;
  };
  const save = () => {
    if (needReason()) return;
    const badDate = doneOnError(doneOn, todayVn());
    const bad = { ...workErrors(value, plan), ...(badDate ? { doneOn: badDate } : {}) };
    if (errorCount(bad) > 0) {
      setErrors(bad);
      setBanner(errorListText(bad));
      return;
    }
    update.mutate(
      {
        id: st.id,
        replaces,
        body: {
          baseUpdatedAt: edit.base,
          doneOn,
          ...workBody(value),
          ...(closed ? { reason: reason.trim() } : {}),
        },
      },
      {
        onError,
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.back();
        },
      },
    );
  };
  const askUnconfirm = () => {
    if (needReason()) return;
    Alert.alert(vi.diary.unconfirm, vi.diary.unconfirmNote, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.diary.unconfirm,
        style: 'destructive',
        onPress: () =>
          unconfirm.mutate(
            {
              id: st.id,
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
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.diary.editTitle}
            sub={vi.diary.editSub(
              st.name,
              vi.plan.planRow(plan.cropName, plan.varietyName),
              st.position,
            )}
          />
          <View style={sx.greyStrip}>
            <Text style={sx.greyStripText}>
              {vi.diary.editStrip(st.doneOn ? dmy(st.doneOn) : '', st.confirmedByName ?? '')}
            </Text>
          </View>
        </>
      }
      footer={
        allowed ? (
          <Button
            title={vi.plan.saveChanges}
            onPress={save}
            loading={update.isPending}
            disabled={queued !== null}
          />
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <ReviewMine reviewId={reviewId} />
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
        <View style={sx.field}>
          <Text style={sx.label}>
            {vi.diary.doneOn}
            <Text style={sx.star}> *</Text>
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={vi.diary.doneOn}
            onPress={() => setPick(true)}
            style={[sx.box, errors.doneOn ? sx.boxBad : null]}
          >
            <Text style={sx.boxText}>{doneOn ? dmy(doneOn) : '—'}</Text>
            <Text style={sx.caret}>▾</Text>
          </Pressable>
          {errors.doneOn ? (
            <View accessibilityRole="alert" style={sx.errRow}>
              <Icon name="alert" size={16} strokeWidth={2.2} color={color.danger} />
              <Text style={sx.errText}>{errors.doneOn}</Text>
            </View>
          ) : null}
        </View>
        <WorkEditor value={value} onChange={setValue} errors={errors} plan={plan} />
      </Card>
      {allowed && !st.isHarvest ? (
        <View style={sx.danger}>
          <Text style={sx.dangerNote}>{vi.diary.unconfirmNote}</Text>
          <Pressable
            accessibilityRole="button"
            onPress={askUnconfirm}
            style={({ pressed }) => [sx.dangerBtn, pressed && sx.dangerPressed]}
          >
            <Text style={sx.dangerBtnText}>{vi.diary.unconfirm}</Text>
          </Pressable>
        </View>
      ) : null}
      <DateModal
        visible={pick}
        title={vi.diary.doneOn}
        value={doneOn}
        onClose={() => setPick(false)}
        onPick={setDoneOn}
      />
    </Screen>
  );
}

const sx = StyleSheet.create({
  greyStrip: {
    paddingHorizontal: space[4],
    paddingVertical: 10,
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  greyStripText: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  box: {
    minHeight: 48,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingHorizontal: 14,
  },
  boxBad: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  boxText: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  caret: { fontSize: fontSize.small, color: color.textMuted },
  errRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  errText: { flex: 1, fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  danger: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    paddingVertical: space[3],
    paddingHorizontal: 14,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    ...cardShadow,
  },
  dangerNote: {
    flex: 1,
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  dangerBtn: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.dangerBorder,
    backgroundColor: color.surface,
    justifyContent: 'center',
  },
  dangerPressed: { backgroundColor: color.dangerSoft },
  dangerBtnText: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
});
