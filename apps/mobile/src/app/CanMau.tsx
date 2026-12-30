import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import type { PhotoInput } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { Badge } from '@/components/production';
import { WaitingBadge } from '@/components/Waiting';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
  fonts,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useAddSample, useWeighBatch } from '@/hooks/useSales';
import { sampleOwner, takePhoto, uploadPending } from '@/lib/photos';
import { errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { normalizeQty } from '@/logic/production';
import { nextRoll, samplePassed, stepWeight, validWeight } from '@/logic/sales';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import { countedSamples, enoughSamples, type WeighView } from '@/logic/pending';

type YesNo = 'yes' | 'no';

/**
 * Cân & kiểm mẫu (CanMau, FN-23 B4): cuộn số gợi ý ngẫu nhiên (G6-16), chụp ảnh bắt buộc, khối lượng ± 0,1 kg, bó
 * chặt Có/Không; kết quả cuộn theo BR-01. Đủ số cuộn kiểm tối thiểu thì lô tự chuyển Chờ duyệt.
 */
export default function CanMau() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useWeighBatch(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  return <Weigh batch={q.data} />;
}

function Weigh({ batch: b }: { batch: WeighView }) {
  const add = useAddSample();
  const gps = useGps();
  const [sampleId, setSampleId] = useState(() => Crypto.randomUUID());
  const counted = countedSamples(b);
  // Lô bị trả lại: cân lại đúng cuộn Quản lý yêu cầu, không gợi ý cuộn khác.
  const suggest = (rolls: readonly { rollNo: number }[]) =>
    b.reviewedAt
      ? ''
      : String(nextRoll({ suggestedRolls: b.suggestedRolls, samples: rolls }) ?? '');
  const [roll, setRoll] = useState(() => suggest(counted));
  const [photo, setPhoto] = useState<{ uri: string; input: PhotoInput } | null>(null);
  const [weight, setWeight] = useState('');
  const [tight, setTight] = useState<YesNo | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [saved, setSaved] = useState<{ reason: QueuedReason; rollNo: number } | null>(null);
  const n = b.minSamples;
  const done = counted.length;
  const enough = enoughSamples(b);
  const draft = b.status === 'draft' && !enough;
  const returned = draft && !!b.reviewedAt;
  const passed =
    tight !== null && validWeight(normalizeQty(weight))
      ? samplePassed(normalizeQty(weight), b.minKg, b.maxKg, tight === 'yes')
      : null;

  const shoot = async () => {
    const at = await gps.get();
    const shot = await takePhoto(at);
    if (shot.status === 'denied') setBanner(vi.weigh.photoDenied);
    if (shot.status === 'ok') {
      setPhoto({ uri: shot.uri, input: shot.input });
      setErrors((e) => ({ ...e, photo: '' }));
    }
  };

  const save = (next: boolean) => {
    if (add.isPending) return;
    const e: Record<string, string> = {};
    if (!/^\d{1,9}$/.test(roll.trim())) e.rollNo = vi.weigh.rollInvalid;
    if (!photo) e.photo = vi.weigh.photoMissing;
    if (!validWeight(normalizeQty(weight))) e.weightKg = vi.weigh.weightInvalid;
    if (!tight) e.tight = vi.weigh.tight;
    setErrors(e);
    if (Object.values(e).some(Boolean) || !photo || !tight) return;
    const rollNo = Number(roll.trim());
    setBanner(null);
    setSaved(null);
    add.mutate(
      {
        batchId: b.id,
        body: {
          id: sampleId,
          rollNo,
          weightKg: normalizeQty(weight),
          tight: tight === 'yes',
          photo: { ...photo.input, id: sampleId },
          baseUpdatedAt: b.updatedAt,
        },
        photo: { id: sampleId, owner: sampleOwner(b.id), uri: photo.uri },
      },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          setErrors(f);
          setBanner(Object.keys(f).length > 0 ? errorListText(f) : loginErrorText(err));
        },
        onSuccess: (r) => {
          // Tải ngay lỗi (SQLite, mạng) thì ảnh vẫn trong hàng đợi, useOutboxSync thử lại sau.
          void uploadPending().catch(() => undefined);
          // Cân lại một cuộn thì thay lần trước, không tính thêm.
          const weighed = [...counted.filter((x) => x.rollNo !== rollNo), { rollNo }];
          if (!next || weighed.length >= n) {
            router.replace('/DSThuGom');
            return;
          }
          if (r.status === 'queued') setSaved({ reason: r.reason, rollNo });
          setSampleId(Crypto.randomUUID());
          setPhoto(null);
          setWeight('');
          setTight(null);
          setRoll(suggest(weighed));
        },
      },
    );
  };

  const kgBox = (
    <View style={[st.kgBox, errors.weightKg ? st.bad : null]}>
      <TextInput
        accessibilityLabel={vi.weigh.weight}
        keyboardType="decimal-pad"
        value={weight}
        onChangeText={setWeight}
        placeholder="0,0"
        placeholderTextColor={color.textDisabled}
        style={st.kgInput}
      />
      <Text style={st.kgUnit}>{vi.weigh.kg}</Text>
    </View>
  );
  return (
    <Screen
      bar={<AppBar title={vi.weigh.title} sub={vi.weigh.sub(b.code, vi.weigh.status[b.status])} />}
      footer={
        draft ? (
          <View style={st.foot}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.weigh.saveDraft} onPress={() => save(false)} />
            </View>
            <View style={{ flex: 1.5 }}>
              <Button
                title={vi.weigh.saveNext}
                onPress={() => save(true)}
                loading={add.isPending}
              />
            </View>
          </View>
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {saved ? (
        <Strip text={`${vi.weigh.savedNext(saved.rollNo)}. ${queuedText(saved.reason)}`} />
      ) : null}
      {returned ? (
        <Strip text={b.reviewNote ? vi.weigh.returnedNote(b.reviewNote) : vi.weigh.returned} />
      ) : null}
      {enough ? <Strip text={vi.weigh.enoughWaiting} /> : null}
      {b.status !== 'draft' ? <Strip text={vi.weigh.sentReview} /> : null}
      <Strip text={vi.weigh.rule(formatNumber(b.minKg), formatNumber(b.maxKg))} />
      <View style={st.lotRow}>
        <Text style={st.lot}>{vi.weigh.lot(formatNumber(b.totalRolls), n)}</Text>
        <Text style={st.lotNow}>{vi.weigh.progress(Math.min(done + 1, n), n)}</Text>
      </View>
      <View style={st.segs}>
        {Array.from({ length: n }, (_, i) => {
          const x = counted[i];
          const bg = x
            ? x.passed
              ? color.brand
              : color.danger
            : i === done
              ? color.primaryBorder
              : color.divider;
          return <View key={i} style={[st.seg, { backgroundColor: bg }]} />;
        })}
      </View>
      {draft ? (
        <Card style={st.current}>
          <View style={st.rollRow}>
            <View style={{ flex: 1, gap: 2 }}>
              <Text style={st.rollLabel}>{vi.weigh.rollNo}</Text>
              <View style={st.rollInputRow}>
                <Text style={st.rollHash}>#</Text>
                <TextInput
                  accessibilityLabel={vi.weigh.rollNo}
                  keyboardType="number-pad"
                  value={roll}
                  onChangeText={setRoll}
                  style={st.rollInput}
                />
              </View>
            </View>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={photo ? vi.weigh.retake : vi.weigh.takePhoto}
              onPress={() => void shoot()}
              style={[st.photo, errors.photo ? st.bad : null]}
            >
              {photo ? (
                <Image source={{ uri: photo.uri }} style={st.photoImg} />
              ) : (
                <>
                  <Icon name="camera" size={24} color={color.primary} />
                  <Text style={st.photoText}>{vi.weigh.takePhoto}</Text>
                </>
              )}
            </Pressable>
          </View>
          {errors.rollNo ? <Text style={st.err}>{errors.rollNo}</Text> : null}
          {errors.photo ? <Text style={st.err}>{errors.photo}</Text> : null}
          <View style={st.group}>
            <Text style={st.label}>{vi.weigh.weight}</Text>
            <View style={st.kgRow}>
              <Stepper
                text="−"
                label={vi.weigh.minus}
                onPress={() => setWeight((w) => stepWeight(normalizeQty(w), -1))}
              />
              {kgBox}
              <Stepper
                text="+"
                label={vi.weigh.plus}
                onPress={() => setWeight((w) => stepWeight(normalizeQty(w), 1))}
              />
            </View>
            {errors.weightKg ? <Text style={st.err}>{errors.weightKg}</Text> : null}
          </View>
          <View style={st.group}>
            <Text style={st.label}>{vi.weigh.tight}</Text>
            <View style={st.toggles} accessibilityRole="radiogroup">
              {(['yes', 'no'] as const).map((v) => (
                <Pressable
                  key={v}
                  accessibilityRole="radio"
                  accessibilityState={{ selected: tight === v }}
                  onPress={() => setTight(v)}
                  style={[st.toggle, tight === v && st.toggleOn, errors.tight ? st.bad : null]}
                >
                  <Text style={[st.toggleText, tight === v && st.toggleTextOn]}>
                    {v === 'yes' ? vi.weigh.yes : vi.weigh.no}
                  </Text>
                </Pressable>
              ))}
            </View>
            {errors.tight ? <Text style={st.err}>{errors.tight}</Text> : null}
          </View>
          <View
            style={[
              st.result,
              passed === null ? st.resultNone : passed ? st.resultOk : st.resultBad,
            ]}
          >
            <Text style={[st.resultText, passed === false && st.resultTextBad]}>
              {vi.weigh.result}
            </Text>
            {passed === null ? null : (
              <Text style={[st.resultValue, !passed && st.resultTextBad]}>
                {passed ? vi.weigh.passed : vi.weigh.failed}
              </Text>
            )}
          </View>
        </Card>
      ) : null}
      {b.samples.length > 0 ? (
        <>
          <SectionLabel text={vi.weigh.weighed} />
          <Card style={st.samples}>
            {b.samples.map((x, i) => (
              <View key={x.id} style={[st.sample, i > 0 && st.sampleLine]}>
                <Text style={st.sampleNo}>{vi.weigh.rollTag(x.rollNo)}</Text>
                <Text style={st.sampleMeta}>
                  {vi.weigh.sampleMeta(formatNumber(x.weightKg), x.tight)}
                </Text>
                <WaitingBadge waiting={x.waiting} />
                <Badge
                  text={x.passed ? vi.weigh.passed : vi.weigh.failed}
                  tone={x.passed ? 'ok' : 'danger'}
                />
              </View>
            ))}
          </Card>
        </>
      ) : null}
    </Screen>
  );
}

function Stepper({ text, label, onPress }: { text: string; label: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={onPress}
      style={({ pressed }) => [st.stepper, pressed && { backgroundColor: color.primarySoft }]}
    >
      <Text style={st.stepperText}>{text}</Text>
    </Pressable>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: 10 },
  lotRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'baseline' },
  lot: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  lotNow: { fontSize: 15, color: color.primary, fontFamily: fonts.heavy },
  segs: { flexDirection: 'row', gap: space[1] },
  seg: { flex: 1, height: 6, borderRadius: radius.md },
  current: { gap: 14, borderWidth: 2, borderColor: color.brand },
  rollRow: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  rollLabel: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  rollInputRow: { flexDirection: 'row', alignItems: 'center' },
  rollHash: { fontSize: 26, color: color.text, fontFamily: fonts.heavy },
  rollInput: {
    flex: 1,
    minHeight: size.touchTarget,
    padding: 0,
    fontSize: 26,
    letterSpacing: -0.8,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  photo: {
    width: 88,
    height: 72,
    borderRadius: 14,
    borderWidth: 1.5,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    backgroundColor: color.rowHighlight,
    alignItems: 'center',
    justifyContent: 'center',
    gap: 2,
    overflow: 'hidden',
  },
  photoImg: { width: '100%', height: '100%' },
  photoText: { fontSize: fontSize.caption, color: color.primary, fontFamily: fonts.bold },
  group: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  kgRow: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  kgBox: {
    flex: 1,
    height: 52,
    borderRadius: 14,
    borderWidth: 1,
    borderColor: color.border,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
  },
  kgInput: {
    minWidth: 72,
    padding: 0,
    textAlign: 'center',
    fontSize: 28,
    letterSpacing: -0.8,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  kgUnit: { fontSize: fontSize.body, color: color.textMuted, fontFamily: fonts.bold },
  stepper: {
    width: 52,
    height: 52,
    borderRadius: 14,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepperText: { fontSize: 22, color: color.primary, fontFamily: fonts.bold },
  toggles: { flexDirection: 'row', gap: 10 },
  toggle: {
    flex: 1,
    height: 48,
    borderRadius: radius.lg,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  toggleOn: { backgroundColor: color.primary, borderColor: color.primary },
  toggleText: { fontSize: fontSize.body, color: color.textMuted, fontFamily: fonts.bold },
  toggleTextOn: { color: color.textOnPrimary },
  bad: { borderColor: color.danger },
  err: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  result: {
    height: 48,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 14,
    borderRadius: radius.lg,
  },
  resultNone: { backgroundColor: color.neutralSoft },
  resultOk: { backgroundColor: color.successSoft },
  resultBad: { backgroundColor: color.dangerSoft },
  resultText: { fontSize: fontSize.body, color: color.success, fontFamily: fonts.regular },
  resultValue: { fontSize: fontSize.body, color: color.success, fontFamily: fonts.bold },
  resultTextBad: { color: color.danger },
  samples: { gap: 0, paddingVertical: space[1], paddingHorizontal: space[4] },
  sample: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minHeight: 44,
    paddingVertical: space[2],
  },
  sampleLine: { borderTopWidth: 1, borderTopColor: color.divider },
  sampleNo: { width: 52, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  sampleMeta: { flex: 1, fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
});
