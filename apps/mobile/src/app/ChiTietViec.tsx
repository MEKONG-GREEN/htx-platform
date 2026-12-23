import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';
import type { Task } from '@htx/api-client';
import { formatDateTime, vi } from '@htx/shared';
import { color, fontSize, radius, size } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { CancelModal } from '@/components/CancelModal';
import { TextField } from '@/components/TextField';
import { Panel } from '@/components/charts';
import { Icon } from '@/components/icons';
import { FieldError } from '@/components/listParts';
import { Badge } from '@/components/production';
import {
  AppBar,
  ErrorBanner,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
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
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dm } from '@/logic/production';
import { checkResult, taskBadge } from '@/logic/task';
import { queuedFor, queueUpload, takePhoto, taskOwner, uploadPending } from '@/lib/photos';
import { waitingReason } from '@/logic/photoQueue';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { SubmitResult } from '@/lib/outbox';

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
  const [queued, setQueued] = useState<QueuedReason | null>(null);

  const shown = t.photos.flatMap((p) => (p.url ? [{ id: p.id, url: p.url }] : []));
  const waiting = (local.data ?? []).filter((l) => !shown.some((p) => p.id === l.id));
  const stuck = waitingReason(waiting);
  const count = Math.max(t.photos.length, shown.length + waiting.length);
  const badge = taskBadge(t);

  const fail = (err: unknown) => {
    const fe = fieldErrors(err);
    setErrors(fe);
    setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
  };
  const done = (r: SubmitResult<unknown>) => {
    if (r.status === 'queued') setQueued(r.reason);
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
      const uploaded = await uploadPending();
      await qc.invalidateQueries({ queryKey: ['photo-queue', owner] });
      if (uploaded > 0) await qc.invalidateQueries({ queryKey: ['task', 'one', t.id] });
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
    <View style={cs.foot}>
      <View style={cs.half}>
        <GhostButton title={vi.task.rework} onPress={() => setAsking(true)} />
      </View>
      <View style={cs.half}>
        <Button
          title={vi.task.approve}
          loading={review.isPending}
          disabled={queued !== null}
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
      disabled={queued !== null}
      onPress={() => receive.mutate({ id: t.id }, { onError: fail, onSuccess: done })}
    />
  ) : t.actions.submit ? (
    <Button
      title={vi.task.submit}
      loading={submit.isPending}
      disabled={queued !== null}
      onPress={send}
    />
  ) : undefined;

  return (
    <Screen
      bar={
        <AppBar
          title={t.title}
          sub={vi.task.detailSub(t.recipientName, dm(t.dueOn))}
          right={
            t.actions.edit ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => router.push({ pathname: '/SuaGiaoViec', params: { id: t.id } })}
                style={({ pressed }) => [cs.ac, pressed && { backgroundColor: color.primarySoft }]}
              >
                <Text style={cs.acText}>{vi.task.edit}</Text>
              </Pressable>
            ) : (
              <Badge text={badge.text} tone={badge.tone} />
            )
          }
        />
      }
      footer={footer}
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {t.status === 'in_progress' && t.reworkReason ? (
        <Strip text={vi.task.reworkReason(t.reworkReason)} />
      ) : null}
      <KV rows={rows} />
      <Panel title={vi.task.timeline}>
        <View>
          {t.events.map((e, i) => {
            const last = i === t.events.length - 1;
            return (
              <View key={`${e.kind}-${e.at}-${i}`} style={[cs.ts, last && cs.tsLast]}>
                {last ? null : <View style={cs.tsLine} />}
                <View style={[cs.dot, last && cs.dotNow]}>
                  {last ? (
                    <Text style={cs.dotText}>{i + 1}</Text>
                  ) : (
                    <Icon name="check" size={14} strokeWidth={3} color={color.success} />
                  )}
                </View>
                <View style={cs.tsText}>
                  <Text style={cs.tsTitle}>{eventTitle(e)}</Text>
                  <Text style={cs.tsSub}>
                    {vi.task.eventSub(formatDateTime(e.at), e.byName)}
                    {e.note && e.kind !== 'progress' ? ` · “${e.note}”` : ''}
                  </Text>
                </View>
              </View>
            );
          })}
        </View>
      </Panel>
      {t.resultValue || t.resultNote || t.submittedByName ? (
        <KV
          rows={[
            ...(t.resultValue ? [[vi.task.resultValue, t.resultValue] as [string, string]] : []),
            ...(t.resultNote ? [[vi.task.resultNote, t.resultNote] as [string, string]] : []),
          ]}
        />
      ) : null}
      {count > 0 || t.actions.submit ? (
        <Panel title={vi.task.photos} sub={vi.task.photoCount(count)}>
          <View style={cs.grid}>
            {shown.map((p, i) => (
              // Link ảnh ký sẵn có hạn: link mới (sau khi làm mới dữ liệu) vẽ lại ô, bỏ trạng thái lỗi cũ.
              <ResultPhoto key={`${p.id}:${p.url}`} url={p.url} label={vi.task.photoLabel(i + 1)} />
            ))}
            {waiting.map((p) => (
              <View key={p.id} style={cs.photoWrap}>
                <Image source={{ uri: p.uri }} style={cs.photoFill} />
                <Text style={cs.photoWait}>{vi.task.photoWaiting}</Text>
              </View>
            ))}
          </View>
          {stuck ? <FieldError text={vi.form.photoNotUploaded(stuck)} /> : null}
          <FieldError text={errors.photos} />
        </Panel>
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

const PHOTO_GAP = 8;

const cs = StyleSheet.create({
  foot: { flexDirection: 'row', gap: 12 },
  half: { flex: 1 },
  ac: {
    minHeight: size.touchTarget,
    minWidth: 64,
    marginRight: 8,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  acText: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  ts: { flexDirection: 'row', gap: 12, paddingBottom: 12 },
  tsLast: { paddingBottom: 0 },
  tsLine: {
    position: 'absolute',
    left: 11,
    top: 24,
    bottom: 0,
    borderLeftWidth: 2,
    borderLeftColor: color.border,
  },
  dot: {
    width: 24,
    height: 24,
    borderRadius: radius.pill,
    backgroundColor: color.successSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dotNow: { backgroundColor: color.primary },
  dotText: { fontSize: fontSize.small, color: color.textOnPrimary, fontFamily: fonts.heavy },
  tsText: { flex: 1, gap: 2 },
  tsTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  tsSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: PHOTO_GAP },
  photoWrap: { width: '31%', gap: 2 },
  photoFill: { width: '100%', aspectRatio: 1, borderRadius: radius.md },
  photoBox: {
    width: '100%',
    aspectRatio: 1,
    borderRadius: radius.md,
    overflow: 'hidden',
    backgroundColor: color.neutralSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  photoWait: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
});

/**
 * Ảnh kết quả đã tải lên: vẽ trong khung giống ảnh "Chờ tải lên" (ảnh đặt thẳng vào lưới không hiện trên iPhone),
 * nền xám khi đang tải, tải lỗi thì báo chữ thay vì để trống.
 */
function ResultPhoto({ url, label }: { url: string; label: string }) {
  const [failed, setFailed] = useState(false);
  // Đổi key để Image tải lại từ đầu khi người dùng chạm thử lại (sóng yếu làm hỏng lần tải trước).
  const [attempt, setAttempt] = useState(0);
  return (
    <View style={cs.photoWrap}>
      {failed ? (
        <Pressable
          style={cs.photoBox}
          accessibilityRole="button"
          accessibilityLabel={`${label}: ${vi.task.photoFailed}`}
          accessibilityHint={vi.task.photoRetry}
          onPress={() => {
            setFailed(false);
            setAttempt((n) => n + 1);
          }}
        >
          <Text style={cs.photoWait}>{vi.task.photoFailed}</Text>
          <Text style={cs.photoWait}>{vi.task.photoRetry}</Text>
        </Pressable>
      ) : (
        <View style={cs.photoBox}>
          <Image
            key={attempt}
            source={{ uri: url }}
            style={cs.photoFill}
            accessible
            accessibilityLabel={label}
            onError={() => setFailed(true)}
          />
        </View>
      )}
    </View>
  );
}
