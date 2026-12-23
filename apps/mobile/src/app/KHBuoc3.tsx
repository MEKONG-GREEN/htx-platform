import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { formatDate, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Wizard } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  GhostButton,
  LinkButton,
  Loading,
  Screen,
  SectionLabel,
  Strip,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useCreatePlan, useProcessOptions } from '@/hooks/useProduction';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { draftSubject, planAmount, sumHeads, toPlanInput } from '@/logic/livestock';
import { dmy, qtyText, sumMembers } from '@/logic/production';
import { patchDraft, setDraft, usePlanDraft } from '@/lib/planDraft';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Bước 3/3: quy trình Admin soạn cho cây (hoặc vật nuôi), gợi ý theo giống; "Lưu kế hoạch" (FN-14 B4, B5). Lỗi là
 * KHBuoc3Loi.
 */
export default function KHBuoc3() {
  const draft = usePlanDraft();
  const subject = draft ? draftSubject(draft) : null;
  const options = useProcessOptions(subject);
  const create = useCreatePlan();
  const [errors, setErrors] = useState<string[]>([]);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  if (!draft || !subject) return <Empty />;
  const v = subject;
  const amount = planAmount({
    kind: draft.kind,
    areaHa: sumMembers(draft.members),
    headCount: sumHeads(draft.members),
  });
  const chosen = options.data?.find((o) => o.id === draft.processId);
  const save = () => {
    if (!draft.processId) {
      setErrors([vi.plan.noProcess]);
      return;
    }
    setErrors([]);
    create.mutate(toPlanInput(draft, v, draft.processId), {
      onError: (e) => {
        const f = Object.values(fieldErrors(e));
        setErrors(f.length > 0 ? f : [loginErrorText(e)]);
      },
      onSuccess: (r) => {
        if (r.status === 'queued') {
          setQueued(r.reason);
          return;
        }
        setDraft(null);
        router.replace({ pathname: '/KHXong', params: { id: r.data.plan.id } });
      },
    });
  };
  const bad = errors.length > 0 && !draft.processId;
  return (
    <Screen
      bar={
        <>
          <AppBar title={vi.plan.wizardTitle} sub={vi.plan.step3Sub} />
          <View style={st.wz}>
            <Wizard items={vi.plan.wizard} active={2} />
          </View>
        </>
      }
      footer={
        <View style={st.foot}>
          <View style={st.back}>
            <GhostButton title={vi.form.back} onPress={() => router.back()} />
          </View>
          <View style={st.grow}>
            <Button
              title={vi.plan.save}
              onPress={save}
              loading={create.isPending}
              disabled={queued !== null}
            />
          </View>
        </View>
      }
    >
      {errors.length > 0 ? <ErrorBanner text={errors.join(' ')} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <View style={st.sum}>
        <View style={st.grow}>
          <Text style={st.sumTitle}>{vi.plan.summary(v.name, v.breedName, amount)}</Text>
          <Text style={st.sub}>
            {vi.plan.summarySub(
              dmy(draft.startsOn),
              dmy(draft.endsOn),
              qtyText(draft.expectedYield, v.yieldUnit),
            )}
          </Text>
        </View>
        <LinkButton title={vi.plan.edit} onPress={() => router.back()} />
      </View>
      <SectionLabel text={vi.plan.processFor(v.name)} />
      {options.isPending ? <Loading /> : null}
      {options.data?.length === 0 ? (
        <Empty
          text={v.kind === 'livestock' ? vi.plan.noProcessListLivestock : vi.plan.noProcessList}
        />
      ) : null}
      {options.data && options.data.length > 0 ? (
        <View style={[st.list, bad && st.listBad]}>
          {options.data.map((o, i) => {
            const on = o.id === draft.processId;
            return (
              <View key={o.id} style={[st.opt, i > 0 && st.optLine]}>
                <Pressable
                  accessibilityRole="radio"
                  accessibilityState={{ selected: on }}
                  onPress={() => patchDraft({ processId: o.id })}
                  style={st.optMain}
                >
                  <View style={[st.radio, on && st.radioOn]} />
                  <View style={st.grow}>
                    <Text style={st.optTitle}>{vi.plan.processCode(o.code, o.version)}</Text>
                    <Text style={st.sub}>
                      {o.name} · {vi.plan.processMeta(o.stepCount, formatDate(o.publishedAt))}
                    </Text>
                    {o.suggested ? <Badge text={vi.plan.suggested} tone="ok" /> : null}
                  </View>
                </Pressable>
                <LinkButton
                  title={vi.plan.view}
                  onPress={() => router.push({ pathname: '/ChonQuyTrinh', params: { id: o.id } })}
                />
              </View>
            );
          })}
        </View>
      ) : null}
      {chosen ? (
        <Card style={st.steps}>
          <View style={st.stepsHead}>
            <Text style={st.stepsTitle}>{vi.plan.stepsOf(chosen.code)}</Text>
            <Text style={st.sub}>{vi.plan.stepCount(chosen.stepCount)}</Text>
          </View>
          <Text style={st.stepsText}>{(chosen.stepNames ?? []).join(' · ')}</Text>
        </Card>
      ) : null}
    </Screen>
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
  foot: { flexDirection: 'row', gap: space[2] },
  back: { width: 110 },
  grow: { flex: 1, gap: 2 },
  sum: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    borderLeftWidth: 4,
    borderLeftColor: color.primary,
    paddingVertical: 10,
    paddingHorizontal: 14,
    ...cardShadow,
  },
  sumTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sub: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  list: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    borderWidth: 2,
    borderColor: 'transparent',
    paddingHorizontal: 14,
    paddingVertical: 2,
    ...cardShadow,
  },
  listBad: { borderColor: color.danger },
  opt: { flexDirection: 'row', alignItems: 'center', gap: space[2], minHeight: 60 },
  optLine: { borderTopWidth: 1, borderTopColor: color.divider },
  optMain: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    paddingVertical: space[2],
  },
  radio: {
    width: 22,
    height: 22,
    borderRadius: radius.pill,
    borderWidth: 2,
    borderColor: color.border,
  },
  radioOn: { borderWidth: 7, borderColor: color.primary },
  optTitle: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  steps: { gap: 2 },
  stepsHead: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'baseline',
    gap: space[2],
  },
  stepsTitle: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  stepsText: {
    fontSize: fontSize.caption,
    lineHeight: 20,
    color: color.textSecondary,
    fontFamily: fonts.regular,
  },
});
