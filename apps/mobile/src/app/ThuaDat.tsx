import * as Crypto from 'expo-crypto';
import { useState } from 'react';
import { FlatList, Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import type { Parcel, ParcelInput } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import {
  AppBar,
  Empty,
  ErrorBanner,
  fonts,
  GhostButton,
  LoadError,
  Loading,
  Screen,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import {
  useCreateParcel,
  useLandTypes,
  useParcelStatus,
  useParcels,
  useProfile,
  useUpdateParcel,
} from '@/hooks/usePlatform';
import { errorCount, fieldErrors, type FieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';

/**
 * Thửa / khu đồng (FN-12 B4, luồng phụ thêm, sửa, ngừng thửa). Chưa có artboard; dùng khung form chung. Cán bộ phụ
 * trách thửa làm ở G5 (G3-03). Chỉ Quản lý HTX thêm, sửa (BR-02).
 */
export default function ThuaDat() {
  const parcels = useParcels();
  const profile = useProfile();
  const [editing, setEditing] = useState<Parcel | 'new' | null>(null);
  const canEdit = profile.data?.canEdit === true;

  return (
    <Screen
      scroll={false}
      bar={<AppBar title={vi.parcel.title} />}
      footer={
        canEdit ? <Button title={vi.parcel.add} onPress={() => setEditing('new')} /> : undefined
      }
    >
      {parcels.isPending ? (
        <Loading />
      ) : parcels.isError ? (
        <LoadError onRetry={() => void parcels.refetch()} />
      ) : (
        <FlatList
          data={parcels.data}
          keyExtractor={(p) => p.id}
          contentContainerStyle={{ gap: space[2] }}
          ListEmptyComponent={<Empty text={vi.parcel.empty} />}
          renderItem={({ item: p }) => (
            <Pressable
              accessibilityRole="button"
              disabled={!canEdit}
              onPress={() => setEditing(p)}
              style={[styles.item, p.status === 'inactive' && { opacity: 0.6 }]}
            >
              <View style={{ flex: 1, gap: 2 }}>
                <Text style={styles.strong}>
                  {p.code} · {p.name}
                </Text>
                <Text style={styles.muted}>
                  {[p.landTypeName, p.hamlet].filter(Boolean).join(' · ')}
                </Text>
              </View>
              <View style={{ alignItems: 'flex-end', gap: 2 }}>
                <Text style={styles.strong}>{formatArea(p.areaHa)}</Text>
                <Text style={styles.muted}>
                  {p.status === 'active' ? vi.parcel.active : vi.parcel.inactive}
                </Text>
              </View>
            </Pressable>
          )}
        />
      )}
      <Modal
        visible={editing !== null}
        animationType="slide"
        onRequestClose={() => setEditing(null)}
      >
        {editing !== null ? (
          <ParcelForm
            parcel={editing === 'new' ? null : editing}
            onClose={() => setEditing(null)}
          />
        ) : null}
      </Modal>
    </Screen>
  );
}

function ParcelForm({ parcel, onClose }: { parcel: Parcel | null; onClose: () => void }) {
  const types = useLandTypes();
  const create = useCreateParcel();
  const update = useUpdateParcel();
  const status = useParcelStatus();
  const gps = useGps();
  // Thửa mới dùng UUID tạo trên máy (CLAUDE.md: nhận UUID do mobile tạo).
  const [id] = useState(() => parcel?.id ?? Crypto.randomUUID());
  const [f, setF] = useState<ParcelInput>({
    name: parcel?.name ?? '',
    hamlet: parcel?.hamlet ?? '',
    landTypeId: parcel?.landTypeId ?? '',
    areaHa: parcel?.areaHa ?? '',
    lat: parcel?.lat ?? '',
    lng: parcel?.lng ?? '',
  });
  const [errors, setErrors] = useState<FieldErrors>({});
  const busy = create.isPending || update.isPending || status.isPending;
  const failed = create.error ?? update.error ?? status.error;
  const set = (k: keyof ParcelInput) => (v: string) => setF((x) => ({ ...x, [k]: v }));

  const save = () => {
    const opt = (s: string | null | undefined) => (s?.trim() ? s.trim() : undefined);
    const body: ParcelInput = {
      name: f.name,
      hamlet: opt(f.hamlet),
      landTypeId: f.landTypeId,
      areaHa: f.areaHa.trim().replace(',', '.'),
      lat: opt(f.lat),
      lng: opt(f.lng),
    };
    const done = { onSuccess: onClose, onError: (e: Error) => setErrors(fieldErrors(e)) };
    if (parcel) update.mutate({ id, body }, done);
    else create.mutate({ ...body, id }, done);
  };

  const n = errorCount(errors);
  // Chọn loại đất: loại đang ẩn chỉ giữ được nếu thửa đang dùng nó.
  const options = (types.data ?? [])
    .filter((t) => !t.hidden || t.id === parcel?.landTypeId)
    .map((t) => ({ value: t.id, label: t.name }));
  return (
    <Screen
      bar={<AppBar title={parcel ? vi.parcel.editTitle : vi.parcel.addTitle} onBack={onClose} />}
      footer={
        <View style={{ gap: space[2] }}>
          <Button title={vi.parcel.save} onPress={save} loading={busy} />
          {parcel ? (
            <GhostButton
              title={parcel.status === 'active' ? vi.parcel.stop : vi.parcel.reuse}
              onPress={() =>
                status.mutate(
                  { id, status: parcel.status === 'active' ? 'inactive' : 'active' },
                  { onSuccess: onClose },
                )
              }
            />
          ) : null}
        </View>
      }
    >
      {n > 0 ? (
        <ErrorBanner text={vi.form.errorCount(n)} />
      ) : failed ? (
        <ErrorBanner text={loginErrorText(failed)} />
      ) : null}
      <TextField
        label={vi.parcel.code}
        value={parcel?.code ?? vi.parcel.codeAuto}
        editable={false}
      />
      <TextField
        label={vi.parcel.name}
        required
        value={f.name}
        onChangeText={set('name')}
        error={errors.name}
      />
      <TextField
        label={vi.parcel.hamlet}
        value={f.hamlet ?? ''}
        onChangeText={set('hamlet')}
        error={errors.hamlet}
      />
      <SelectField
        label={vi.parcel.landType}
        required
        value={f.landTypeId || null}
        options={options}
        onChange={set('landTypeId')}
        error={errors.landTypeId}
      />
      <TextField
        label={vi.parcel.area}
        required
        keyboardType="decimal-pad"
        value={f.areaHa}
        onChangeText={set('areaHa')}
        error={errors.areaHa}
      />
      <View style={{ flexDirection: 'row', gap: space[2] }}>
        <View style={{ flex: 1 }}>
          <TextField
            label={vi.declare.lat}
            value={f.lat ?? ''}
            onChangeText={set('lat')}
            error={errors.lat}
          />
        </View>
        <View style={{ flex: 1 }}>
          <TextField
            label={vi.declare.lng}
            value={f.lng ?? ''}
            onChangeText={set('lng')}
            error={errors.lng}
          />
        </View>
      </View>
      <GhostButton
        small
        title={gps.busy ? vi.common.loading : vi.declare.getGps}
        onPress={() =>
          void gps.get().then((p) => {
            if (p) setF((x) => ({ ...x, lat: p.lat, lng: p.lng }));
          })
        }
      />
      {gps.denied ? <Text style={styles.muted}>{vi.declare.gpsDenied}</Text> : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  item: {
    flexDirection: 'row',
    gap: space[3],
    alignItems: 'center',
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[3],
    minHeight: size.touchTarget + 16,
  },
  strong: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  muted: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
});
