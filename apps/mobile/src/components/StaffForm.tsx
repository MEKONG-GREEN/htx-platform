import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import type { StaffProfile } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { TextField } from './TextField';
import { VoiceCapture } from './VoiceCapture';
import { DateModal } from './WorkEditor';
import { DangerZone, FieldBox, GreyStrip } from './listParts';
import { AppBar, Card, ErrorBanner, fonts, GhostButton, LinkButton, Screen, Strip } from './ui';
import { useHome } from '@/hooks/usePlatform';
import { useCreateStaff, useStaffStatus, useUpdateStaff } from '@/hooks/useStaff';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, isManager } from '@/logic/production';
import {
  applyVoice,
  checkStaff,
  emptyStaff,
  parseVoice,
  staffBody,
  staffForm,
  understood,
  type StaffForm as Form,
  type VoiceResult,
} from '@/logic/staff';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { SubmitResult } from '@/lib/outbox';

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
  const [id, setId] = useState(() => profile?.id ?? Crypto.randomUUID());
  const [mode, setMode] = useState<Mode>('form');
  const [form, setForm] = useState<Form>(() => (profile ? staffForm(profile) : emptyStaff()));
  const [voice, setVoice] = useState<VoiceResult | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const [pickDate, setPickDate] = useState(false);
  const identityLocked = profile ? !profile.canEditIdentity : false;
  const set = (patch: Partial<Form>) => setForm((f) => ({ ...f, ...patch }));

  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(e));
  };

  const send = (another: boolean) => {
    const body = staffBody(form, profile ? undefined : id);
    const done = {
      onError,
      onSuccess: (r: SubmitResult<unknown>) => {
        if (r.status === 'queued') {
          setQueued(r.reason);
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
    if (errorCount(e) === 0) send(another);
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
  const pending = create.isPending || update.isPending;

  return (
    <Screen
      bar={
        <>
          <AppBar
            title={profile ? vi.staff.editTitle : vi.staff.addTitle}
            sub={home.data?.htxName}
          />
          {profile ? (
            <GreyStrip
              text={vi.staff.editStrip(
                dmy(profile.createdAt.slice(0, 10)),
                profile.createdByName ?? '',
              )}
            />
          ) : (
            <View style={st.segStrip}>
              <Segmented
                options={[
                  { value: 'photo', label: vi.staff.modePhoto },
                  { value: 'voice', label: vi.staff.modeVoice },
                  { value: 'form', label: vi.staff.modeForm },
                ]}
                value={mode}
                onChange={setMode}
              />
            </View>
          )}
        </>
      }
      footer={
        <View style={st.foot}>
          {profile ? null : (
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.staff.saveAnother} onPress={() => save(true)} />
            </View>
          )}
          <View style={{ flex: 1 }}>
            <Button
              title={profile ? vi.staff.saveChanges : vi.staff.save}
              onPress={() => save(false)}
              loading={pending}
              disabled={queued !== null}
            />
          </View>
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {mode === 'photo' && !profile ? <Strip text={vi.staff.noService} /> : null}
      {mode === 'voice' && !profile ? (
        <VoiceCapture understood={voice ? understood(voice) : null} onText={onVoice} />
      ) : null}
      <Card>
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
        <FieldBox
          label={vi.staff.joinedOn}
          value={form.joinedOn ? dmy(form.joinedOn) : null}
          placeholder={vi.admin.choose}
          onPress={() => setPickDate(true)}
        />
      </Card>
      {profile && manager && profile.status === 'active' ? (
        <DangerZone note={vi.staff.stopNote} title={vi.staff.stop} onPress={askStatus} />
      ) : null}
      {profile && manager && profile.status !== 'active' ? (
        <LinkButton title={vi.staff.reactivate} onPress={askStatus} />
      ) : null}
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

/** Chọn cách nhập (.seg): rãnh xám, mục đang chọn là ô trắng nổi. */
function Segmented<T extends string>({
  options,
  value,
  onChange,
}: {
  options: readonly { value: T; label: string }[];
  value: T;
  onChange: (v: T) => void;
}) {
  return (
    <View style={st.seg} accessibilityRole="tablist">
      {options.map((o) => {
        const on = o.value === value;
        return (
          <Pressable
            key={o.value}
            accessibilityRole="tab"
            accessibilityState={{ selected: on }}
            onPress={() => onChange(o.value)}
            style={[st.segItem, on && st.segOn]}
          >
            <Text style={[st.segText, on && st.segTextOn]}>{o.label}</Text>
          </Pressable>
        );
      })}
    </View>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  segStrip: {
    paddingHorizontal: space[4],
    paddingVertical: 10,
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  seg: {
    flexDirection: 'row',
    gap: space[1],
    padding: 3,
    backgroundColor: color.divider,
    borderRadius: radius.md,
  },
  segItem: {
    flex: 1,
    minHeight: size.touchTarget,
    borderRadius: radius.sm,
    alignItems: 'center',
    justifyContent: 'center',
  },
  segOn: {
    backgroundColor: color.surface,
    shadowColor: color.scrimForest,
    shadowOpacity: 0.12,
    shadowRadius: 2,
    shadowOffset: { width: 0, height: 1 },
    elevation: 1,
  },
  segText: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.bold },
  segTextOn: { color: color.text },
});
