import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { PlanKind } from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { MultiPick } from '@/components/MultiPick';
import { SelectField } from '@/components/SelectField';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import { RangeCalendar, Segmented, Wizard } from '@/components/production';
import { AppBar, Card, Empty, ErrorBanner, GhostButton, Screen, fonts } from '@/components/ui';
import {
  useLandFree,
  useLivestock,
  useLivestockBreeds,
  useMemberOptions,
  useVarieties,
} from '@/hooks/useProduction';
import { parseArea } from '@/logic/area';
import {
  barnArea,
  draftSubject,
  setMemberHeads,
  sumHeads,
  switchDraftKind,
} from '@/logic/livestock';
import {
  dmy,
  memberErrors,
  normalizeQty,
  overFree,
  setMemberArea,
  sumMembers,
  toggleMember,
} from '@/logic/production';
import { patchDraft, setDraft, usePlanDraft } from '@/lib/planDraft';

const KINDS: readonly PlanKind[] = ['crop', 'livestock'];

/**
 * Bước 2/3: thanh chọn "Cây trồng | Vật nuôi"; cây, giống (hoặc vật nuôi, giống), thành viên tham gia và diện tích
 * (hoặc số con) của từng người, quy mô kế hoạch tự cộng; lịch gieo trồng (thời gian nuôi), sản lượng dự kiến (xuất
 * chuồng dự kiến); hiện "Đất … còn trống" với cây trồng, "Chuồng trại thành viên đã khai" với vật nuôi (FN-14 B3,
 * G4-01, G4-02). Trạng thái lỗi là KHBuoc2Loi.
 */
export default function KHBuoc2() {
  const draft = usePlanDraft();
  const varieties = useVarieties();
  const animals = useLivestock();
  const breeds = useLivestockBreeds();
  const [crop, setCrop] = useState<string | null>(draft?.variety?.cropId ?? null);
  const [animal, setAnimal] = useState<string | null>(draft?.breed?.livestockId ?? null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [picking, setPicking] = useState(false);
  const memberOpts = useMemberOptions();
  const livestock = draft?.kind === 'livestock';
  const free = useLandFree(
    draft && !livestock && draft.members.length > 0 && draft.startsOn && draft.endsOn
      ? { seasonId: draft.seasonId, from: draft.startsOn, to: draft.endsOn }
      : null,
  );
  if (!draft) return <Empty />;
  const area = sumMembers(draft.members);
  const heads = sumHeads(draft.members);
  const barn = barnArea(draft.members, memberOpts.data ?? []);
  const over = !livestock && free.data ? overFree(area, free.data.freeHa) : null;
  const subject = draftSubject(draft);
  const memberById = new Map((memberOpts.data ?? []).map((o) => [o.id, o]));
  const crops = [...new Map((varieties.data ?? []).map((v) => [v.cropId, v.cropName])).entries()];
  const switchKind = (kind: PlanKind) => {
    if (kind === draft.kind) return;
    setErrors({});
    setCrop(null);
    setAnimal(null);
    setDraft(switchDraftKind(draft, kind));
  };
  const next = () => {
    const e: Record<string, string> = {};
    if (!subject) {
      if (livestock) e.livestockBreedId = animal ? vi.plan.err.variety : vi.plan.err.livestock;
      else e.varietyId = vi.plan.err.variety;
    }
    for (const [k, msg] of Object.entries(memberErrors(draft.members, draft.kind))) {
      e[k === '' ? 'members' : `member:${k}`] = msg;
    }
    if (!draft.startsOn || !draft.endsOn) e.endsOn = vi.plan.err.range;
    if ((parseArea(draft.expectedYield) ?? 0n) <= 0n) e.expectedYield = vi.plan.err.yield;
    if (over) e.members = vi.plan.overBy(formatArea(over));
    setErrors(e);
    if (Object.keys(e).length === 0) router.push('/KHBuoc3');
  };
  const n = Object.keys(errors).length;
  return (
    <Screen
      bar={
        <>
          <AppBar title={vi.plan.wizardTitle} sub={vi.plan.step2Sub} />
          <View style={st.wz}>
            <Wizard items={vi.plan.wizard} active={1} />
          </View>
          {n === 0 ? (
            <View style={st.strip}>
              <Text style={st.stripText}>{livestock ? vi.plan.oneBreed : vi.plan.oneVariety}</Text>
            </View>
          ) : null}
        </>
      }
      footer={
        <View style={st.foot}>
          <View style={st.back}>
            <GhostButton title={vi.form.back} onPress={() => router.back()} />
          </View>
          <View style={st.grow}>
            <Button title={vi.plan.next} onPress={next} />
          </View>
        </View>
      }
    >
      {n > 0 ? (
        <ErrorBanner
          title={vi.plan.cannotContinue}
          text={over ? vi.plan.overBy(formatArea(over)) : vi.form.errorCount(n)}
        />
      ) : null}
      <Card style={st.form}>
        <Segmented
          options={KINDS.map((k) => ({ value: k, label: vi.catalog.planKind[k] }))}
          value={draft.kind}
          onChange={switchKind}
        />
        {livestock ? (
          <View style={st.pair}>
            <View style={st.grow}>
              <SelectField
                label={vi.plan.livestock}
                required
                value={animal}
                options={(animals.data ?? [])
                  .filter((a) => !a.hidden)
                  .map((a) => ({ value: a.id, label: a.name }))}
                searchable
                onChange={(v) => {
                  setAnimal(v);
                  patchDraft({ breed: null, processId: null });
                }}
              />
            </View>
            <View style={st.grow}>
              <SelectField
                label={vi.plan.variety}
                required
                disabled={!animal}
                searchable
                value={draft.breed?.id ?? null}
                options={(breeds.data ?? [])
                  .filter((b) => b.livestockId === animal && !b.hidden)
                  .map((b) => ({ value: b.id, label: b.name }))}
                onChange={(id) =>
                  patchDraft({
                    breed: breeds.data?.find((b) => b.id === id) ?? null,
                    processId: null,
                  })
                }
                error={errors.livestockBreedId}
              />
            </View>
          </View>
        ) : (
          <View style={st.pair}>
            <View style={st.grow}>
              <SelectField
                label={vi.plan.crop}
                required
                value={crop}
                options={crops.map(([id, name]) => ({ value: id, label: name }))}
                searchable
                onChange={(v) => {
                  setCrop(v);
                  patchDraft({ variety: null, processId: null });
                }}
              />
            </View>
            <View style={st.grow}>
              <SelectField
                label={vi.plan.variety}
                required
                disabled={!crop}
                searchable
                value={draft.variety?.id ?? null}
                options={(varieties.data ?? [])
                  .filter((v) => v.cropId === crop)
                  .map((v) => ({ value: v.id, label: v.name }))}
                onChange={(id) =>
                  patchDraft({
                    variety: varieties.data?.find((v) => v.id === id) ?? null,
                    processId: null,
                  })
                }
                error={errors.varietyId}
              />
            </View>
          </View>
        )}
        <View style={st.field}>
          <Text style={st.label}>
            {vi.plan.members}
            <Text style={st.star}> *</Text>
          </Text>
          <Text style={st.hint}>
            {livestock ? vi.plan.membersHintLivestock : vi.plan.membersHint}
          </Text>
          {errors.members ? <FieldError text={errors.members} /> : null}
          {draft.members.map((m) => {
            const o = memberById.get(m.staffId);
            const name = o ? o.fullName : m.staffId;
            return (
              <View key={m.staffId} style={st.member}>
                <View style={st.memberHead}>
                  <View style={st.grow}>
                    <Text style={st.memberName}>{name}</Text>
                    {o ? (
                      <Text style={st.hint}>{o.hamlet ? `${o.code} · ${o.hamlet}` : o.code}</Text>
                    ) : null}
                  </View>
                  <Pressable
                    accessibilityRole="button"
                    accessibilityLabel={vi.plan.memberRemove(name)}
                    hitSlop={8}
                    style={st.remove}
                    onPress={() => patchDraft({ members: toggleMember(draft.members, m.staffId) })}
                  >
                    <Icon name="close" size={18} strokeWidth={2.2} color={color.textMuted} />
                  </Pressable>
                </View>
                {livestock ? (
                  <TextField
                    label={vi.plan.headCount}
                    required
                    keyboardType="number-pad"
                    value={m.headCount ?? ''}
                    onChangeText={(t) =>
                      patchDraft({ members: setMemberHeads(draft.members, m.staffId, t) })
                    }
                    right={<Text style={st.unit}>{vi.plan.headUnit}</Text>}
                    error={errors[`member:${m.staffId}`]}
                  />
                ) : (
                  <TextField
                    label={vi.plan.area}
                    required
                    keyboardType="decimal-pad"
                    value={m.areaHa}
                    onChangeText={(t) =>
                      patchDraft({
                        members: setMemberArea(draft.members, m.staffId, normalizeQty(t)),
                      })
                    }
                    right={<Text style={st.unit}>{vi.plan.memberArea}</Text>}
                    error={errors[`member:${m.staffId}`]}
                  />
                )}
              </View>
            );
          })}
          <GhostButton title={vi.plan.membersAdd} onPress={() => setPicking(true)} />
          <MultiPick
            visible={picking}
            title={vi.plan.membersPick}
            searchable
            searchPlaceholder={vi.plan.membersSearch}
            items={(memberOpts.data ?? []).map((o) => ({
              id: o.id,
              label: `${o.fullName} · ${o.code}`,
              sub: o.hamlet ?? null,
            }))}
            selected={draft.members.map((m) => m.staffId)}
            onToggle={(id) => patchDraft({ members: toggleMember(draft.members, id) })}
            onClose={() => setPicking(false)}
          />
          {memberOpts.data && memberOpts.data.length === 0 ? (
            <Text style={st.hint}>{vi.plan.membersNone}</Text>
          ) : null}
        </View>
        {livestock ? (
          <TextField
            label={vi.plan.totalHeads}
            required
            value={vi.plan.heads(formatNumber(String(heads)))}
            editable={false}
            hint={barn ? vi.plan.barnHint(formatArea(barn)) : undefined}
          />
        ) : (
          <TextField
            label={vi.plan.area}
            required
            value={formatArea(area)}
            editable={false}
            error={over ? vi.plan.overBy(formatArea(over)) : undefined}
            hint={
              free.data
                ? vi.plan.freeHint(formatArea(free.data.freeHa), formatArea(free.data.declaredHa))
                : undefined
            }
          />
        )}
        <View style={st.field}>
          <Text style={st.label}>
            {livestock ? vi.plan.raising : vi.plan.schedule}
            <Text style={st.star}> *</Text>
          </Text>
          <View style={[st.box, errors.endsOn ? st.boxBad : null]}>
            <Text style={st.boxText}>
              {draft.startsOn ? dmy(draft.startsOn) : '—'} →{' '}
              {draft.endsOn ? dmy(draft.endsOn) : '—'}
            </Text>
          </View>
          {errors.endsOn ? <FieldError text={errors.endsOn} /> : null}
          <RangeCalendar
            from={draft.startsOn}
            to={draft.endsOn}
            standard={{ from: draft.frameFrom, to: draft.frameTo }}
            onChange={(from, to) => patchDraft({ startsOn: from, endsOn: to })}
          />
        </View>
        <TextField
          label={livestock ? vi.plan.expectedOut : vi.plan.expectedYield}
          required
          keyboardType="decimal-pad"
          value={draft.expectedYield}
          onChangeText={(t) => patchDraft({ expectedYield: normalizeQty(t) })}
          hint={vi.plan.expectedHint}
          error={errors.expectedYield}
          right={
            subject ? (
              <Text style={st.unit}>{vi.catalog.yieldUnit[subject.yieldUnit]}</Text>
            ) : undefined
          }
        />
      </Card>
    </Screen>
  );
}

function FieldError({ text }: { text: string }) {
  return (
    <View accessibilityRole="alert" style={st.errRow}>
      <Icon name="alert" size={16} strokeWidth={2.2} color={color.danger} />
      <Text style={st.errText}>{text}</Text>
    </View>
  );
}

const st = StyleSheet.create({
  wz: {
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
    paddingHorizontal: space[4],
    paddingTop: space[2],
    paddingBottom: space[3],
  },
  strip: {
    backgroundColor: color.primarySoft,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
    paddingHorizontal: space[4],
    paddingVertical: space[2],
  },
  stripText: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.primaryPressed,
    fontFamily: fonts.regular,
  },
  foot: { flexDirection: 'row', gap: space[2] },
  back: { width: 110 },
  grow: { flex: 1 },
  form: { gap: 10 },
  pair: { flexDirection: 'row', gap: 10 },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  hint: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  member: {
    borderWidth: 1.5,
    borderColor: color.primary,
    backgroundColor: color.rowHighlight,
    borderRadius: radius.md,
    paddingHorizontal: space[3],
    paddingVertical: space[2],
    gap: space[2],
  },
  memberHead: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  memberName: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  remove: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  box: {
    minHeight: 48,
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingHorizontal: 14,
    justifyContent: 'center',
  },
  boxBad: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  boxText: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  unit: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    paddingHorizontal: space[2],
  },
  errRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  errText: { flex: 1, fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
});
