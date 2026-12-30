import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import { ApiClientError, type HtxProfile, type HtxProfileInput } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { LandUseEditor } from '@/components/LandUseEditor';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import {
  AppBar,
  Card,
  DoneView,
  ErrorBanner,
  fonts,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import {
  useCommunes,
  useCrops,
  useProfile,
  useProvinces,
  useSaveProfile,
} from '@/hooks/usePlatform';
import {
  checkAreas,
  errorCount,
  errorListText,
  fieldErrors,
  type FieldErrors,
  type LandUseRow,
} from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { SubmitResult } from '@/lib/outbox';

/** Artboard KhaiBaoHTX, KhaiBaoHTXLoi, KhaiBaoHTXXong (FN-12 B2, B3, B5). Chỉ Quản lý HTX vào được màn này. */
export default function KhaiBaoHTX() {
  const profile = useProfile();
  if (profile.isPending) return <Loading />;
  if (profile.isLoadingError) return <LoadError onRetry={() => void profile.refetch()} />;
  return <Form profile={profile.data} />;
}

function Form({ profile }: { profile: HtxProfile }) {
  const provinces = useProvinces();
  const crops = useCrops();
  const [f, setF] = useState({
    registrationNo: profile.registrationNo ?? '',
    provinceCode: profile.provinceCode ?? '',
    communeCode: profile.communeCode ?? '',
    hamlet: profile.hamlet ?? '',
    streetAddress: profile.streetAddress ?? '',
    representative: profile.representative ?? '',
    representativePhone: profile.representativePhone ?? '',
    householdCount: profile.householdCount != null ? String(profile.householdCount) : '',
    hqLat: profile.hqLat ?? '',
    hqLng: profile.hqLng ?? '',
  });
  // Diện tích theo cây trồng của phiên bản hiện hành; khai trước khi có cây trồng thì để trống cho nhập lại.
  const [areas, setAreas] = useState<LandUseRow[]>(() =>
    profile.areas.map((a) => ({ cropId: a.cropId, areaHa: a.areaHa })),
  );
  const [errors, setErrors] = useState<FieldErrors>({});
  const [done, setDone] = useState<SubmitResult<HtxProfile> | null>(null);
  const communes = useCommunes(f.provinceCode || null);
  const save = useSaveProfile();
  const gps = useGps();
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));

  const submit = () => {
    const local = checkAreas(areas);
    setErrors(local);
    if (errorCount(local) > 0) return;
    const opt = (s: string) => (s.trim() ? s.trim() : undefined);
    const body: HtxProfileInput = {
      registrationNo: f.registrationNo,
      provinceCode: f.provinceCode,
      communeCode: f.communeCode,
      hamlet: opt(f.hamlet),
      streetAddress: opt(f.streetAddress),
      representative: f.representative,
      representativePhone: f.representativePhone,
      householdCount: f.householdCount.trim() ? Number(f.householdCount) : null,
      hqLat: opt(f.hqLat),
      hqLng: opt(f.hqLng),
      areas: areas.map((a) => ({ cropId: a.cropId, areaHa: a.areaHa.trim().replace(',', '.') })),
    };
    save.mutate(body, {
      onSuccess: setDone,
      onError: (e) => {
        if (e instanceof ApiClientError && e.code === 'TERMS_NOT_ACCEPTED')
          router.replace('/DieuKhoan');
        else setErrors(fieldErrors(e));
      },
    });
  };

  if (done)
    return (
      <KhaiBaoHTXXong
        saved={done.status === 'sent' ? done.data : null}
        fallbackName={profile.name}
        queued={done.status === 'queued' ? done.reason : null}
      />
    );

  const n = errorCount(errors);
  const other = save.isError && n === 0 ? loginErrorText(save.error) : null;

  return (
    <Screen
      bar={<AppBar title={vi.declare.title} sub={vi.declare.sub} />}
      footer={<Button title={vi.declare.save} onPress={submit} loading={save.isPending} />}
    >
      {n > 0 ? (
        <ErrorBanner text={errorListText(errors, vi.form.errorCount(n))} />
      ) : other ? (
        <ErrorBanner text={other} />
      ) : (
        <Strip text={vi.declare.strip} />
      )}
      <Card>
        <TextField label={vi.declare.name} value={profile.name} editable={false} />
        <TextField
          label={vi.declare.regNo}
          required
          value={f.registrationNo}
          onChangeText={set('registrationNo')}
          error={errors.registrationNo}
        />
        <SelectField
          label={vi.declare.province}
          required
          value={f.provinceCode || null}
          options={(provinces.data ?? []).map((p) => ({ value: p.code, label: p.name }))}
          onChange={(v) =>
            setF((x) => ({
              ...x,
              provinceCode: v,
              communeCode: v === x.provinceCode ? x.communeCode : '',
            }))
          }
          error={errors.provinceCode}
        />
        <SelectField
          label={vi.declare.commune}
          required
          value={f.communeCode || null}
          disabled={!f.provinceCode}
          placeholder={f.provinceCode ? vi.admin.choose : vi.declare.communeFirst}
          options={(communes.data ?? []).map((c) => ({ value: c.code, label: c.name }))}
          onChange={set('communeCode')}
          error={errors.communeCode}
        />
        <TextField
          label={vi.declare.hamlet}
          value={f.hamlet}
          onChangeText={set('hamlet')}
          error={errors.hamlet}
        />
        <TextField
          label={vi.declare.street}
          value={f.streetAddress}
          onChangeText={set('streetAddress')}
          error={errors.streetAddress}
        />
        <TextField
          label={vi.declare.representative}
          required
          value={f.representative}
          onChangeText={set('representative')}
          error={errors.representative}
        />
        <TextField
          label={vi.declare.phone}
          required
          keyboardType="phone-pad"
          value={f.representativePhone}
          onChangeText={set('representativePhone')}
          error={errors.representativePhone}
        />
        <TextField
          label={vi.declare.households}
          keyboardType="number-pad"
          value={f.householdCount}
          onChangeText={set('householdCount')}
          error={errors.householdCount}
          right={<Text style={styles.unit}>{vi.declare.householdUnit}</Text>}
        />
      </Card>
      <LandUseEditor
        rows={areas}
        crops={[
          ...(crops.data ?? []),
          // Cây đã khai nhưng Admin ẩn sau đó: vẫn hiện tên trên dòng của nó.
          ...profile.areas
            .filter((a) => !(crops.data ?? []).some((c) => c.id === a.cropId))
            .map((a) => ({
              id: a.cropId,
              name: a.cropName,
              cropGroupName: '',
              hidden: true,
            })),
        ]}
        cropsFailed={crops.isError}
        errors={errors}
        onChange={setAreas}
      />
      <Card>
        <Text style={styles.sec}>{vi.declare.location}</Text>
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ flex: 1 }}>
            <TextField
              label={vi.declare.lat}
              keyboardType="numbers-and-punctuation"
              value={f.hqLat}
              onChangeText={set('hqLat')}
              error={errors.hqLat}
            />
          </View>
          <View style={{ flex: 1 }}>
            <TextField
              label={vi.declare.lng}
              keyboardType="numbers-and-punctuation"
              value={f.hqLng}
              onChangeText={set('hqLng')}
              error={errors.hqLng}
            />
          </View>
        </View>
        <GhostButton
          small
          title={gps.busy ? vi.common.loading : vi.declare.getGps}
          onPress={() =>
            void gps.get().then((p) => {
              if (p) setF((x) => ({ ...x, hqLat: p.lat, hqLng: p.lng }));
            })
          }
        />
        {gps.denied ? <Text style={styles.hint}>{vi.declare.gpsDenied}</Text> : null}
      </Card>
    </Screen>
  );
}

/** Artboard KhaiBaoHTXXong (FN-12 B5). */
function KhaiBaoHTXXong({
  saved,
  fallbackName,
  queued,
}: {
  saved: HtxProfile | null;
  fallbackName: string;
  queued: QueuedReason | null;
}) {
  const rows: [string, string][] = saved
    ? [
        [vi.declare.doneRepresentative, `${saved.representative} · ${saved.representativePhone}`],
        [vi.declare.doneArea, formatArea(saved.totalAreaHa)],
        ...(saved.householdCount != null
          ? ([[vi.declare.doneHouseholds, vi.profile.householdsValue(saved.householdCount)]] as [
              string,
              string,
            ][])
          : []),
      ]
    : [];
  return (
    <DoneView
      bar={vi.declare.doneBar}
      // Không muốn lập kế hoạch hay nhập hồ sơ thành viên ngay thì "<" về Trang chủ.
      onBack={() => router.replace('/TrangChu')}
      title={vi.declare.doneTitle(saved?.name ?? fallbackName)}
      sub={queued ? queuedText(queued) : saved?.address}
      rows={rows}
      next={[vi.declare.doneNext1, vi.declare.doneNext2, vi.declare.doneNext3]}
      primary={{
        title: vi.declare.toPlan,
        onPress: () => router.replace({ pathname: '/m/[module]', params: { module: 'plan' } }),
      }}
      secondary={{
        title: vi.declare.toHouseholds,
        onPress: () => router.replace({ pathname: '/m/[module]', params: { module: 'staff' } }),
      }}
    />
  );
}

const styles = StyleSheet.create({
  sec: {
    fontSize: fontSize.caption,
    letterSpacing: 0.8,
    textTransform: 'uppercase',
    color: color.textSecondary,
    fontFamily: fonts.heavy,
    paddingTop: space[2],
  },
  unit: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.bold,
    paddingHorizontal: space[2],
  },
  hint: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
});
