import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, Text, View } from 'react-native';
import type { PhotoInput, WeighBatch } from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { color, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Chips, s } from '@/components/production';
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
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { htx } from '@/hooks/useProduction';
import { useAddSample, useWeighBatch } from '@/hooks/useSales';
import { queueUpload, sampleOwner, takePhoto } from '@/lib/photos';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { normalizeQty } from '@/logic/production';
import { nextRoll, samplePassed, stepWeight, validWeight } from '@/logic/sales';

type YesNo = 'yes' | 'no';

/**
 * Cân & kiểm mẫu (CanMau, FN-23 B4): cuộn số gợi ý ngẫu nhiên (G6-16), chụp ảnh bắt buộc, khối lượng ± 0,1 kg, bó
 * chặt Có/Không; kết quả cuộn theo BR-01. Đủ số cuộn kiểm tối thiểu thì lô tự chuyển Chờ duyệt.
 */
export default function CanMau() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useWeighBatch(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  return <Weigh batch={q.data} />;
}

function Weigh({ batch: b }: { batch: WeighBatch }) {
  const add = useAddSample();
  const gps = useGps();
  const [sampleId, setSampleId] = useState(() => Crypto.randomUUID());
  const [roll, setRoll] = useState(() => String(nextRoll(b) ?? ''));
  const [photo, setPhoto] = useState<{ uri: string; input: PhotoInput } | null>(null);
  const [weight, setWeight] = useState('');
  const [tight, setTight] = useState<YesNo | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const draft = b.status === 'draft';
  const n = b.minSamples;
  const done = b.samples.length;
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
    const e: Record<string, string> = {};
    if (!/^\d{1,9}$/.test(roll.trim())) e.rollNo = vi.weigh.rollInvalid;
    if (!photo) e.photo = vi.weigh.photoMissing;
    if (!validWeight(normalizeQty(weight))) e.weightKg = vi.weigh.weightInvalid;
    if (!tight) e.tight = vi.weigh.tight;
    setErrors(e);
    if (Object.values(e).some(Boolean) || !photo || !tight) return;
    add.mutate(
      {
        batchId: b.id,
        body: {
          id: sampleId,
          rollNo: Number(roll.trim()),
          weightKg: normalizeQty(weight),
          tight: tight === 'yes',
          photo: { ...photo.input, id: sampleId },
        },
      },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          setErrors(f);
          setBanner(Object.keys(f).length > 0 ? null : loginErrorText(err));
        },
        onSuccess: async (r) => {
          await queueUpload(htx(), sampleOwner(b.id), sampleId, photo.uri);
          if (r.status === 'queued') {
            setQueued(true);
            return;
          }
          if (!next || done + 1 >= n) {
            router.replace('/DSThuGom');
            return;
          }
          setSampleId(Crypto.randomUUID());
          setPhoto(null);
          setWeight('');
          setTight(null);
          setRoll('');
        },
      },
    );
  };

  return (
    <Screen
      bar={<AppBar title={vi.weigh.title} sub={vi.weigh.sub(b.code, vi.weigh.status[b.status])} />}
      footer={
        draft ? (
          <View style={[s.row, { gap: space[2] }]}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.weigh.saveDraft} onPress={() => save(false)} />
            </View>
            <View style={{ flex: 1 }}>
              <Button
                title={vi.weigh.saveNext}
                onPress={() => save(true)}
                loading={add.isPending}
                disabled={queued}
              />
            </View>
          </View>
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {!draft ? <Strip text={vi.weigh.sentReview} /> : null}
      <Strip text={vi.weigh.rule(formatNumber(b.minKg), formatNumber(b.maxKg))} />
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <Text style={s.strong}>{vi.weigh.lot(formatNumber(b.totalRolls), n)}</Text>
        <Text style={s.strong}>{vi.weigh.progress(Math.min(done + 1, n), n)}</Text>
      </View>
      <View style={[s.row, { gap: 2 }]}>
        {Array.from({ length: n }, (_, i) => {
          const x = b.samples[i];
          return (
            <View
              key={i}
              style={{
                flex: 1,
                height: 6,
                borderRadius: radius.pill,
                backgroundColor: x ? (x.passed ? color.success : color.danger) : color.neutralSoft,
              }}
            />
          );
        })}
      </View>
      {draft ? (
        <Card style={{ gap: space[2] }}>
          <TextField
            label={vi.weigh.rollNo}
            keyboardType="number-pad"
            value={roll}
            onChangeText={setRoll}
            error={errors.rollNo}
            right={<Text style={s.muted}>{`/ ${formatNumber(b.totalRolls)}`}</Text>}
          />
          {photo ? (
            <Image
              source={{ uri: photo.uri }}
              style={{ width: '100%', height: 160, borderRadius: radius.md }}
            />
          ) : null}
          <GhostButton
            title={photo ? vi.weigh.retake : vi.weigh.takePhoto}
            onPress={() => void shoot()}
          />
          {errors.photo ? <ErrorBanner title={vi.weigh.takePhoto} text={errors.photo} /> : null}
          <TextField
            label={vi.weigh.weight}
            required
            keyboardType="decimal-pad"
            value={weight}
            onChangeText={setWeight}
            error={errors.weightKg}
            right={
              <View style={[s.row, { gap: space[1] }]}>
                <Stepper
                  text="−"
                  onPress={() => setWeight((w) => stepWeight(normalizeQty(w), -1))}
                />
                <Stepper
                  text="+"
                  onPress={() => setWeight((w) => stepWeight(normalizeQty(w), 1))}
                />
              </View>
            }
          />
          <SectionLabel text={vi.weigh.tight} />
          <Chips<YesNo>
            options={[
              { value: 'yes', label: vi.weigh.yes },
              { value: 'no', label: vi.weigh.no },
            ]}
            value={tight}
            onChange={setTight}
          />
          {errors.tight ? <ErrorBanner title={vi.weigh.tight} text={errors.tight} /> : null}
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>{vi.weigh.result}</Text>
            {passed === null ? null : (
              <Badge
                text={passed ? vi.weigh.passed : vi.weigh.failed}
                tone={passed ? 'ok' : 'danger'}
              />
            )}
          </View>
        </Card>
      ) : null}
      <SectionLabel text={vi.weigh.weighed} />
      {b.samples.map((x) => (
        <View key={x.id} style={[s.item, s.row, { justifyContent: 'space-between' }]}>
          <Text style={s.strong}>
            {vi.weigh.sampleRow(x.rollNo, formatNumber(x.weightKg), x.tight)}
          </Text>
          <Badge
            text={x.passed ? vi.weigh.passed : vi.weigh.failed}
            tone={x.passed ? 'ok' : 'danger'}
          />
        </View>
      ))}
    </Screen>
  );
}

function Stepper({ text, onPress }: { text: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={{
        minWidth: 44,
        minHeight: 44,
        alignItems: 'center',
        justifyContent: 'center',
        borderRadius: radius.md,
        backgroundColor: color.primarySoft,
      }}
    >
      <Text style={s.checkLabel}>{text}</Text>
    </Pressable>
  );
}
