import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { formatArea, formatDate, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, s, Wizard } from '@/components/production';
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
} from '@/components/ui';
import { useCreatePlan, useProcessOptions } from '@/hooks/useProduction';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { dmy, qtyText, sumParcels } from '@/logic/production';
import { patchDraft, setDraft, usePlanDraft } from '@/lib/planDraft';

/** Bước 3/3: quy trình Admin soạn cho cây, gợi ý theo giống; "Lưu kế hoạch" (FN-14 B4, B5). Lỗi là KHBuoc3Loi. */
export default function KHBuoc3() {
  const draft = usePlanDraft();
  const options = useProcessOptions(draft?.variety?.id ?? null);
  const create = useCreatePlan();
  const [errors, setErrors] = useState<string[]>([]);
  const [queued, setQueued] = useState(false);
  if (!draft?.variety) return <Empty />;
  const v = draft.variety;
  const area = sumParcels(draft.parcels);
  const chosen = options.data?.find((o) => o.id === draft.processId);
  const save = () => {
    if (!draft.processId) {
      setErrors([vi.plan.noProcess]);
      return;
    }
    setErrors([]);
    create.mutate(
      {
        id: draft.id,
        seasonId: draft.seasonId,
        varietyId: v.id,
        processId: draft.processId,
        parcels: draft.parcels,
        intercrop: draft.intercrop,
        startsOn: draft.startsOn,
        endsOn: draft.endsOn,
        expectedYield: draft.expectedYield,
        ...(draft.copiedFromId ? { copiedFromId: draft.copiedFromId } : {}),
      },
      {
        onError: (e) => {
          const f = Object.values(fieldErrors(e));
          setErrors(f.length > 0 ? f : [loginErrorText(e)]);
        },
        onSuccess: (r) => {
          if (r.status === 'queued') {
            setQueued(true);
            return;
          }
          setDraft(null);
          router.replace({ pathname: '/KHXong', params: { id: r.data.plan.id } });
        },
      },
    );
  };
  return (
    <Screen
      bar={<AppBar title={vi.plan.wizardTitle} sub={vi.plan.step3Sub} />}
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ width: 96 }}>
            <GhostButton title={vi.form.back} onPress={() => router.back()} />
          </View>
          <View style={{ flex: 1 }}>
            <Button
              title={vi.plan.save}
              onPress={save}
              loading={create.isPending}
              disabled={queued}
            />
          </View>
        </View>
      }
    >
      <Wizard items={vi.plan.wizard} active={2} />
      {errors.length > 0 ? <ErrorBanner text={errors.join(' ')} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      <Card style={{ gap: space[1] }}>
        <View style={[s.row, { justifyContent: 'space-between' }]}>
          <Text style={s.strong}>{vi.plan.summary(v.cropName, v.name, formatArea(area))}</Text>
          <LinkButton title={vi.plan.edit} onPress={() => router.back()} />
        </View>
        <Text style={s.muted}>
          {vi.plan.summarySub(
            dmy(draft.startsOn),
            dmy(draft.endsOn),
            qtyText(draft.expectedYield, v.yieldUnit),
          )}
        </Text>
      </Card>
      <SectionLabel text={vi.plan.processFor(v.cropName)} />
      {options.isPending ? <Loading /> : null}
      {options.data?.length === 0 ? <Empty text={vi.plan.noProcessList} /> : null}
      {options.data?.map((o) => (
        <Pressable
          key={o.id}
          accessibilityRole="radio"
          accessibilityState={{ selected: o.id === draft.processId }}
          onPress={() => patchDraft({ processId: o.id })}
          style={[s.item, o.id === draft.processId && s.itemOn]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{vi.plan.processCode(o.code, o.version)}</Text>
            {o.suggested ? <Badge text={vi.plan.suggested} tone="ok" /> : null}
          </View>
          <Text style={s.muted}>{vi.plan.processMeta(o.stepCount, formatDate(o.publishedAt))}</Text>
          <LinkButton
            title={vi.plan.view}
            onPress={() => router.push({ pathname: '/ChonQuyTrinh', params: { id: o.id } })}
          />
        </Pressable>
      ))}
      {chosen ? (
        <Card style={{ gap: space[1] }}>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.strong}>{vi.plan.stepsOf(chosen.code)}</Text>
            <Text style={s.muted}>{vi.plan.stepCount(chosen.stepCount)}</Text>
          </View>
          <Text style={s.muted}>{(chosen.stepNames ?? []).join(' · ')}</Text>
        </Card>
      ) : null}
    </Screen>
  );
}
