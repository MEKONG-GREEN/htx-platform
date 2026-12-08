import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Text, View } from 'react-native';
import type { WeighBatch } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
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
import { useHome } from '@/hooks/usePlatform';
import { htx } from '@/hooks/useProduction';
import { useAddBatchPhoto, useReviewBatch, useWeighBatch } from '@/hooks/useSales';
import { batchOwner, queueUpload, takePhoto } from '@/lib/photos';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, isManager } from '@/logic/production';
import { checkReview } from '@/logic/sales';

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
  const manager = isManager(home.data);
  const open = b.status === 'waiting_review' && manager;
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
          setBanner(
            errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(err),
          );
        },
        onSuccess: () => router.replace('/DSThuGom'),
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
        onSuccess: () => void queueUpload(htx(), batchOwner(b.id), shot.input.id, shot.uri),
      },
    );
  };

  const stat = (label: string, value: string) => (
    <Card style={{ flex: 1, gap: space[1], alignItems: 'center' }}>
      <Text style={s.checkLabel}>{value}</Text>
      <Text style={s.muted}>{label}</Text>
    </Card>
  );

  return (
    <Screen
      bar={
        <AppBar
          title={vi.weigh.reviewTitle}
          sub={b.code}
          right={
            <Badge
              text={vi.weigh.status[b.status]}
              tone={b.status === 'passed' ? 'ok' : 'danger'}
            />
          }
        />
      }
      footer={
        open ? (
          <View style={[s.row, { gap: space[2] }]}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.weigh.returnFix} onPress={() => send('returned')} />
            </View>
            <View style={{ flex: 1 }}>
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
      <View style={[s.row, { gap: space[2] }]}>
        {stat(vi.weigh.statSamples, String(b.samples.length))}
        {stat(vi.weigh.statPassed, String(b.passedCount))}
        {stat(vi.weigh.statAvg, b.avgKg ? vi.weigh.statAvgValue(formatNumber(b.avgKg)) : '–')}
      </View>
      <Card style={{ gap: space[1] }}>
        <Text style={s.checkLabel}>{vi.weigh.needConfirm}</Text>
        <Text style={s.muted}>
          {failed > 0 ? vi.weigh.failedCount(failed) : vi.weigh.allPassed}
        </Text>
        <LinkButton
          title={showSamples ? vi.weigh.hideSamples : vi.weigh.viewSamples(b.samples.length)}
          onPress={() => setShowSamples((v) => !v)}
        />
      </Card>
      {showSamples
        ? b.samples.map((x) => (
            <View key={x.id} style={[s.item, s.row, { gap: space[2] }]}>
              {x.photo.url ? (
                <Image
                  source={{ uri: x.photo.url }}
                  style={{ width: 56, height: 56, borderRadius: radius.md }}
                />
              ) : null}
              <Text style={[s.strong, { flex: 1 }]}>
                {vi.weigh.sampleRow(x.rollNo, formatNumber(x.weightKg), x.tight)}
              </Text>
              <Badge
                text={x.passed ? vi.weigh.passed : vi.weigh.failed}
                tone={x.passed ? 'ok' : 'danger'}
              />
            </View>
          ))
        : null}
      {open ? (
        <>
          <SectionLabel text={vi.weigh.lotResult} />
          <Chips<Result>
            options={[
              { value: 'passed', label: vi.weigh.lotPassed },
              { value: 'failed', label: vi.weigh.lotFailed },
            ]}
            value={result}
            onChange={setResult}
          />
          {errors.result ? <ErrorBanner title={vi.weigh.lotResult} text={errors.result} /> : null}
          <TextField
            label={vi.weigh.note}
            multiline
            value={note}
            onChangeText={setNote}
            error={errors.note}
          />
          <GhostButton title={vi.weigh.sitePhotos(b.photos.length)} onPress={() => void shoot()} />
        </>
      ) : null}
      {b.photos.length > 0 ? (
        <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>
          {b.photos.map((p) =>
            p.url ? (
              <Image
                key={p.id}
                source={{ uri: p.url }}
                style={{ width: 72, height: 72, borderRadius: radius.md }}
              />
            ) : null,
          )}
        </View>
      ) : null}
    </Screen>
  );
}
