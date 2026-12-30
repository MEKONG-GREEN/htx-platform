import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { Team } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { MultiPick } from '@/components/MultiPick';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import {
  AppBar,
  Card,
  ErrorBanner,
  fonts,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useSaveTeam, useStaffList, useTeams } from '@/hooks/useStaff';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { toggleId } from '@/logic/staff';
import { queuedText, type QueuedReason } from '@/logic/outbox';

const NONE = '';

/** Thêm, sửa tổ (G5-05): tên, tổ trưởng, thành viên; tổ trưởng tự là thành viên. */
export default function SuaTo() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const teams = useTeams();
  if (teams.isPending) return <Loading />;
  if (teams.isLoadingError) return <LoadError onRetry={() => void teams.refetch()} />;
  const team = id ? teams.data.find((t) => t.id === id) : undefined;
  return <TeamForm key={team?.id ?? 'new'} team={team} />;
}

function TeamForm({ team }: { team: Team | undefined }) {
  const list = useStaffList({ q: '', status: 'active', hamlet: null });
  const active = list.data?.items ?? [];
  const save = useSaveTeam();
  const [newId] = useState(() => Crypto.randomUUID());
  const [name, setName] = useState(team?.name ?? '');
  const [leader, setLeader] = useState<string | null>(team?.leader?.id ?? null);
  const [members, setMembers] = useState<string[]>(team?.members.map((m) => m.id) ?? []);
  const [pick, setPick] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  // Cán bộ đã ngừng vẫn hiện tên nếu đang là thành viên.
  const people = [
    ...active.map((p) => ({ id: p.id, label: `${p.code} · ${p.fullName}`, sub: p.hamlet })),
    ...(team?.members ?? [])
      .filter((m) => !active.some((p) => p.id === m.id))
      .map((m) => ({ id: m.id, label: `${m.code} · ${m.fullName}`, sub: vi.staff.inactive })),
  ];
  const submit = () => {
    if (!name.trim()) {
      setErrors({ name: vi.team.err.name });
      setBanner(vi.form.errorCountSave(1));
      return;
    }
    save.mutate(
      {
        id: team?.id ?? null,
        body: {
          ...(team ? {} : { id: newId }),
          name: name.trim(),
          leaderId: leader,
          memberIds: members,
        },
      },
      {
        onError: (e) => {
          const f = fieldErrors(e);
          setErrors(f);
          setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(e));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.back();
        },
      },
    );
  };
  const chosen = people.filter((p) => members.includes(p.id));
  return (
    <Screen
      bar={<AppBar title={team ? vi.team.editTitle : vi.team.addTitle} />}
      footer={
        <Button
          title={vi.team.save}
          onPress={submit}
          loading={save.isPending}
          disabled={queued !== null}
        />
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <Card>
        <TextField
          label={vi.team.name}
          required
          value={name}
          onChangeText={setName}
          error={errors.name}
        />
        <SelectField
          label={vi.team.leader}
          value={leader ?? NONE}
          options={[
            { value: NONE, label: vi.team.noLeader },
            ...people.map((p) => ({ value: p.id, label: p.label })),
          ]}
          onChange={(v) => setLeader(v === NONE ? null : v)}
          error={errors.leaderId}
        />
        <View style={styles.field}>
          <Text style={styles.label}>{vi.team.members}</Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={vi.team.members}
            onPress={() => setPick(true)}
            style={({ pressed }) => [
              styles.pick,
              errors.memberIds ? styles.pickBad : null,
              pressed && styles.pickPressed,
            ]}
          >
            <Text style={[styles.pickText, !chosen.length && styles.placeholder]}>
              {chosen.length ? chosen.map((p) => p.label).join(', ') : vi.team.noLeader}
            </Text>
            <Icon name="chevron" size={20} color={color.textMuted} />
          </Pressable>
          <Text style={styles.hint}>{vi.team.membersHint}</Text>
        </View>
      </Card>
      {errors.memberIds ? <ErrorBanner title={vi.team.members} text={errors.memberIds} /> : null}
      <MultiPick
        visible={pick}
        title={vi.team.members}
        items={people}
        selected={members}
        onToggle={(m) => setMembers((x) => toggleId(x, m))}
        onClose={() => setPick(false)}
      />
    </Screen>
  );
}

const styles = StyleSheet.create({
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  pick: {
    minHeight: size.inputHeight,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingVertical: space[2],
    paddingLeft: 14,
    paddingRight: space[2],
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
  },
  pickBad: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  pickPressed: { backgroundColor: color.surfaceAlt },
  pickText: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  placeholder: { color: color.textDisabled },
  hint: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
