import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Text, View } from 'react-native';
import type { Task } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { CancelModal } from '@/components/CancelModal';
import { TextField } from '@/components/TextField';
import { Badge, s } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  KV,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { htx } from '@/hooks/useProduction';
import {
  useAddTaskPhoto,
  useReceiveTask,
  useReviewTask,
  useSubmitTask,
  useTask,
} from '@/hooks/useTask';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dm } from '@/logic/production';
import { checkResult, taskBadge } from '@/logic/task';
import { queuedFor, queueUpload, takePhoto, taskOwner, uploadPending } from '@/lib/photos';

const MAX_PHOTOS = 5;

/**
 * Chi tiết việc (ChiTietViec, FN-25): dòng thời gian, ảnh kết quả; người giao "Duyệt xong" hoặc "Yêu cầu làm lại"
 * (B5, G7-08); người nhận "Đã nhận" rồi "Gửi kết quả" gồm ảnh, số liệu, ghi chú (B4, BR-02, G7-07).
 */
export default function ChiTietViec() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useTask(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <Detail task={q.data} />;
}

function Detail({ task: t }: { task: Task }) {
  const qc = useQueryClient();
  const gps = useGps();
  const review = useReviewTask();
  const receive = useReceiveTask();
  const submit = useSubmitTask();
  const addPhoto = useAddTaskPhoto();
  const owner = taskOwner(t.id);
  const local = useQuery({ queryKey: ['photo-queue', owner], queryFn: () => queuedFor(owner) });
  const [value, setValue] = useState('');
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState(false);
  const [reworkError, setReworkError] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);

  const shown = t.photos.filter((p) => p.url);
  const waiting = (local.data ?? []).filter((l) => !shown.some((p) => p.id === l.id));
  const count = Math.max(t.photos.length, shown.length + waiting.length);
  const badge = taskBadge(t);

  const fail = (err: unknown) => {
    const fe = fieldErrors(err);
    setErrors(fe);
    setBanner(errorCount(fe) > 0 ? vi.form.errorCountSave(errorCount(fe)) : loginErrorText(err));
  };
  const done = (r: { status: 'sent' | 'queued' }) => {
    if (r.status === 'queued') setQueued(true);
  };

  const shoot = async () => {
    setBanner(null);
    setBusy(true);
    try {
      const shot = await takePhoto(await gps.get());
      if (shot.status === 'denied') setBanner(vi.task.photoDenied);
      if (shot.status !== 'ok') return;
      await addPhoto.mutateAsync({ id: t.id, body: shot.input });
      await queueUpload(htx(), owner, shot.input.id, shot.uri);
      await qc.invalidateQueries({ queryKey: ['photo-queue', owner] });
      if ((await uploadPending()) > 0)
        await qc.invalidateQueries({ queryKey: ['task', 'one', t.id] });
    } catch (e) {
      setBanner(loginErrorText(e));
    } finally {
      setBusy(false);
    }
  };

  const send = () => {
    const e = checkResult(t.resultKind, count, value);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0) return;
    submit.mutate(
      {
        id: t.id,
        body: {
          ...(value.trim() ? { value: value.trim() } : {}),
          ...(note.trim() ? { note: note.trim() } : {}),
        },
      },
      { onError: fail, onSuccess: done },
    );
  };

  const rows: [string, string][] = [];
  if (t.requirement) rows.push([vi.task.requirement, t.requirement]);
  rows.push([vi.task.resultKind, vi.task.resultKindLabel[t.resultKind]]);
  if (t.stepLabel) rows.push([vi.task.linkedTo, t.stepLabel]);
  rows.push([vi.task.priority, vi.task.priorityLabel[t.priority]]);

  const eventTitle = (k: Task['events'][number]) =>
    k.kind === 'received' ? vi.task.event.received(k.byName) : vi.task.event[k.kind];

  const footer = t.actions.review ? (
    <View style={[s.row, { gap: space[2] }]}>
      <View style={{ flex: 1 }}>
        <GhostButton title={vi.task.rework} onPress={() => setAsking(true)} />
      </View>
      <View style={{ flex: 1 }}>
        <Button
          title={vi.task.approve}
          loading={review.isPending}
          disabled={queued}
          onPress={() =>
            review.mutate(
              { id: t.id, body: { decision: 'approve' } },
              { onError: fail, onSuccess: done },
            )
          }
        />
      </View>
    </View>
  ) : t.actions.receive ? (
    <Button
      title={vi.task.receive}
      loading={receive.isPending}
      disabled={queued}
      onPress={() => receive.mutate({ id: t.id }, { onError: fail, onSuccess: done })}
    />
  ) : t.actions.submit ? (
    <Button title={vi.task.submit} loading={submit.isPending} disabled={queued} onPress={send} />
  ) : undefined;

  return (
    <Screen
      bar={
        <AppBar
          title={t.title}
          sub={vi.task.detailSub(t.recipientName, dm(t.dueOn))}
          right={
            t.actions.edit ? (
              <LinkButton
                title={vi.task.edit}
                onPress={() => router.push({ pathname: '/SuaGiaoViec', params: { id: t.id } })}
              />
            ) : (
              <Badge text={badge.text} tone={badge.tone} />
            )
          }
        />
      }
      footer={footer}
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {t.status === 'in_progress' && t.reworkReason ? (
        <Strip text={vi.task.reworkReason(t.reworkReason)} />
      ) : null}
      <KV rows={rows} />
      <SectionLabel text={vi.task.timeline} />
      <Card style={{ gap: space[2] }}>
        {t.events.map((e, i) => (
          <View key={`${e.kind}-${e.at}-${i}`} style={{ gap: 2 }}>
            <Text style={s.strong}>{eventTitle(e)}</Text>
            <Text style={s.muted}>{vi.task.eventSub(formatDateTime(e.at), e.byName)}</Text>
            {e.note && e.kind !== 'progress' ? <Text style={s.muted}>“{e.note}”</Text> : null}
          </View>
        ))}
      </Card>
      {t.resultValue || t.resultNote || t.submittedByName ? (
        <KV
          rows={[
            ...(t.resultValue ? [[vi.task.resultValue, t.resultValue] as [string, string]] : []),
            ...(t.resultNote ? [[vi.task.resultNote, t.resultNote] as [string, string]] : []),
            ...(t.submittedByName && t.isTeam
              ? [[vi.task.doneWork, vi.task.submittedBy(t.submittedByName)] as [string, string]]
              : []),
          ]}
        />
      ) : null}
      {count > 0 || t.actions.submit ? (
        <>
          <SectionLabel text={`${vi.task.photos} · ${vi.task.photoCount(count)}`} />
          <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>
            {shown.map((p) => (
              <Image
                key={p.id}
                source={{ uri: p.url }}
                style={{ width: 96, height: 96, borderRadius: radius.sm }}
              />
            ))}
            {waiting.map((p) => (
              <View key={p.id} style={{ gap: 2 }}>
                <Image
                  source={{ uri: p.uri }}
                  style={{ width: 96, height: 96, borderRadius: radius.sm }}
                />
                <Text style={s.muted}>{vi.task.photoWaiting}</Text>
              </View>
            ))}
          </View>
          {errors.photos ? <ErrorBanner title={vi.task.photos} text={errors.photos} /> : null}
        </>
      ) : null}
      {t.actions.submit ? (
        <>
          {count < MAX_PHOTOS ? (
            <GhostButton
              title={vi.task.takePhoto}
              onPress={() => {
                if (!busy) void shoot();
              }}
            />
          ) : null}
          {t.resultKind === 'number' ? (
            <TextField
              label={vi.task.resultValue}
              required
              placeholder={vi.task.valuePlaceholder}
              value={value}
              onChangeText={setValue}
              error={errors.value}
            />
          ) : null}
          <TextField
            label={vi.task.resultNote}
            multiline
            value={note}
            onChangeText={setNote}
            error={errors.note}
          />
        </>
      ) : null}
      {asking ? (
        <CancelModal
          title={vi.task.reworkTitle}
          note={vi.task.detailSub(t.recipientName, dm(t.dueOn))}
          label={vi.task.reworkLabel}
          pending={review.isPending}
          error={reworkError}
          onClose={() => setAsking(false)}
          onCancel={(reason) =>
            review.mutate(
              { id: t.id, body: { decision: 'rework', reason } },
              {
                onError: (e) => setReworkError(loginErrorText(e)),
                onSuccess: () => setAsking(false),
              },
            )
          }
        />
      ) : null}
    </Screen>
  );
}
