import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, Text } from 'react-native';
import type { Task, TaskInput, TaskPriority, TaskProgress, TaskResultKind } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import { AppBar, Card, ErrorBanner, LinkButton, Screen, SectionLabel, Strip } from './ui';
import { useHome } from '@/hooks/usePlatform';
import { useCancelTask, useCreateTask, useTaskOptions, useUpdateTask } from '@/hooks/useTask';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dm, dmy, todayVn } from '@/logic/production';
import { checkTask, isoVn, progressOf, type TaskForm as Form } from '@/logic/task';

const fromTask = (t: Task): Form => ({
  title: t.title,
  staffId: t.staffId ?? null,
  teamId: t.teamId ?? null,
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
  staffId: null,
  teamId: null,
  dueOn: null,
  priority: 'normal',
  resultKind: 'photo',
  requirement: '',
  planId: null,
  stepId: null,
  progress: null,
});

/**
 * GiaoViec (tạo) và SuaGiaoViec (sửa), trạng thái lỗi GiaoViecLoi (FN-25 B2, AC-02). Người nhận là Cán bộ HTX có tài
 * khoản hoặc tổ (G7-01, G7-02); thêm Yêu cầu (G7-06) và Gắn với bước quy trình (G7-05); sửa có chip Tiến độ (G7-04).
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
  const [queued, setQueued] = useState(false);
  const set = (patch: Partial<Form>) => setF((v) => ({ ...v, ...patch }));

  const recipients = [
    ...(opts.data?.staff ?? []).map((p) => ({
      value: `s:${p.id}`,
      label: [p.fullName, p.teams].filter(Boolean).join(' · '),
    })),
    ...(opts.data?.teams ?? []).map((t) => ({
      value: `t:${t.id}`,
      label: vi.task.recipientTeam(t.name, t.memberCount),
    })),
  ];
  const recipient = f.staffId ? `s:${f.staffId}` : f.teamId ? `t:${f.teamId}` : null;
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
      ...(f.staffId ? { staffId: f.staffId } : f.teamId ? { teamId: f.teamId } : {}),
      ...(f.requirement.trim() ? { requirement: f.requirement.trim() } : {}),
      ...(f.planId && f.stepId ? { planId: f.planId, stepId: f.stepId } : {}),
      // Chỉ gửi Tiến độ khi người dùng đổi chip, để không ghi đè trạng thái người nhận đã cập nhật.
      ...(task && f.progress && f.progress !== startProgress ? { progress: f.progress } : {}),
    };
    (task ? update : create).mutate(body, {
      onError: (err) => {
        const fe = fieldErrors(err);
        setErrors(fe);
        setBanner(
          errorCount(fe) > 0 ? vi.form.errorCountSave(errorCount(fe)) : loginErrorText(err),
        );
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(true);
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

  return (
    <Screen
      bar={
        <AppBar
          title={task ? vi.task.editTitle : vi.task.newTitle}
          sub={home.data?.htxName ?? ''}
        />
      }
      footer={
        <Button
          title={task ? vi.task.save : vi.task.saveNew}
          onPress={save}
          loading={create.isPending || update.isPending}
          disabled={queued}
        />
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {task ? (
        <Strip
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
        value={recipient}
        options={recipients}
        onChange={(v) =>
          v.startsWith('s:')
            ? set({ staffId: v.slice(2), teamId: null })
            : set({ teamId: v.slice(2), staffId: null })
        }
        error={errors.staffId ?? errors.teamId}
      />
      <SectionLabel text={`${vi.task.dueOn} *`} />
      <Pressable
        accessibilityRole="button"
        onPress={() => setPickDate(true)}
        style={[s.item, errors.dueOn ? { borderWidth: 1 } : null]}
      >
        <Text style={s.strong}>{f.dueOn ? dmy(f.dueOn) : vi.admin.choose}</Text>
      </Pressable>
      {errors.dueOn ? <ErrorBanner title={vi.task.dueOn} text={errors.dueOn} /> : null}
      <SectionLabel text={vi.task.priority} />
      <Chips<TaskPriority>
        options={ENUMS.taskPriority.map((p) => ({ value: p, label: vi.task.priorityLabel[p] }))}
        value={f.priority}
        onChange={(v) => set({ priority: v })}
      />
      <SectionLabel text={vi.task.resultKind} />
      <Chips<TaskResultKind>
        options={ENUMS.taskResultKind.map((k) => ({
          value: k,
          label: vi.task.resultKindLabel[k],
        }))}
        value={f.resultKind}
        onChange={(v) => set({ resultKind: v })}
      />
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
          options={plan.steps.map((st) => ({ value: st.id, label: `${st.position}. ${st.name}` }))}
          onChange={(v) => set({ stepId: v })}
          error={errors.stepId}
        />
      ) : null}
      {task ? (
        <>
          <SectionLabel text={vi.task.progress} />
          <Chips<TaskProgress>
            options={ENUMS.taskProgress.map((p) => ({ value: p, label: vi.task.progressLabel[p] }))}
            value={f.progress}
            onChange={(v) => set({ progress: v })}
          />
          <Card style={{ gap: space[1] }}>
            <LinkButton danger title={vi.task.cancel} onPress={askCancel} />
            <Text style={s.muted}>{vi.task.cancelNote}</Text>
          </Card>
        </>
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
