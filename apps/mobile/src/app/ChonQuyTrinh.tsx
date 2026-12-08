import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { s } from '@/components/production';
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
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useProcessOption, useSendFeedback } from '@/hooks/useProduction';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canWrite } from '@/logic/production';
import { patchDraft, usePlanDraft } from '@/lib/planDraft';

/** Xem quy trình: các giai đoạn, bước theo ngày thứ; "Gửi góp ý" cho Admin; "Dùng quy trình này" (FN-14 B4). */
export default function ChonQuyTrinh() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useProcessOption(id);
  const draft = usePlanDraft();
  const home = useHome();
  const [stage, setStage] = useState(0);
  const [fb, setFb] = useState<string | null>(null);
  const [sent, setSent] = useState(false);
  const send = useSendFeedback();
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const p = q.data;
  const total = p.stages.reduce((n, x) => n + x.steps.length, 0);
  const before = p.stages.slice(0, stage).reduce((n, x) => n + x.steps.length, 0);
  const st = p.stages[stage];
  const edit = canWrite(home.data?.modules, 'plan');
  return (
    <Screen
      bar={
        <AppBar
          title={vi.plan.chooseTitle}
          sub={
            draft?.variety
              ? vi.plan.chooseSub(draft.variety.cropName, draft.variety.name)
              : p.cropName
          }
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          {draft ? (
            <Button
              title={vi.plan.useProcess}
              onPress={() => {
                patchDraft({ processId: p.id });
                router.back();
              }}
            />
          ) : null}
          {edit ? <GhostButton title={vi.plan.feedback} onPress={() => setFb('')} /> : null}
        </View>
      }
    >
      {sent ? <Strip text={vi.plan.feedbackSent} /> : null}
      <Card style={{ gap: space[1] }}>
        <Text style={s.strong}>{vi.plan.processCode(p.code, p.version)}</Text>
        <Text style={s.muted}>
          {vi.plan.processDesc(p.varietyName ?? null, p.stages.length, total)}
        </Text>
      </Card>
      <SectionLabel text={`${vi.plan.stages} · ${vi.plan.stagesHint}`} />
      <View style={s.row}>
        {p.stages.map((x, i) => (
          <Pressable
            key={x.name + i}
            accessibilityRole="button"
            accessibilityLabel={x.name}
            onPress={() => setStage(i)}
            style={{
              width: 44,
              height: 44,
              borderRadius: 22,
              borderWidth: 2,
              borderColor: i === stage ? color.primary : color.border,
              backgroundColor: i === stage ? color.primarySoft : color.surface,
              alignItems: 'center',
              justifyContent: 'center',
            }}
          >
            <Text style={s.strong}>{i + 1}</Text>
          </Pressable>
        ))}
      </View>
      {st ? (
        <Card style={{ gap: space[2] }}>
          <Text style={s.strong}>{vi.plan.stageHead(stage + 1, st.name, st.steps.length)}</Text>
          {st.steps.map((x, i) => (
            <View key={i} style={{ gap: 2 }}>
              <Text style={s.strong}>
                {before + i + 1}. {x.name}
              </Text>
              <Text style={s.muted}>
                {[
                  vi.plan.day(x.dayOffset),
                  (x.materials ?? [])
                    .map((m) => m.materialName)
                    .filter(Boolean)
                    .join(', '),
                  x.machineTypeName,
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </Text>
            </View>
          ))}
        </Card>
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
            <ErrorBanner text={fieldErrors(send.error).content ?? loginErrorText(send.error)} />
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
