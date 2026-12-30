import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import type { PlanDetail } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import { RangeCalendar } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { usePlan, useRemovePlan, useUpdatePlan } from '@/hooks/useProduction';
import { errorListText, fieldErrors, parseArea } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  isLivestock,
  planAmount,
  setMemberHeads,
  sumHeads,
  toMemberInputs,
} from '@/logic/livestock';
import {
  type DraftMember,
  canWrite,
  dmy,
  memberErrors,
  normalizeQty,
  seasonName,
  setMemberArea,
  sumMembers,
} from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Sửa cây trong kế hoạch (FN-14 luồng phụ, AC-03): đã có nhật ký thì chỉ sửa thời gian; chưa có thì sửa được diện tích
 * (kế hoạch vật nuôi: số con) của từng thành viên tham gia, sản lượng dự kiến hoặc bỏ khỏi kế hoạch. Kế hoạch đã chốt
 * thì chỉ xem.
 */
export default function SuaVuKeHoach() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = usePlan(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  return <EditPlan key={q.data.plan.id} d={q.data} />;
}

function EditPlan({ d }: { d: PlanDetail }) {
  const home = useHome();
  const update = useUpdatePlan();
  const remove = useRemovePlan();
  const [range, setRange] = useState({ from: d.plan.startsOn, to: d.plan.endsOn });
  const [members, setMembers] = useState<DraftMember[]>(() =>
    d.members.map((m) => ({
      staffId: m.staffId,
      areaHa: m.areaHa,
      headCount: m.headCount ? String(m.headCount) : '',
    })),
  );
  const [yieldQty, setYield] = useState(d.plan.expectedYield);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const p = d.plan;
  const livestock = isLivestock(p);
  const closed = p.status === 'closed';
  const edit = canWrite(home.data?.modules, 'plan') && !closed;
  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(Object.keys(f).length > 0 ? f : { _: loginErrorText(e) });
  };
  const save = () => {
    const e: Record<string, string> = {};
    if (!range.from || !range.to) e.endsOn = vi.plan.err.range;
    for (const [k, msg] of Object.entries(memberErrors(members, p.kind))) {
      e[k === '' ? 'members' : `member:${k}`] = msg;
    }
    if ((parseArea(yieldQty) ?? 0n) <= 0n) e.expectedYield = vi.plan.err.yield;
    setErrors(e);
    if (Object.keys(e).length > 0) return;
    update.mutate(
      {
        id: p.id,
        body: {
          seasonId: p.seasonId,
          kind: p.kind,
          ...(livestock ? { livestockBreedId: p.livestockBreedId } : { varietyId: p.varietyId }),
          processId: p.processId,
          members: toMemberInputs(p.kind, members),
          startsOn: range.from,
          endsOn: range.to,
          expectedYield: yieldQty,
        },
      },
      {
        onError,
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.back();
        },
      },
    );
  };
  const askRemove = () =>
    Alert.alert(vi.plan.remove, vi.plan.planRow(p.cropName, p.varietyName), [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.plan.remove,
        style: 'destructive',
        onPress: () => remove.mutate(p.id, { onError, onSuccess: () => router.back() }),
      },
    ]);
  const n = Object.keys(errors).length;
  const timeErr = errors.endsOn ?? errors.startsOn;
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.plan.editTitle}
            sub={vi.plan.editSub(
              seasonName(p.seasonKind, p.seasonYear),
              formatArea(d.landFree.freeHa),
            )}
          />
          {d.hasDiary ? (
            <View style={st.greyStrip}>
              <Text style={st.greyStripText}>
                {vi.plan.hasDiaryStrip(p.cropName, planAmount(p))}
              </Text>
            </View>
          ) : null}
        </>
      }
      footer={
        edit ? (
          <Button
            title={vi.plan.saveChanges}
            onPress={save}
            loading={update.isPending}
            disabled={queued !== null}
          />
        ) : undefined
      }
    >
      {n > 0 ? <ErrorBanner text={errors._ ?? errorListText(errors)} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {closed ? <Strip text={vi.diary.closedNote} /> : null}
      <Card>
        <View style={st.field}>
          <Text style={st.label}>{livestock ? vi.plan.livestock : vi.plan.crop}</Text>
          <View style={st.box}>
            <Text style={st.boxText}>{vi.plan.planRow(p.cropName, p.varietyName)}</Text>
          </View>
        </View>
        {d.members.map((x, i) => {
          const m = members.find((y) => y.staffId === x.staffId);
          return livestock ? (
            <TextField
              key={x.staffId}
              label={`${x.fullName} · ${x.code}`}
              keyboardType="number-pad"
              editable={edit && !d.hasDiary}
              value={m?.headCount ?? ''}
              onChangeText={(t) => setMembers(setMemberHeads(members, x.staffId, t))}
              error={errors[`member:${x.staffId}`] ?? errors[`members[${i}].headCount`]}
              right={<Text style={st.unit}>{vi.plan.headUnit}</Text>}
            />
          ) : (
            <TextField
              key={x.staffId}
              label={`${x.fullName} · ${x.code}`}
              keyboardType="decimal-pad"
              editable={edit && !d.hasDiary}
              value={m?.areaHa ?? ''}
              onChangeText={(t) => setMembers(setMemberArea(members, x.staffId, normalizeQty(t)))}
              error={errors[`member:${x.staffId}`] ?? errors[`members[${i}].areaHa`]}
              right={<Text style={st.unit}>{vi.plan.memberArea}</Text>}
            />
          );
        })}
        <TextField
          label={livestock ? vi.plan.totalHeads : vi.plan.area}
          required
          value={
            livestock
              ? planAmount({ kind: p.kind, areaHa: '0', headCount: sumHeads(members) })
              : formatArea(sumMembers(members))
          }
          editable={false}
          error={errors.members}
        />
        <View style={st.field}>
          <Text style={st.label}>
            {vi.plan.time}
            <Text style={st.star}> *</Text>
          </Text>
          <View style={[st.box, timeErr ? st.boxBad : null]}>
            <Text style={st.boxText}>
              {range.from ? dmy(range.from) : '—'} → {range.to ? dmy(range.to) : '—'}
            </Text>
          </View>
          {timeErr ? (
            <View accessibilityRole="alert" style={st.errRow}>
              <Icon name="alert" size={16} strokeWidth={2.2} color={color.danger} />
              <Text style={st.errText}>{timeErr}</Text>
            </View>
          ) : null}
          {edit ? (
            <RangeCalendar
              from={range.from}
              to={range.to}
              onChange={(from, to) => setRange({ from, to })}
            />
          ) : null}
        </View>
        <TextField
          label={livestock ? vi.plan.expectedOut : vi.plan.expectedYield}
          required
          keyboardType="decimal-pad"
          editable={edit && !d.hasDiary}
          value={yieldQty}
          onChangeText={(t) => setYield(normalizeQty(t))}
          error={errors.expectedYield}
          right={<Text style={st.unit}>{vi.catalog.yieldUnit[p.yieldUnit]}</Text>}
        />
        <TextField
          label={vi.plan.processAdmin}
          required
          value={vi.plan.processSteps(
            vi.plan.processCode(p.processCode, p.processVersion),
            p.stepCount,
          )}
          editable={false}
        />
      </Card>
      {edit ? (
        <View style={st.danger}>
          <Text style={st.dangerNote}>{vi.plan.removeNote}</Text>
          {!d.hasDiary ? (
            <Pressable
              accessibilityRole="button"
              onPress={askRemove}
              style={({ pressed }) => [st.dangerBtn, pressed && st.dangerPressed]}
            >
              <Text style={st.dangerBtnText}>{vi.plan.remove}</Text>
            </Pressable>
          ) : null}
        </View>
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  greyStrip: {
    paddingHorizontal: space[4],
    paddingVertical: 10,
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  greyStripText: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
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
  errRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  errText: { flex: 1, fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  unit: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    paddingHorizontal: space[2],
  },
  danger: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    paddingVertical: space[3],
    paddingHorizontal: 14,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    ...cardShadow,
  },
  dangerNote: {
    flex: 1,
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  dangerBtn: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.dangerBorder,
    backgroundColor: color.surface,
    justifyContent: 'center',
  },
  dangerPressed: { backgroundColor: color.dangerSoft },
  dangerBtnText: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
});
