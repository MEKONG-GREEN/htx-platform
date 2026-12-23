import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';
import type { WeighBatch } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  KV,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useHome } from '@/hooks/usePlatform';
import { htx } from '@/hooks/useProduction';
import { useAddBatchPhoto, useReviewBatch, useWeighBatch } from '@/hooks/useSales';
import { batchOwner, queueUpload, takePhoto, uploadPending } from '@/lib/photos';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, isManager } from '@/logic/production';
import { checkReview } from '@/logic/sales';
import { queuedText, type QueuedReason } from '@/logic/outbox';

type Result = 'passed' | 'failed';

/**
 * Duyệt kết quả lô (DuyetLo, FN-23 B5, AC-03): chỉ Quản lý HTX. Có cuộn không chuẩn thì bắt buộc ý kiến. Đạt: bước
 * Cân mẫu tự Xong, mở Nhập kho; Không đạt: phiếu kết thúc, không nhập kho; Trả lại để sửa: phiếu về Chờ cân (BR-04).
 */
export default function DuyetLo() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useWeighBatch(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <Review batch={q.data} />;
}

function Review({ batch: b }: { batch: WeighBatch }) {
  const home = useHome();
  const review = useReviewBatch();
  const addPhoto = useAddBatchPhoto();
  const gps = useGps();
  const [result, setResult] = useState<Result | null>(null);
  const [note, setNote] = useState('');
  const [showSamples, setShowSamples] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  // Mất mạng: kết quả duyệt nằm trong hàng đợi; ở lại màn báo cho người duyệt, ẩn nút để không gửi lại.
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const manager = isManager(home.data);
  const open = b.status === 'waiting_review' && manager && !queued;
  const failed = b.samples.filter((x) => !x.passed).length;

  const send = (r: Result | 'returned') => {
    const e = r === 'returned' ? {} : checkReview(result, note, b);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0) return;
    review.mutate(
      { batchId: b.id, body: { result: r, ...(note.trim() ? { note: note.trim() } : {}) } },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          setErrors(f);
          setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(err));
        },
        onSuccess: (res) => {
          if (res.status === 'queued') setQueued(res.reason);
          else router.replace('/DSThuGom');
        },
      },
    );
  };

  const shoot = async () => {
    const at = await gps.get();
    const shot = await takePhoto(at);
    if (shot.status === 'denied') setBanner(vi.weigh.photoDenied);
    if (shot.status !== 'ok') return;
    addPhoto.mutate(
      { batchId: b.id, body: shot.input },
      {
        onError: (e) => setBanner(loginErrorText(e)),
        onSuccess: () =>
          void queueUpload(htx(), batchOwner(b.id), shot.input.id, shot.uri)
            .then(() => uploadPending())
            .catch(() => undefined),
      },
    );
  };

  const stat = (label: string, value: string, ok = false) => (
    <View style={st.stat}>
      <Text style={[st.statValue, ok && { color: color.primary }]}>{value}</Text>
      <Text style={st.statLabel}>{label}</Text>
    </View>
  );

  return (
    <Screen
      bar={
        <AppBar
          title={vi.weigh.reviewTitle}
          sub={b.code}
          right={
            <View style={st.barBadge}>
              <Badge
                text={vi.weigh.status[b.status]}
                tone={
                  b.status === 'passed' ? 'ok' : b.status === 'waiting_review' ? 'info' : 'danger'
                }
              />
            </View>
          }
        />
      }
      footer={
        open ? (
          <View style={st.foot}>
            <Pressable
              accessibilityRole="button"
              onPress={() => send('returned')}
              style={({ pressed }) => [
                st.returnBtn,
                pressed && { backgroundColor: color.dangerSoft },
              ]}
            >
              <Text style={st.returnText}>{vi.weigh.returnFix}</Text>
            </Pressable>
            <View style={{ flex: 1.5 }}>
              <Button
                title={vi.weigh.approve}
                onPress={() => result && send(result)}
                loading={review.isPending}
                disabled={!result}
              />
            </View>
          </View>
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {!manager ? <Strip text={vi.weigh.managerOnly} /> : null}
      {b.reviewedByName ? (
        <Strip text={vi.weigh.reviewed(vi.weigh.status[b.status], b.reviewedByName)} />
      ) : null}
      <KV
        rows={[
          [vi.weigh.point, b.collectionPoint],
          [vi.weigh.weighedOn, dmy(b.weighedOn)],
          [vi.weigh.weighedBy, b.weighedByName],
          [vi.weigh.tickets, vi.weigh.ticketsValue(b.tickets.length, formatNumber(b.totalRolls))],
        ]}
      />
      <Card style={{ gap: 10 }}>
        <View style={st.stats}>
          {stat(vi.weigh.statSamples, String(b.samples.length))}
          {stat(vi.weigh.statPassed, String(b.passedCount), true)}
          {stat(vi.weigh.statAvg, b.avgKg ? vi.weigh.statAvgValue(formatNumber(b.avgKg)) : '–')}
        </View>
        <View style={st.confirmRow}>
          <Badge text={vi.weigh.needConfirm} tone={failed > 0 ? 'danger' : 'ok'} />
          <Text style={st.muted}>
            {failed > 0 ? vi.weigh.failedCount(failed) : vi.weigh.allPassed}
          </Text>
        </View>
        <LinkButton
          title={showSamples ? vi.weigh.hideSamples : vi.weigh.viewSamples(b.samples.length)}
          onPress={() => setShowSamples((v) => !v)}
        />
        {showSamples
          ? b.samples.map((x) => (
              <View key={x.id} style={st.sample}>
                {x.photo.url ? <Image source={{ uri: x.photo.url }} style={st.thumb} /> : null}
                <Text style={st.sampleText}>
                  {vi.weigh.sampleRow(x.rollNo, formatNumber(x.weightKg), x.tight)}
                </Text>
                <Badge
                  text={x.passed ? vi.weigh.passed : vi.weigh.failed}
                  tone={x.passed ? 'ok' : 'danger'}
                />
              </View>
            ))
          : null}
      </Card>
      {open ? (
        <>
          <View style={{ gap: space[2] }}>
            <Text style={st.label}>
              {vi.weigh.lotResult}
              <Text style={st.star}> *</Text>
            </Text>
            <View style={st.options} accessibilityRole="radiogroup">
              {(['passed', 'failed'] as const).map((v) => {
                const on = result === v;
                return (
                  <Pressable
                    key={v}
                    accessibilityRole="radio"
                    accessibilityState={{ selected: on }}
                    onPress={() => setResult(v)}
                    style={[st.option, on && st.optionOn, errors.result ? st.bad : null]}
                  >
                    {on ? (
                      <Icon name="check" size={20} strokeWidth={2.4} color={color.textOnPrimary} />
                    ) : null}
                    <Text style={[st.optionText, on && st.optionTextOn]}>
                      {v === 'passed' ? vi.weigh.lotPassed : vi.weigh.lotFailed}
                    </Text>
                  </Pressable>
                );
              })}
            </View>
            {errors.result ? <Text style={st.err}>{errors.result}</Text> : null}
          </View>
          <TextField
            label={vi.weigh.note}
            multiline
            value={note}
            onChangeText={setNote}
            error={errors.note}
            style={st.area}
          />
          <Pressable
            accessibilityRole="button"
            onPress={() => void shoot()}
            style={({ pressed }) => [
              st.photoBtn,
              pressed && { backgroundColor: color.primarySoft },
            ]}
          >
            <Icon name="camera" size={20} color={color.primary} />
            <Text style={st.photoText}>{vi.weigh.sitePhotos(b.photos.length)}</Text>
          </Pressable>
        </>
      ) : null}
      {b.photos.length > 0 ? (
        <View style={st.photos}>
          {b.photos.map((p) =>
            p.url ? <Image key={p.id} source={{ uri: p.url }} style={st.photo} /> : null,
          )}
        </View>
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  barBadge: { marginRight: space[2] },
  foot: { flexDirection: 'row', gap: 10 },
  returnBtn: {
    flex: 1,
    minHeight: size.buttonHeight,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.dangerBorder,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[2],
  },
  returnText: { fontSize: fontSize.body, color: color.danger, fontFamily: fonts.bold },
  stats: { flexDirection: 'row', gap: space[2] },
  stat: {
    flex: 1,
    alignItems: 'center',
    paddingVertical: 10,
    paddingHorizontal: space[1],
    borderRadius: radius.lg,
    backgroundColor: color.surfaceAlt,
  },
  statValue: { fontSize: 22, letterSpacing: -0.6, color: color.text, fontFamily: fonts.heavy },
  statLabel: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    textAlign: 'center',
  },
  confirmRow: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: space[2] },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  sample: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingVertical: space[2],
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  thumb: { width: 56, height: 56, borderRadius: radius.md },
  sampleText: { flex: 1, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  options: { flexDirection: 'row', gap: 10 },
  option: {
    flex: 1,
    minHeight: 56,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: space[2],
    borderRadius: 14,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    paddingHorizontal: space[2],
  },
  optionOn: { backgroundColor: color.primary, borderColor: color.primary },
  optionText: { fontSize: fontSize.body, color: color.textMuted, fontFamily: fonts.bold },
  optionTextOn: { color: color.textOnPrimary },
  bad: { borderColor: color.danger },
  err: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  area: { minHeight: 84, paddingTop: 12, textAlignVertical: 'top' },
  photoBtn: {
    minHeight: size.buttonHeight,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: space[2],
    borderRadius: radius.lg,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.rowHighlight,
  },
  photoText: { fontSize: 15, color: color.primary, fontFamily: fonts.bold },
  photos: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  photo: { width: 72, height: 72, borderRadius: radius.md },
});
