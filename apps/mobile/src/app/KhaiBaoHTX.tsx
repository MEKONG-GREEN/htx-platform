import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { ApiClientError, type HtxProfile, type HtxProfileInput } from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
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
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import {
  useCommunes,
  useLandTypes,
  useProfile,
  useProvinces,
  useSaveProfile,
} from '@/hooks/usePlatform';
import {
  addableTypes,
  checkAreas,
  errorCount,
  fieldErrors,
  initialRows,
  totalArea,
  type AreaRow,
  type FieldErrors,
} from '@/logic/area';
import { loginErrorText } from '@/logic/auth';

/** Artboard KhaiBaoHTX, KhaiBaoHTXLoi, KhaiBaoHTXXong (FN-12 B2, B3, B5). Chỉ Quản lý HTX vào được màn này. */
export default function KhaiBaoHTX() {
  const profile = useProfile();
  const types = useLandTypes();
  if (profile.isPending || types.isPending) return <Loading />;
  if (profile.isError || types.isError) {
    return (
      <LoadError
        onRetry={() => {
          void profile.refetch();
          void types.refetch();
        }}
      />
    );
  }
  return <Form profile={profile.data} rows={initialRows(profile.data, types.data)} />;
}

function Form({ profile, rows: firstRows }: { profile: HtxProfile; rows: AreaRow[] }) {
  const types = useLandTypes();
  const provinces = useProvinces();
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
  const [rows, setRows] = useState<AreaRow[]>(firstRows);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [picking, setPicking] = useState(false);
  const [done, setDone] = useState<{ profile: HtxProfile | null } | null>(null);
  const communes = useCommunes(f.provinceCode || null);
  const save = useSaveProfile();
  const gps = useGps();
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));

  const submit = () => {
    const local = checkAreas(rows);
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
      landAreas: rows.map((r) => ({
        landTypeId: r.landTypeId,
        areaHa: r.areaHa.trim().replace(',', '.'),
      })),
    };
    save.mutate(body, {
      onSuccess: (r) => setDone({ profile: r.status === 'sent' ? r.data : null }),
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
        saved={done.profile}
        fallbackName={profile.name}
        queued={done.profile === null}
      />
    );

  const n = errorCount(errors);
  const other = save.isError && n === 0 ? loginErrorText(save.error) : null;
  const can = addableTypes(rows, types.data ?? []);

  return (
    <Screen
      bar={<AppBar title={vi.declare.title} sub={vi.declare.sub} />}
      footer={<Button title={vi.declare.save} onPress={submit} loading={save.isPending} />}
    >
      {n > 0 ? (
        <ErrorBanner text={vi.form.errorCount(n)} />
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
      <Card>
        <SectionLabel text={vi.declare.location} />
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
      <Card>
        <SectionLabel text={vi.declare.areaTitle} />
        {rows.map((r, i) => (
          <View
            key={r.landTypeId}
            style={{ flexDirection: 'row', alignItems: 'flex-start', gap: space[2] }}
          >
            <View style={{ flex: 1 }}>
              <TextField
                label={r.name}
                placeholder={vi.declare.areaPlaceholder}
                keyboardType="decimal-pad"
                value={r.areaHa}
                onChangeText={(v) =>
                  setRows((xs) => xs.map((x, j) => (j === i ? { ...x, areaHa: v } : x)))
                }
                error={errors[`landAreas.${i}.areaHa`] ?? errors[`landAreas.${i}.landTypeId`]}
                right={<Text style={styles.unit}>{vi.declare.ha}</Text>}
              />
            </View>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={vi.declare.removeType}
              onPress={() => setRows((xs) => xs.filter((_, j) => j !== i))}
              style={styles.remove}
            >
              <Text style={styles.removeText}>×</Text>
            </Pressable>
          </View>
        ))}
        {can.length > 0 ? (
          picking ? (
            <SelectField
              label={vi.declare.pickType}
              value={null}
              options={can.map((t) => ({ value: t.id, label: t.name }))}
              onChange={(id) => {
                const t = can.find((x) => x.id === id);
                if (t) setRows((xs) => [...xs, { landTypeId: t.id, name: t.name, areaHa: '' }]);
                setPicking(false);
              }}
            />
          ) : (
            <Pressable
              accessibilityRole="button"
              onPress={() => setPicking(true)}
              style={styles.add}
            >
              <Text style={styles.addText}>{vi.declare.addType}</Text>
            </Pressable>
          )
        ) : null}
        <View style={styles.total}>
          <Text style={styles.totalLabel}>{vi.declare.total}</Text>
          <Text style={styles.totalValue}>{formatArea(totalArea(rows.map((r) => r.areaHa)))}</Text>
        </View>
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
  queued: boolean;
}) {
  const rows: [string, string][] = saved
    ? [
        [vi.declare.doneRepresentative, `${saved.representative} · ${saved.representativePhone}`],
        [vi.declare.doneArea, formatArea(saved.totalAreaHa)],
        ...(saved.landAreas.length > 0
          ? ([
              [
                saved.landAreas.map((a) => a.landTypeName).join(', '),
                `${saved.landAreas.map((a) => formatNumber(a.areaHa)).join(' · ')} ${vi.declare.ha}`,
              ],
            ] as [string, string][])
          : []),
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
      title={vi.declare.doneTitle(saved?.name ?? fallbackName)}
      sub={queued ? vi.form.queued : saved?.address}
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
  unit: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.bold,
    paddingHorizontal: space[2],
  },
  hint: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  remove: {
    width: size.touchTarget,
    height: size.touchTarget,
    marginTop: 26,
    alignItems: 'center',
    justifyContent: 'center',
  },
  removeText: { fontSize: fontSize.heading, color: color.textMuted },
  add: {
    minHeight: size.touchTarget,
    justifyContent: 'center',
    borderRadius: radius.md,
    borderWidth: 1,
    borderStyle: 'dashed',
    borderColor: color.primaryBorder,
    paddingHorizontal: space[3],
  },
  addText: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  total: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    borderTopWidth: 1,
    borderTopColor: color.divider,
    paddingTop: space[3],
  },
  totalLabel: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  totalValue: { fontSize: fontSize.body, color: color.primary, fontFamily: fonts.heavy },
});
