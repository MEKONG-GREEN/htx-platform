import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import { formatStepDays, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
  fonts,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useProcessOption, useSendFeedback } from '@/hooks/useProduction';
import { fieldErrors, firstError } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { draftSubject } from '@/logic/livestock';
import { canWrite } from '@/logic/production';
import { patchDraft, usePlanDraft } from '@/lib/planDraft';

/** Xem quy trình: các giai đoạn, bước theo ngày thứ; "Gửi góp ý" cho Admin; "Dùng quy trình này" (FN-14 B4). */
export default function ChonQuyTrinh() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useProcessOption(id);
  const draft = usePlanDraft();
  const subject = draft ? draftSubject(draft) : null;
  const home = useHome();
  const [stage, setStage] = useState(0);
  const [fb, setFb] = useState<string | null>(null);
  const [sent, setSent] = useState(false);
  const send = useSendFeedback();
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const p = q.data;
  const total = p.stages.reduce((n, x) => n + x.steps.length, 0);
  const before = p.stages.slice(0, stage).reduce((n, x) => n + x.steps.length, 0);
  const stepMeta = (x: (typeof p.stages)[number]['steps'][number]) =>
    [
      (x.materials ?? [])
        .map((m) => m.materialName)
        .filter(Boolean)
        .join(', '),
      x.machineTypeName,
    ]
      .filter(Boolean)
      .join(' · ');
  const cur = p.stages[stage];
  const edit = canWrite(home.data?.modules, 'plan');
  return (
    <Screen
      bar={
        <AppBar
          title={vi.plan.chooseTitle}
          sub={subject ? vi.plan.chooseSub(subject.name, subject.breedName) : p.cropName}
        />
      }
      footer={
        draft || edit ? (
          <View style={st.foot}>
            {edit ? (
              <View style={draft ? st.fbBtn : st.grow}>
                <GhostButton title={vi.plan.feedback} onPress={() => setFb('')} />
              </View>
            ) : null}
            {draft ? (
              <View style={st.grow}>
                <Button
                  title={vi.plan.useProcess}
                  onPress={() => {
                    patchDraft({ processId: p.id });
                    router.back();
                  }}
                />
              </View>
            ) : null}
          </View>
        ) : undefined
      }
    >
      {sent ? <Strip text={vi.plan.feedbackSent} /> : null}
      <Card style={st.procCard}>
        <View style={st.proc}>
          <View style={st.radioOn} />
          <View style={st.grow}>
            <Text style={st.procTitle}>{vi.plan.processCode(p.code, p.version)}</Text>
            <Text style={st.small}>{p.name}</Text>
            <Text style={st.small}>
              {vi.plan.processDesc(p.varietyName ?? null, p.stages.length, total)}
            </Text>
          </View>
        </View>
      </Card>
      <Card style={st.panel}>
        <View style={st.panelHead}>
          <Text style={st.panelTitle}>{vi.plan.stages}</Text>
          <Text style={st.small}>{vi.plan.stagesHint}</Text>
        </View>
        <View style={st.stages}>
          <View style={st.stageLine} />
          {p.stages.map((x, i) => {
            const on = i === stage;
            return (
              <Pressable
                key={x.name + i}
                accessibilityRole="tab"
                accessibilityLabel={x.name}
                accessibilityState={{ selected: on }}
                onPress={() => setStage(i)}
                style={st.stage}
              >
                <View style={[st.dot, on && st.dotOn]}>
                  <Text style={[st.dotText, on && st.dotTextOn]}>{i + 1}</Text>
                </View>
                <Text style={[st.stageName, on && st.stageNameOn]} numberOfLines={2}>
                  {x.name}
                </Text>
              </Pressable>
            );
          })}
        </View>
      </Card>
      {cur ? (
        <>
          <SectionLabel text={vi.plan.stageHead(stage + 1, cur.name, cur.steps.length)} />
          {cur.steps.map((x, i) => (
            <View key={i} style={st.step}>
              <View style={st.stepNo}>
                <Text style={st.stepNoText}>{before + i + 1}</Text>
              </View>
              <Text style={st.stepDay}>{formatStepDays(x, p.anchorName)}</Text>
              <View style={st.grow}>
                <Text style={st.stepName}>{x.name}</Text>
                {stepMeta(x) ? <Text style={st.small}>{stepMeta(x)}</Text> : null}
              </View>
            </View>
          ))}
        </>
      ) : null}
      <Modal visible={fb !== null} animationType="slide" onRequestClose={() => setFb(null)}>
        <Screen
          bar={
            <AppBar
              title={vi.plan.feedbackTitle}
              sub={vi.plan.processCode(p.code, p.version)}
              onBack={() => setFb(null)}
            />
          }
          footer={
            <Button
              title={vi.plan.feedback}
              loading={send.isPending}
              onPress={() =>
                send.mutate(
                  { processId: p.id, version: p.version, content: fb ?? '' },
                  {
                    onSuccess: () => {
                      setFb(null);
                      setSent(true);
                    },
                  },
                )
              }
            />
          }
        >
          {send.error ? (
            <ErrorBanner
              text={
                fieldErrors(send.error).content ??
                firstError(fieldErrors(send.error)) ??
                loginErrorText(send.error)
              }
            />
          ) : null}
          <TextField
            label={vi.plan.feedbackContent}
            required
            multiline
            value={fb ?? ''}
            onChangeText={setFb}
          />
        </Screen>
      </Modal>
    </Screen>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[2] },
  fbBtn: { width: 120 },
  grow: { flex: 1, gap: 2 },
  procCard: { paddingVertical: space[2] },
  proc: { flexDirection: 'row', alignItems: 'center', gap: space[3], minHeight: 56 },
  radioOn: {
    width: 22,
    height: 22,
    borderRadius: radius.pill,
    borderWidth: 7,
    borderColor: color.primary,
  },
  procTitle: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  small: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  panel: { gap: space[3] },
  panelHead: { gap: 2 },
  panelTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  stages: { flexDirection: 'row', alignItems: 'flex-start' },
  stageLine: {
    position: 'absolute',
    left: 22,
    right: 22,
    top: 21,
    height: 2,
    backgroundColor: color.border,
  },
  stage: { flex: 1, alignItems: 'center', gap: space[1] },
  dot: {
    width: 44,
    height: 44,
    borderRadius: radius.pill,
    borderWidth: 2,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  dotOn: { borderWidth: 3, borderColor: color.brand, backgroundColor: color.successSoft },
  dotText: { fontSize: fontSize.body, color: color.textSecondary, fontFamily: fonts.heavy },
  dotTextOn: { color: color.primary },
  stageName: {
    maxWidth: 64,
    fontSize: fontSize.small,
    lineHeight: 18,
    textAlign: 'center',
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  stageNameOn: { color: color.primary },
  step: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minHeight: 52,
    paddingVertical: 6,
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
  },
  stepNo: {
    width: 40,
    height: 40,
    borderRadius: 10,
    backgroundColor: color.successSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepNoText: { fontSize: 20, color: color.primary, fontFamily: fonts.heavy },
  stepDay: { maxWidth: 76, fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  stepName: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
});
