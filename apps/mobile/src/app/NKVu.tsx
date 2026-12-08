import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, Text, View } from 'react-native';
import type { DiaryStep } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Badge, Check, Progress, s, Wizard } from '@/components/production';
import {
  DateModal,
  defaultWork,
  WorkEditor,
  workBody,
  type WorkValue,
} from '@/components/WorkEditor';
import {
  AppBar,
  Card,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useConfirm, useSteps } from '@/hooks/useProduction';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  canWrite,
  dmy,
  groupByStage,
  isOverdue,
  itemErrors,
  missingPhoto,
  stepSub,
  todayVn,
} from '@/logic/production';

/**
 * Nhật ký sản xuất bước 3/3: các bước theo giai đoạn; chọn nhiều bước đến hạn, nhập việc đã làm, chọn Ngày làm rồi
 * "Xác nhận đã làm" (FN-15 B3–B5, AC-01..03). Bước bắt buộc ảnh chưa có ảnh thì chặn (NKVuLoi).
 */
export default function NKVu() {
  const { planId } = useLocalSearchParams<{ planId: string }>();
  const q = useSteps(planId);
  const home = useHome();
  const confirm = useConfirm();
  const today = todayVn();
  const [selected, setSelected] = useState<string[]>([]);
  const [work, setWork] = useState<Record<string, WorkValue>>({});
  const [open, setOpen] = useState<string | null>(null);
  const [doneOn, setDoneOn] = useState(today);
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const { plan, steps } = q.data;
  const edit = canWrite(home.data?.modules, 'diary') && plan.status !== 'closed';
  const chosen = steps
    .filter((x) => selected.includes(x.id))
    .sort((a, b) => a.position - b.position);
  const valueOf = (x: DiaryStep) =>
    work[x.id] ?? defaultWork(plan.areaHa, x.suggestedMaterials, x.machineTypeId);
  const toggle = (x: DiaryStep) => {
    setSelected(selected.includes(x.id) ? selected.filter((i) => i !== x.id) : [...selected, x.id]);
    setBanner(null);
  };
  const submit = () => {
    const miss = missingPhoto(chosen);
    if (miss) {
      setBanner(miss);
      return;
    }
    setBanner(null);
    setErrors({});
    confirm.mutate(
      { doneOn, items: chosen.map((x) => ({ stepId: x.id, ...workBody(valueOf(x)) })) },
      {
        onError: (e) => {
          const f = fieldErrors(e);
          setErrors(f);
          setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') {
            setQueued(true);
            return;
          }
          setSelected([]);
          setWork({});
          router.push({
            pathname: '/NhatKyXong',
            params: { planId: plan.id, n: String(chosen.length), doneOn },
          });
        },
      },
    );
  };
  const openStep = steps.find((x) => x.id === open);
  const openIndex = chosen.findIndex((x) => x.id === open);
  return (
    <Screen
      bar={
        <AppBar
          title={vi.plan.planRow(plan.cropName, plan.varietyName)}
          sub={vi.diary.step3Sub(plan.processCode, plan.stepCount)}
        />
      }
      footer={
        edit && chosen.length > 0 ? (
          <View style={{ gap: space[2] }}>
            <Pressable accessibilityRole="button" onPress={() => setPickDate(true)}>
              <Text style={s.muted}>
                {vi.diary.doneOn}: {dmy(doneOn)}
                {doneOn === today ? ` (${vi.diary.today(dmy(today))})` : ''}
              </Text>
            </Pressable>
            <Button
              title={`${vi.diary.confirmDone} · ${vi.diary.selected(chosen.length)}`}
              onPress={submit}
              loading={confirm.isPending}
              disabled={queued}
            />
          </View>
        ) : undefined
      }
    >
      <Wizard items={vi.diary.wizard} active={2} />
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {plan.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      <Card style={{ gap: space[1] }}>
        <Text style={s.strong}>{vi.diary.progressTitle(plan.doneCount, plan.stepCount)}</Text>
        <Progress value={plan.stepCount > 0 ? plan.doneCount / plan.stepCount : 0} />
        <Text style={s.muted}>{vi.diary.planMeta(formatArea(plan.areaHa), plan.processCode)}</Text>
      </Card>
      {groupByStage(steps).map((g) => (
        <View key={g.index} style={{ gap: space[2] }}>
          <SectionLabel text={vi.diary.stage(g.index, g.name)} />
          {g.steps.map((x) => {
            const pick = edit && x.status === 'pending' && !x.isHarvest;
            const i = chosen.findIndex((c) => c.id === x.id);
            const errs = i >= 0 ? itemErrors(errors, i) : {};
            return (
              <View key={x.id} style={[s.item, { gap: space[1] }]}>
                <View style={[s.row, { justifyContent: 'space-between' }]}>
                  <Text style={s.muted}>{vi.diary.stepNo(x.position)}</Text>
                  {x.status === 'confirmed' ? (
                    <Badge text={vi.diary.confirmedOn(x.doneOn ? dmy(x.doneOn) : '')} tone="ok" />
                  ) : isOverdue(x, today) ? (
                    <Badge text={vi.diary.overdue} tone="danger" />
                  ) : (
                    <Badge text={vi.diary.dueOn(dmy(x.dueOn))} tone="neutral" />
                  )}
                </View>
                {pick ? (
                  <Check
                    label={x.name}
                    sub={stepSub(x)}
                    checked={i >= 0}
                    onPress={() => toggle(x)}
                  />
                ) : (
                  <Pressable
                    accessibilityRole="button"
                    onPress={() => router.push({ pathname: '/NKChiTiet', params: { id: x.id } })}
                  >
                    <Text style={s.strong}>{x.name}</Text>
                    <Text style={s.muted}>{stepSub(x)}</Text>
                  </Pressable>
                )}
                {x.isHarvest ? (
                  <>
                    <Text style={s.muted}>{vi.diary.harvestStep}</Text>
                    <LinkButton
                      title={vi.diary.openHarvest}
                      onPress={() =>
                        router.push({ pathname: '/DSSanLuong', params: { planId: plan.id } })
                      }
                    />
                  </>
                ) : null}
                {pick ? (
                  <View style={s.row}>
                    <LinkButton
                      title={`${x.photoRequired ? vi.diary.addPhotoRequired : vi.diary.addPhoto} · ${vi.diary.photos(x.photoCount)}`}
                      onPress={() => router.push({ pathname: '/NKChiTiet', params: { id: x.id } })}
                    />
                    {i >= 0 ? (
                      <LinkButton title={vi.diary.workTitle} onPress={() => setOpen(x.id)} />
                    ) : null}
                  </View>
                ) : null}
                {Object.keys(errs).length > 0 ? (
                  <ErrorBanner title={x.name} text={Object.values(errs).join(' ')} />
                ) : null}
              </View>
            );
          })}
        </View>
      ))}
      <DateModal
        visible={pickDate}
        title={vi.diary.doneOn}
        value={doneOn}
        onClose={() => setPickDate(false)}
        onPick={setDoneOn}
      />
      <Modal
        visible={openStep !== undefined}
        animationType="slide"
        onRequestClose={() => setOpen(null)}
      >
        {openStep ? (
          <Screen
            bar={
              <AppBar title={vi.diary.workTitle} sub={openStep.name} onBack={() => setOpen(null)} />
            }
            footer={<Button title={vi.diary.done} onPress={() => setOpen(null)} />}
          >
            {openStep.guide ? <Strip text={openStep.guide} /> : null}
            <WorkEditor
              value={valueOf(openStep)}
              onChange={(v) => setWork({ ...work, [openStep.id]: v })}
              errors={openIndex >= 0 ? itemErrors(errors, openIndex) : {}}
              cropGroup={plan.cropGroup}
            />
          </Screen>
        ) : null}
      </Modal>
    </Screen>
  );
}
