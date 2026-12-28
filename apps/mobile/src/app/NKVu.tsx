import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import type { DiaryStep } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { Badge, Progress, Wizard } from '@/components/production';
import { ReviewMine } from '@/components/Review';
import { WaitingBadge } from '@/components/Waiting';
import { DateModal, WorkEditor } from '@/components/WorkEditor';
import {
  AppBar,
  ErrorBanner,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useRedo } from '@/hooks/useFailed';
import { useHome } from '@/hooks/usePlatform';
import { useConfirm, useSteps } from '@/hooks/useProduction';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoChange } from '@/logic/failedOps';
import { planAmount } from '@/logic/livestock';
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
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { ConfirmOutcome } from '@/logic/confirmEach';
import {
  defaultWork,
  doneOnError,
  workBody,
  workErrors,
  workOf,
  type WorkValue,
} from '@/logic/work';
import type { OutboxItem } from '@/lib/outbox';

/** Lỗi theo bước: id bước → lỗi từng ô ('' là lỗi chung của bước). */
type StepErrors = Record<string, Record<string, string>>;

const bannerOf = (errors: StepErrors): string =>
  errorListText(
    Object.fromEntries(
      Object.entries(errors).flatMap(([id, e]) =>
        Object.entries(e).map(([k, v]) => [`${id}.${k}`, v]),
      ),
    ),
  );

/** Lỗi máy chủ trả cho một bước: lỗi từng ô, không có thì câu lỗi chung. */
function rejectedErrors(failed: ConfirmOutcome['failed']): StepErrors {
  return Object.fromEntries(
    failed.map(({ stepId, error }) => {
      const own = itemErrors(fieldErrors(error), 0);
      return [stepId, errorCount(own) > 0 ? own : { '': loginErrorText(error) }];
    }),
  );
}

/**
 * Nhật ký sản xuất bước 3/3: các bước theo giai đoạn; chọn nhiều bước đến hạn, nhập việc đã làm, chọn Ngày làm rồi
 * "Xác nhận đã làm" (FN-15 B3–B5, AC-01..03). Bước bắt buộc ảnh chưa có ảnh thì chặn (NKVuLoi).
 */
export default function NKVu() {
  const { redo } = useLocalSearchParams<{ redo?: string }>();
  const { op, ready } = useRedo(redo);
  return ready ? <ConfirmSteps redo={op} /> : <Loading />;
}

/** `redo`: lần xác nhận bị máy chủ từ chối, mở lại với nội dung đã nhập. */
function ConfirmSteps({ redo }: { redo: OutboxItem | undefined }) {
  // `step`, `review`: mở từ màn "Cần xem lại", bước đã bị người khác bỏ xác nhận.
  const {
    planId,
    step: reviewStep,
    review,
  } = useLocalSearchParams<{ planId: string; step?: string; review?: string }>();
  const before = redoChange(redo, 'stepDone');
  const replaced = review ?? redo?.id;
  const q = useSteps(planId);
  const home = useHome();
  const confirm = useConfirm();
  const today = todayVn();
  const [selected, setSelected] = useState<string[]>(reviewStep ? [reviewStep] : []);
  const [work, setWork] = useState<Record<string, WorkValue>>(
    before ? { [before.stepId]: workOf(before.work) } : {},
  );
  const [open, setOpen] = useState<string | null>(null);
  const [doneOn, setDoneOn] = useState(before?.doneOn ?? today);
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<StepErrors>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const { plan, steps } = q.data;
  const edit = canWrite(home.data?.modules, 'diary') && plan.status !== 'closed';
  const chosen = steps
    .filter((x) => x.status === 'pending' && selected.includes(x.id))
    .sort((a, b) => a.position - b.position);
  const valueOf = (x: DiaryStep) =>
    work[x.id] ??
    defaultWork(
      plan.kind === 'livestock' ? '' : plan.areaHa,
      x.suggestedMaterials,
      x.machineTypeId,
    );
  const toggle = (x: DiaryStep) => {
    setSelected(selected.includes(x.id) ? selected.filter((i) => i !== x.id) : [...selected, x.id]);
    setBanner(null);
    setQueued(null);
  };
  const submit = () => {
    const miss = missingPhoto(chosen);
    if (miss) {
      setBanner(miss);
      return;
    }
    const badDate = doneOnError(doneOn, today);
    if (badDate) {
      setBanner(badDate);
      return;
    }
    // Nội dung chưa đủ hoặc sai: báo lỗi theo bước ngay cả khi mất mạng, không gửi đi.
    const bad: StepErrors = Object.fromEntries(
      chosen
        .map((x) => [x.id, workErrors(valueOf(x), plan)] as const)
        .filter(([, e]) => errorCount(e) > 0),
    );
    if (Object.keys(bad).length > 0) {
      setErrors(bad);
      setBanner(bannerOf(bad));
      return;
    }
    setBanner(null);
    setErrors({});
    setQueued(null);
    confirm.mutate(
      {
        doneOn,
        items: chosen.map((x) => ({ stepId: x.id, ...workBody(valueOf(x)) })),
        review: replaced && reviewStep ? { id: replaced, stepId: reviewStep } : undefined,
      },
      {
        onError: (e) => setBanner(loginErrorText(e)),
        onSuccess: finish,
      },
    );
  };
  /** Bước đã ghi thì bỏ chọn; bước máy chủ từ chối giữ nguyên nội dung đã nhập để sửa rồi xác nhận lại. */
  const finish = (r: ConfirmOutcome) => {
    const rejected = r.failed.map((f) => f.stepId);
    setSelected(rejected);
    setWork((w) => Object.fromEntries(Object.entries(w).filter(([id]) => rejected.includes(id))));
    setQueued(r.reason);
    if (rejected.length > 0) {
      const errs = rejectedErrors(r.failed);
      setErrors(errs);
      setBanner(bannerOf(errs));
      return;
    }
    if (r.queued.length > 0) return;
    router.push({
      pathname: '/NhatKyXong',
      params: { planId: plan.id, n: String(r.sent.length), doneOn },
    });
  };
  const openStep = steps.find((x) => x.id === open);
  const ratio = plan.stepCount > 0 ? plan.doneCount / plan.stepCount : 0;
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.plan.planRow(plan.cropName, plan.varietyName)}
            sub={vi.diary.step3Sub(plan.processCode, plan.stepCount)}
          />
          <View style={st.wz}>
            <Wizard items={vi.diary.wizard} active={2} />
          </View>
          <View style={st.prg}>
            <View style={st.prgHead}>
              <Text style={st.prgTitle}>
                {vi.diary.progressTitle(plan.doneCount, plan.stepCount)}
              </Text>
              <Text style={st.small}>{vi.diary.planMeta(planAmount(plan), plan.processCode)}</Text>
            </View>
            <Progress value={ratio} />
          </View>
        </>
      }
      footer={
        edit && chosen.length > 0 ? (
          <View style={st.bulk}>
            <Pressable
              accessibilityRole="button"
              onPress={() => setPickDate(true)}
              style={st.bulkText}
            >
              <Text style={st.bulkTitle}>{vi.diary.selected(chosen.length)}</Text>
              <Text style={st.small}>
                {vi.diary.doneOn}: {doneOn === today ? vi.diary.today(dmy(today)) : dmy(doneOn)} ▾
              </Text>
            </Pressable>
            <View style={st.bulkBtn}>
              <Button title={vi.diary.confirmDone} onPress={submit} loading={confirm.isPending} />
            </View>
          </View>
        ) : undefined
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      <ReviewMine reviewId={review} />
      {plan.status === 'closed' ? <Strip text={vi.diary.closedNote} /> : null}
      {groupByStage(steps).map((g) => (
        <View key={g.index} style={st.group}>
          <Text style={st.stage}>{vi.diary.stage(g.index, g.name)}</Text>
          <View style={st.list}>
            {g.steps.map((x, k) => {
              const pick = edit && x.status === 'pending' && !x.isHarvest;
              const on = chosen.some((c) => c.id === x.id);
              const errs = on ? (errors[x.id] ?? {}) : {};
              const done = x.status === 'confirmed';
              const needPhoto = x.photoRequired && x.photoCount === 0;
              const bad = on && needPhoto && banner !== null;
              const detail = () => router.push({ pathname: '/NKChiTiet', params: { id: x.id } });
              return (
                <View key={x.id} style={[st.row, k > 0 && st.rowLine]}>
                  <View style={st.top}>
                    {pick ? (
                      <Pressable
                        accessibilityRole="checkbox"
                        accessibilityState={{ checked: on }}
                        accessibilityLabel={vi.diary.stepNo(x.position)}
                        onPress={() => toggle(x)}
                        style={st.cbHit}
                      >
                        <View style={[st.cb, on && st.cbOn, bad && st.cbBad]}>
                          {on ? (
                            <Icon
                              name="check"
                              size={16}
                              strokeWidth={3}
                              color={color.textOnPrimary}
                            />
                          ) : null}
                        </View>
                      </Pressable>
                    ) : null}
                    <View style={[st.num, done && st.numDone, on && st.numSel]}>
                      <Text style={[st.numWord, done && st.numTextDone, on && st.numTextSel]}>
                        {vi.diary.stepWord}
                      </Text>
                      <Text style={[st.numN, done && st.numTextDone, on && st.numTextSel]}>
                        {x.position}
                      </Text>
                    </View>
                    <Pressable accessibilityRole="button" onPress={detail} style={st.tt}>
                      <Text style={st.ttTitle}>{x.name}</Text>
                      {stepSub(x) ? <Text style={st.small}>{stepSub(x)}</Text> : null}
                    </Pressable>
                    <Icon name="chevron" size={20} strokeWidth={2} color={color.textMuted} />
                  </View>
                  <View style={st.acts}>
                    <WaitingBadge waiting={x.waiting} />
                    {done ? (
                      <Badge text={vi.diary.confirmedOn(x.doneOn ? dmy(x.doneOn) : '')} tone="ok" />
                    ) : isOverdue(x, today) ? (
                      <Badge text={vi.diary.overdue} tone="danger" />
                    ) : (
                      <Badge text={vi.diary.dueOn(dmy(x.dueOn))} tone="neutral" />
                    )}
                    {pick ? (
                      <Pressable
                        accessibilityRole="button"
                        onPress={detail}
                        style={[st.ph, needPhoto && st.phNeed]}
                      >
                        <Text style={[st.phText, needPhoto && st.phTextNeed]}>
                          {x.photoCount > 0
                            ? `${vi.diary.photos(x.photoCount)} · ${vi.diary.addPhoto}`
                            : x.photoRequired
                              ? vi.diary.addPhotoRequired
                              : vi.diary.addPhoto}
                        </Text>
                      </Pressable>
                    ) : null}
                    {on ? (
                      <Pressable
                        accessibilityRole="button"
                        onPress={() => setOpen(x.id)}
                        style={st.cf}
                      >
                        <Text style={st.cfText}>{vi.diary.workTitle}</Text>
                      </Pressable>
                    ) : null}
                  </View>
                  {x.isHarvest ? (
                    <View style={st.harvest}>
                      <Text style={st.small}>{vi.diary.harvestStep}</Text>
                      <LinkButton
                        title={vi.diary.openHarvest}
                        onPress={() =>
                          router.push({ pathname: '/DSSanLuong', params: { planId: plan.id } })
                        }
                      />
                    </View>
                  ) : null}
                  {Object.keys(errs).length > 0 ? (
                    <ErrorBanner title={x.name} text={Object.values(errs).join(' ')} />
                  ) : null}
                </View>
              );
            })}
          </View>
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
              errors={errors[openStep.id] ?? {}}
              plan={plan}
            />
          </Screen>
        ) : null}
      </Modal>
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
  prg: {
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
    paddingHorizontal: space[4],
    paddingVertical: 10,
    gap: 6,
  },
  prgHead: {
    flexDirection: 'row',
    alignItems: 'baseline',
    justifyContent: 'space-between',
    gap: space[2],
  },
  prgTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  small: {
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  bulk: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  bulkText: { flex: 1, minHeight: size.touchTarget, justifyContent: 'center' },
  bulkTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  bulkBtn: { flexShrink: 0, minWidth: 170 },
  group: { gap: space[2] },
  stage: { fontSize: fontSize.caption, color: color.textSecondary, fontFamily: fonts.heavy },
  list: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingHorizontal: space[3],
    ...cardShadow,
  },
  row: { gap: space[2], paddingVertical: 10 },
  rowLine: { borderTopWidth: 1, borderTopColor: color.divider },
  top: { flexDirection: 'row', alignItems: 'center', gap: 10 },
  cbHit: {
    width: size.touchTarget,
    height: size.touchTarget,
    marginHorizontal: -9,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cb: {
    width: 26,
    height: 26,
    borderRadius: radius.sm,
    borderWidth: 2,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  cbOn: { backgroundColor: color.primary, borderColor: color.primary },
  cbBad: { backgroundColor: color.danger, borderColor: color.danger },
  num: {
    minWidth: 52,
    height: 44,
    borderRadius: 10,
    backgroundColor: color.neutralSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  numDone: { backgroundColor: color.primary },
  numSel: { backgroundColor: color.successSoft },
  numWord: { fontSize: fontSize.small, color: color.textSecondary, fontFamily: fonts.bold },
  numN: { fontSize: 20, lineHeight: 22, color: color.textSecondary, fontFamily: fonts.heavy },
  numTextDone: { color: color.textOnPrimary },
  numTextSel: { color: color.primary },
  tt: { flex: 1, gap: 2, minHeight: size.touchTarget, justifyContent: 'center' },
  ttTitle: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  acts: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    justifyContent: 'flex-end',
    alignItems: 'center',
    gap: space[2],
  },
  ph: {
    minHeight: size.touchTarget,
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    justifyContent: 'center',
  },
  phNeed: { borderColor: color.danger },
  phText: { fontSize: fontSize.caption, color: color.primary, fontFamily: fonts.bold },
  phTextNeed: { color: color.danger },
  cf: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    backgroundColor: color.primary,
    justifyContent: 'center',
  },
  cfText: { fontSize: fontSize.caption, color: color.textOnPrimary, fontFamily: fonts.bold },
  harvest: { gap: 2 },
});
