import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text } from 'react-native';
import type { Team } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { MultiPick } from '@/components/MultiPick';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { s } from '@/components/production';
import {
  AppBar,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useSaveTeam, useStaffList, useTeams } from '@/hooks/useStaff';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { toggleId } from '@/logic/staff';

const NONE = '';

/** Thêm, sửa tổ (G5-05): tên, tổ trưởng, thành viên; tổ trưởng tự là thành viên. */
export default function SuaTo() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const teams = useTeams();
  if (teams.isPending) return <Loading />;
  if (teams.isError) return <LoadError onRetry={() => void teams.refetch()} />;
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
  const [queued, setQueued] = useState(false);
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
          setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(true);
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
        <Button title={vi.team.save} onPress={submit} loading={save.isPending} disabled={queued} />
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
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
      <SectionLabel text={vi.team.members} />
      <Pressable accessibilityRole="button" onPress={() => setPick(true)} style={s.item}>
        <Text style={chosen.length ? s.strong : s.muted}>
          {chosen.length ? chosen.map((p) => p.label).join(', ') : vi.team.noLeader}
        </Text>
        <Text style={s.muted}>{vi.team.membersHint}</Text>
      </Pressable>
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
