import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, StyleSheet, View } from 'react-native';
import type { Task, TaskInput, TaskPriority, TaskProgress, TaskResultKind } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { DangerZone, FieldBox, FieldLabel, GreyStrip } from './listParts';
import { Chips } from './production';
import { AppBar, Card, ErrorBanner, GhostButton, Screen, Strip } from './ui';
import { useHome } from '@/hooks/usePlatform';
import { useCancelTask, useCreateTask, useTaskOptions, useUpdateTask } from '@/hooks/useTask';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dm, dmy, todayVn } from '@/logic/production';
import { checkTask, isoVn, progressOf, type TaskForm as Form } from '@/logic/task';
import { queuedText, type QueuedReason } from '@/logic/outbox';

const fromTask = (t: Task): Form => ({
  title: t.title,
  assigneeId: t.assigneeId,
  dueOn: t.dueOn,
  priority: t.priority,
  resultKind: t.resultKind,
  requirement: t.requirement ?? '',
  planId: t.planId ?? null,
  stepId: t.stepId ?? null,
  progress: progressOf(t.status),
});

const empty = (): Form => ({
  title: '',
  assigneeId: null,
  dueOn: null,
  priority: 'normal',
  resultKind: 'photo',
  requirement: '',
  planId: null,
  stepId: null,
  progress: null,
});

/**
 * GiaoViec (tạo) và SuaGiaoViec (sửa), trạng thái lỗi GiaoViecLoi (FN-25 B2, AC-02). Người nhận là một tài khoản Cán bộ
 * HTX (G7-01 đổi 09/12: thành viên HTX không dùng app, bỏ giao cho tổ); thêm Yêu cầu (G7-06) và Gắn với bước quy trình
 * (G7-05); sửa có chip Tiến độ (G7-04).
 */
export function TaskForm({ task }: { task?: Task }) {
  const home = useHome();
  const opts = useTaskOptions();
  const create = useCreateTask();
  const update = useUpdateTask();
  const cancel = useCancelTask();
  const [id] = useState(() => task?.id ?? Crypto.randomUUID());
  const [f, setF] = useState<Form>(() => (task ? fromTask(task) : empty()));
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const set = (patch: Partial<Form>) => setF((v) => ({ ...v, ...patch }));

  const recipients = (opts.data?.assignees ?? []).map((p) => ({ value: p.id, label: p.fullName }));
  const plans = opts.data?.plans ?? [];
  const plan = plans.find((p) => p.id === f.planId);
  const startProgress = task ? progressOf(task.status) : null;

  const save = () => {
    const e = checkTask(f, todayVn(), task?.dueOn ?? null);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !f.dueOn) return;
    const body: TaskInput = {
      id,
      title: f.title.trim(),
      dueOn: f.dueOn,
      priority: f.priority,
      resultKind: f.resultKind,
      ...(f.assigneeId ? { assigneeId: f.assigneeId } : {}),
      ...(f.requirement.trim() ? { requirement: f.requirement.trim() } : {}),
      ...(f.planId && f.stepId ? { planId: f.planId, stepId: f.stepId } : {}),
      // Chỉ gửi Tiến độ khi người dùng đổi chip, để không ghi đè trạng thái người nhận đã cập nhật.
      ...(task && f.progress && f.progress !== startProgress ? { progress: f.progress } : {}),
    };
    (task ? update : create).mutate(body, {
      onError: (err) => {
        const fe = fieldErrors(err);
        setErrors(fe);
        setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(r.reason);
        else if (task) router.replace({ pathname: '/ChiTietViec', params: { id } });
        else router.replace({ pathname: '/GiaoViecXong', params: { id } });
      },
    });
  };

  const askCancel = () => {
    if (!task) return;
    Alert.alert(vi.task.cancelAsk, vi.task.cancelNote, [
      { text: vi.task.keep, style: 'cancel' },
      {
        text: vi.task.cancel,
        style: 'destructive',
        onPress: () =>
          cancel.mutate(
            { id: task.id, body: {} },
            {
              onError: (e) => setBanner(loginErrorText(e)),
              onSuccess: () => router.replace('/DSGiaoViec'),
            },
          ),
      },
    ]);
  };

  const lastEvent = task?.events[task.events.length - 1];

  const pending = create.isPending || update.isPending;
  const saveButton = (
    <Button
      title={task ? vi.task.save : vi.task.saveNew}
      onPress={save}
      loading={pending}
      disabled={queued !== null}
    />
  );

  return (
    <Screen
      bar={
        <AppBar
          title={task ? vi.task.editTitle : vi.task.newTitle}
          sub={home.data?.htxName ?? ''}
        />
      }
      footer={
        task ? (
          saveButton
        ) : (
          <View style={fs.footRow}>
            <View style={fs.footCancel}>
              <GhostButton title={vi.common.cancel} onPress={() => router.back()} />
            </View>
            <View style={fs.footMain}>{saveButton}</View>
          </View>
        )
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {task ? (
        <GreyStrip
          text={vi.task.last(
            dm(isoVn(task.createdAt)),
            lastEvent && lastEvent.kind === 'received'
              ? vi.task.event.received(lastEvent.byName)
              : vi.task.status[task.status],
          )}
        />
      ) : (
        <Strip text={vi.task.hint} />
      )}
      <Card>
        <TextField
          label={vi.task.title}
          required
          placeholder={vi.task.titlePlaceholder}
          value={f.title}
          onChangeText={(v) => set({ title: v })}
          error={errors.title}
        />
        <SelectField
          label={vi.task.recipient}
          required
          placeholder={vi.task.recipientPlaceholder}
          value={f.assigneeId}
          options={recipients}
          onChange={(v) => set({ assigneeId: v })}
          error={errors.assigneeId}
        />
        <FieldBox
          label={vi.task.dueOn}
          required
          value={f.dueOn ? dmy(f.dueOn) : null}
          placeholder={vi.admin.choose}
          error={errors.dueOn}
          onPress={() => setPickDate(true)}
        />
        <View style={fs.field}>
          <FieldLabel text={vi.task.priority} />
          <Chips<TaskPriority>
            options={ENUMS.taskPriority.map((p) => ({ value: p, label: vi.task.priorityLabel[p] }))}
            value={f.priority}
            onChange={(v) => set({ priority: v })}
          />
        </View>
        <View style={fs.field}>
          <FieldLabel text={vi.task.resultKind} />
          <Chips<TaskResultKind>
            options={ENUMS.taskResultKind.map((k) => ({
              value: k,
              label: vi.task.resultKindLabel[k],
            }))}
            value={f.resultKind}
            onChange={(v) => set({ resultKind: v })}
          />
        </View>
        <TextField
          label={vi.task.requirement}
          multiline
          placeholder={vi.task.requirementPlaceholder}
          value={f.requirement}
          onChangeText={(v) => set({ requirement: v })}
          error={errors.requirement}
        />
        <SelectField
          label={vi.task.plan}
          value={f.planId ?? ''}
          options={[
            { value: '', label: vi.task.noLink },
            ...plans.map((p) => ({ value: p.id, label: p.label })),
          ]}
          onChange={(v) => set({ planId: v || null, stepId: null })}
          error={errors.planId}
        />
        {plan ? (
          <SelectField
            label={vi.task.step}
            required
            value={f.stepId}
            options={plan.steps.map((st) => ({
              value: st.id,
              label: `${st.position}. ${st.name}`,
            }))}
            onChange={(v) => set({ stepId: v })}
            error={errors.stepId}
          />
        ) : null}
        {task ? (
          <View style={fs.field}>
            <FieldLabel text={vi.task.progress} />
            <Chips<TaskProgress>
              options={ENUMS.taskProgress.map((p) => ({
                value: p,
                label: vi.task.progressLabel[p],
              }))}
              value={f.progress}
              onChange={(v) => set({ progress: v })}
            />
          </View>
        ) : null}
      </Card>
      {task ? (
        <DangerZone note={vi.task.cancelNote} title={vi.task.cancel} onPress={askCancel} />
      ) : null}
      <DateModal
        visible={pickDate}
        title={vi.task.dueOn}
        value={f.dueOn ?? todayVn()}
        onClose={() => setPickDate(false)}
        onPick={(d) => set({ dueOn: d })}
      />
    </Screen>
  );
}

const fs = StyleSheet.create({
  field: { gap: 6 },
  footRow: { flexDirection: 'row', gap: space[3] },
  footCancel: { width: 96 },
  footMain: { flex: 1 },
});
