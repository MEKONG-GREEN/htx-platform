import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, Text, View } from 'react-native';
import type { StaffProfile } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { MultiPick } from './MultiPick';
import { TextField } from './TextField';
import { VoiceCapture } from './VoiceCapture';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import { AppBar, ErrorBanner, GhostButton, LinkButton, Screen, SectionLabel, Strip } from './ui';
import { useHome } from '@/hooks/usePlatform';
import { useCreateStaff, useStaffParcels, useStaffStatus, useUpdateStaff } from '@/hooks/useStaff';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, isManager } from '@/logic/production';
import {
  applyVoice,
  checkStaff,
  conflictText,
  emptyStaff,
  parcelConflicts,
  parseVoice,
  staffBody,
  staffForm,
  toggleId,
  understood,
  type StaffForm as Form,
  type VoiceResult,
} from '@/logic/staff';

type Mode = 'photo' | 'voice' | 'form';

/**
 * Form thêm cán bộ (ThemHo: Chụp ảnh / Nói / Nhập tay) và sửa hồ sơ (SuaHo); trạng thái lỗi ThemHoLoi (FN-13 B3–B4,
 * ngoại lệ). Chụp giấy tờ chưa có dịch vụ (Q-13). SĐT, CCCD của người khác chỉ Quản lý HTX sửa (BR-07, G5-20).
 */
export function StaffForm({ profile }: { profile?: StaffProfile }) {
  const home = useHome();
  const manager = isManager(home.data);
  const create = useCreateStaff();
  const update = useUpdateStaff();
  const status = useStaffStatus();
  const parcels = useStaffParcels();
  const [id, setId] = useState(() => profile?.id ?? Crypto.randomUUID());
  const [mode, setMode] = useState<Mode>('form');
  const [form, setForm] = useState<Form>(() => (profile ? staffForm(profile) : emptyStaff()));
  const [voice, setVoice] = useState<VoiceResult | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const [pickParcels, setPickParcels] = useState(false);
  const [pickDate, setPickDate] = useState(false);
  const identityLocked = profile ? !profile.canEditIdentity : false;
  const set = (patch: Partial<Form>) => setForm((f) => ({ ...f, ...patch }));

  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
  };

  const send = (another: boolean, transfer: boolean) => {
    const body = staffBody(form, profile ? undefined : id, transfer);
    const done = {
      onError: (e: unknown) => {
        const taken = parcelConflicts(e);
        if (!taken) {
          onError(e);
          return;
        }
        Alert.alert(vi.staff.transferTitle, vi.staff.transferBody(conflictText(taken)), [
          { text: vi.common.cancel, style: 'cancel' },
          { text: vi.staff.transfer, onPress: () => send(another, true) },
        ]);
      },
      onSuccess: (r: { status: string }) => {
        if (r.status === 'queued') {
          setQueued(true);
          return;
        }
        if (another) {
          setForm(emptyStaff());
          setVoice(null);
          setErrors({});
          setBanner(null);
          setId(Crypto.randomUUID());
          return;
        }
        router.replace({
          pathname: '/ThemHoXong',
          params: { name: form.fullName.trim(), edited: profile ? '1' : '' },
        });
      },
    };
    if (profile) update.mutate({ id: profile.id, body }, done);
    else create.mutate(body, done);
  };

  const save = (another: boolean) => {
    const e = checkStaff(form);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) === 0) send(another, false);
  };

  const askStatus = () => {
    if (!profile) return;
    const next = profile.status === 'active' ? 'inactive' : 'active';
    const run = () =>
      status.mutate({ id: profile.id, status: next }, { onError, onSuccess: () => router.back() });
    if (next === 'active') {
      run();
      return;
    }
    Alert.alert(vi.staff.stopTitle, vi.staff.stopNote, [
      { text: vi.common.cancel, style: 'cancel' },
      { text: vi.staff.stop, style: 'destructive', onPress: run },
    ]);
  };

  const onVoice = (t: string) => {
    const r = parseVoice(t);
    setVoice(r);
    setForm((f) => applyVoice(f, r));
  };
  const tag = (k: keyof VoiceResult) =>
    mode === 'voice' && voice?.[k]
      ? voice[k]?.suspect
        ? vi.staff.checkNumber
        : vi.staff.fromVoice
      : undefined;
  const parcelItems = (parcels.data ?? []).map((p) => ({
    id: p.id,
    label: `${p.code} · ${p.name}`,
    sub: [
      formatArea(p.areaHa),
      p.hamlet,
      p.staffName && p.staffId !== profile?.id ? vi.staff.parcelOwner(p.staffName) : null,
    ]
      .filter(Boolean)
      .join(' · '),
  }));
  const chosen = parcelItems.filter((p) => form.parcelIds.includes(p.id));
  const pending = create.isPending || update.isPending;

  return (
    <Screen
      bar={
        <AppBar title={profile ? vi.staff.editTitle : vi.staff.addTitle} sub={home.data?.htxName} />
      }
      footer={
        <View style={{ gap: space[2] }}>
          <Button
            title={profile ? vi.staff.saveChanges : vi.staff.save}
            onPress={() => save(false)}
            loading={pending}
            disabled={queued}
          />
          {profile ? null : <GhostButton title={vi.staff.saveAnother} onPress={() => save(true)} />}
          {profile && manager ? (
            <LinkButton
              danger={profile.status === 'active'}
              title={profile.status === 'active' ? vi.staff.stop : vi.staff.reactivate}
              onPress={askStatus}
            />
          ) : null}
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {profile ? (
        <Strip
          text={vi.staff.editStrip(
            dmy(profile.createdAt.slice(0, 10)),
            profile.createdByName ?? '',
          )}
        />
      ) : (
        <Chips<Mode>
          options={[
            { value: 'photo', label: vi.staff.modePhoto },
            { value: 'voice', label: vi.staff.modeVoice },
            { value: 'form', label: vi.staff.modeForm },
          ]}
          value={mode}
          onChange={setMode}
        />
      )}
      {mode === 'photo' && !profile ? <Strip text={vi.staff.noService} /> : null}
      {mode === 'voice' && !profile ? (
        <VoiceCapture understood={voice ? understood(voice) : null} onText={onVoice} />
      ) : null}
      <TextField
        label={vi.staff.fullName}
        required
        value={form.fullName}
        onChangeText={(v) => set({ fullName: v })}
        hint={tag('fullName')}
        error={errors.fullName}
      />
      <TextField
        label={vi.staff.contactPerson}
        value={form.contactPerson}
        onChangeText={(v) => set({ contactPerson: v })}
        hint={tag('contactPerson')}
        error={errors.contactPerson}
      />
      <TextField
        label={vi.staff.phone}
        required
        keyboardType="phone-pad"
        editable={!identityLocked}
        value={form.phone}
        onChangeText={(v) => set({ phone: v })}
        hint={identityLocked ? vi.staff.identityLocked : tag('phone')}
        error={errors.phone}
      />
      <TextField
        label={vi.staff.nationalId}
        required
        keyboardType="number-pad"
        editable={!identityLocked}
        value={form.nationalId}
        onChangeText={(v) => set({ nationalId: v })}
        hint={identityLocked ? vi.staff.identityLocked : vi.staff.nationalIdHint}
        error={errors.nationalId}
      />
      <TextField
        label={vi.staff.hamlet}
        value={form.hamlet}
        onChangeText={(v) => set({ hamlet: v })}
        hint={tag('hamlet')}
        error={errors.hamlet}
      />
      <TextField
        label={vi.staff.cropArea}
        keyboardType="decimal-pad"
        value={form.cropAreaHa}
        onChangeText={(v) => set({ cropAreaHa: v })}
        hint={tag('cropAreaHa') ?? vi.staff.areaHint}
        error={errors.cropAreaHa}
      />
      <TextField
        label={vi.staff.livestockArea}
        keyboardType="decimal-pad"
        value={form.livestockAreaHa}
        onChangeText={(v) => set({ livestockAreaHa: v })}
        error={errors.livestockAreaHa}
      />
      <SectionLabel text={vi.staff.joinedOn} />
      <Pressable accessibilityRole="button" onPress={() => setPickDate(true)} style={s.item}>
        <Text style={form.joinedOn ? s.strong : s.muted}>
          {form.joinedOn ? dmy(form.joinedOn) : vi.admin.choose}
        </Text>
      </Pressable>
      <SectionLabel text={vi.staff.parcels} />
      <Pressable
        accessibilityRole="button"
        onPress={() => setPickParcels(true)}
        style={[s.item, errors.parcelIds ? { borderColor: color.danger } : null]}
      >
        <Text style={chosen.length ? s.strong : s.muted}>
          {chosen.length ? chosen.map((p) => p.label).join(', ') : vi.staff.parcelsNone}
        </Text>
      </Pressable>
      {errors.parcelIds ? <ErrorBanner title={vi.staff.parcels} text={errors.parcelIds} /> : null}
      <MultiPick
        visible={pickParcels}
        title={vi.staff.parcelsPick}
        items={parcelItems}
        selected={form.parcelIds}
        onToggle={(pid) => set({ parcelIds: toggleId(form.parcelIds, pid) })}
        onClose={() => setPickParcels(false)}
      />
      <DateModal
        visible={pickDate}
        title={vi.staff.joinedOn}
        value={form.joinedOn ?? ''}
        onClose={() => setPickDate(false)}
        onPick={(d) => set({ joinedOn: d })}
      />
    </Screen>
  );
}
