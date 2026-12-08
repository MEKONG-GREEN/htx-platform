import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, Text, View } from 'react-native';
import type { DiaryStepDetail } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { s } from '@/components/production';
import { DateModal, WorkEditor, workBody, type WorkValue } from '@/components/WorkEditor';
import {
  AppBar,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useStep, useUnconfirm, useUpdateStep } from '@/hooks/useProduction';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canAdjust, canWrite, dmy, isManager } from '@/logic/production';

/**
 * Sửa việc đã xác nhận (FN-15 luồng phụ): sửa nội dung, Ngày làm, hoặc Bỏ xác nhận. Kế hoạch đã chốt thì chỉ Quản lý
 * HTX sửa, kèm Lý do điều chỉnh (G4-08).
 */
export default function SuaNhatKy() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useStep(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <EditStep key={q.data.step.id} d={q.data} />;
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

function EditStep({ d }: { d: DiaryStepDetail }) {
  const home = useHome();
  const update = useUpdateStep();
  const unconfirm = useUnconfirm();
  const [value, setValue] = useState<WorkValue>(() => initial(d));
  const [doneOn, setDoneOn] = useState(d.step.doneOn ?? '');
  const [pick, setPick] = useState(false);
  const [reason, setReason] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const { plan, step: st } = d;
  const closed = plan.status === 'closed';
  const allowed = canAdjust(plan, canWrite(home.data?.modules, 'diary'), isManager(home.data));
  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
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
    update.mutate(
      {
        id: st.id,
        body: { doneOn, ...workBody(value), ...(closed ? { reason: reason.trim() } : {}) },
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
  const askUnconfirm = () => {
    if (needReason()) return;
    Alert.alert(vi.diary.unconfirm, vi.diary.unconfirmNote, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.diary.unconfirm,
        style: 'destructive',
        onPress: () =>
          unconfirm.mutate(
            { id: st.id, ...(closed ? { reason: reason.trim() } : {}) },
            { onError, onSuccess: () => router.back() },
          ),
      },
    ]);
  };
  return (
    <Screen
      bar={
        <AppBar
          title={vi.diary.editTitle}
          sub={vi.diary.editSub(
            st.name,
            vi.plan.planRow(plan.cropName, plan.varietyName),
            st.position,
          )}
        />
      }
      footer={
        allowed ? (
          <View style={{ gap: space[2] }}>
            <Button
              title={vi.plan.saveChanges}
              onPress={save}
              loading={update.isPending}
              disabled={queued}
            />
            {!st.isHarvest ? (
              <LinkButton danger title={vi.diary.unconfirm} onPress={askUnconfirm} />
            ) : null}
          </View>
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      <Strip text={vi.diary.editStrip(st.doneOn ? dmy(st.doneOn) : '', st.confirmedByName ?? '')} />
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
      <Pressable accessibilityRole="button" onPress={() => setPick(true)}>
        <Text style={s.strong}>
          {vi.diary.doneOn}: {doneOn ? dmy(doneOn) : '—'}
        </Text>
      </Pressable>
      {errors.doneOn ? <ErrorBanner title={vi.diary.doneOn} text={errors.doneOn} /> : null}
      <WorkEditor value={value} onChange={setValue} errors={errors} cropGroup={plan.cropGroup} />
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
