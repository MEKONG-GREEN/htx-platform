import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useRef, useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import type { CollectionTicket } from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Unit } from '@/components/listParts';
import { TextField } from '@/components/TextField';
import { Icon } from '@/components/icons';
import { Badge, Check, Progress, s } from '@/components/production';
import { WaitingBadge } from '@/components/Waiting';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useHome } from '@/hooks/usePlatform';
import {
  useCollection,
  useConfirmStep,
  useCreateBatch,
  useWeighCandidates,
} from '@/hooks/useSales';
import { NeedsNetworkError } from '@/lib/outbox';
import { fieldErrors, firstError } from '@/logic/area';
import { isOffline } from '@/logic/offlineRead';
import type { TicketView } from '@/logic/pending';
import { loginErrorText } from '@/logic/auth';
import { canWrite, dm, dmy, isManager, seasonName, todayVn } from '@/logic/production';
import { stepState, ticketProgress } from '@/logic/sales';

/**
 * Phiếu thu gom rơm (PhieuThuGom, FN-23 B3–B6): 6 bước, chạm ô tích để xác nhận "Ghi ngày … · GPS tự lấy". Bước Cân
 * mẫu tự Xong khi lô được duyệt Đạt; Nhập kho khóa tới khi Cân mẫu Xong (AC-01) và ghi số cuộn nhập (G6-17).
 * "Lập phiếu cân" gom các phiếu cùng điểm tập kết đã xong bước Gom cuộn (G6-15).
 */
export default function PhieuThuGom() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useCollection(id);
  const [confirming, setConfirming] = useState<number | null>(null);
  const [batching, setBatching] = useState(false);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const t = q.data;
  // Phiếu máy chủ chưa có: chỉ xem tới khi gửi xong.
  const write = canWrite(home.data?.modules, 'sales') && !t.waiting?.locked;
  const step4 = t.steps.find((x) => x.no === 4)?.done ?? false;
  const canBatch =
    write && t.status === 'waiting_weigh' && step4 && (!t.batchId || t.batchStatus === 'failed');
  const pct = ticketProgress(t);
  return (
    <Screen
      bar={
        <AppBar
          title={vi.collection.detailTitle}
          sub={t.code || (t.waiting?.state === 'sent' ? vi.offline.sent : vi.offline.waiting)}
        />
      }
    >
      <Card style={st.head}>
        <View style={st.headRow}>
          <Text style={st.headName}>{t.staffName}</Text>
          <WaitingBadge waiting={t.waiting} />
          <Badge
            text={
              t.status === 'waiting_weigh'
                ? vi.collection.collecting
                : vi.collection.status[t.status]
            }
            tone={t.status === 'done' ? 'ok' : t.status === 'ended' ? 'neutral' : 'info'}
          />
        </View>
        <Text style={st.headSub}>
          {vi.collection.detailSub(
            seasonName(t.seasonKind, t.seasonYear),
            t.planName,
            `${t.staffName} · ${formatArea(t.areaHa)}`,
            t.harvestedOn ? dm(t.harvestedOn) : null,
          )}
        </Text>
        <View style={st.headRow}>
          <Text style={st.forecast}>
            {vi.collection.forecast(
              t.forecastTon ? formatNumber(t.forecastTon) : null,
              formatNumber(t.forecastRolls ?? t.expectedRolls),
            )}
          </Text>
          <Text style={st.pct}>{`${Math.round(pct * 100)}%`}</Text>
        </View>
        <Progress value={pct} />
      </Card>
      <Card style={st.steps}>
        {vi.collection.steps.map((name, i) => (
          <StepRow
            key={name}
            ticket={t}
            no={i + 1}
            name={name}
            first={i === 0}
            write={write}
            onPress={() => setConfirming(i + 1)}
          />
        ))}
      </Card>
      {t.status === 'waiting_weigh' ? (
        <View style={st.info}>
          <Text style={st.infoText}>{vi.collection.weighHint}</Text>
          {t.batchId && t.batchStatus === 'draft' && t.batchCode ? (
            <Pressable
              accessibilityRole="link"
              style={st.infoLink}
              onPress={() => router.push({ pathname: '/CanMau', params: { id: t.batchId } })}
            >
              <Text style={st.infoLinkText}>{vi.collection.openBatch(t.batchCode)}</Text>
            </Pressable>
          ) : canBatch ? (
            <Pressable
              accessibilityRole="link"
              style={st.infoLink}
              onPress={() => setBatching(true)}
            >
              <Text style={st.infoLinkText}>{vi.collection.makeBatch}</Text>
            </Pressable>
          ) : null}
        </View>
      ) : null}
      {t.status === 'waiting_review' && t.batchId && isManager(home.data) ? (
        <GhostButton
          title={vi.weigh.reviewTitle}
          onPress={() => router.push({ pathname: '/DuyetLo', params: { id: t.batchId } })}
        />
      ) : null}
      {confirming !== null ? (
        <ConfirmModal ticket={t} no={confirming} onClose={() => setConfirming(null)} />
      ) : null}
      {batching ? <BatchModal ticket={t} onClose={() => setBatching(false)} /> : null}
    </Screen>
  );
}

/** Một bước của phiếu: ô tích 32px (xong: đặc xanh; tự động/khóa: nền xám viền đứt), tên, dòng phụ, nhãn. */
function StepRow({
  ticket: t,
  no,
  name,
  first,
  write,
  onPress,
}: {
  ticket: TicketView;
  no: number;
  name: string;
  first: boolean;
  write: boolean;
  onPress: () => void;
}) {
  const step = t.steps.find((x) => x.no === no);
  const state = stepState(t, no);
  const done = state === 'done';
  const fixed = state === 'auto' || state === 'locked';
  const sub =
    done && step?.doneOn
      ? vi.collection.stepDone(dm(step.doneOn))
      : no === 1
        ? vi.collection.required
        : no === 2
          ? vi.collection.optional
          : state === 'auto'
            ? vi.collection.autoStep
            : state === 'locked'
              ? vi.collection.lockedStep
              : null;
  // Bước vừa bị máy chủ từ chối: gửi lại hoặc bỏ ở trang chủ trước.
  const disabled = !write || state !== 'open' || step?.waiting !== undefined;
  return (
    <View style={[st.step, !first && st.stepLine]}>
      <Pressable
        accessibilityRole="checkbox"
        accessibilityLabel={name}
        accessibilityState={{ checked: done, disabled }}
        disabled={disabled}
        onPress={onPress}
        hitSlop={6}
        style={[st.box, done ? st.boxDone : fixed ? st.boxFixed : st.boxOpen]}
      >
        {done ? <Icon name="check" size={18} strokeWidth={3} color={color.textOnPrimary} /> : null}
        {state === 'locked' ? (
          <Icon name="lock" size={16} strokeWidth={2} color={color.textMuted} />
        ) : null}
      </Pressable>
      <View style={st.stepText}>
        <Text style={[st.stepName, (done || fixed) && st.stepNameDim]}>{name}</Text>
        {sub ? <Text style={st.stepSub}>{sub}</Text> : null}
      </View>
      {step?.waiting && step.waiting.state !== 'sent' ? (
        <WaitingBadge waiting={step.waiting} />
      ) : (
        <Badge
          text={done ? vi.collection.stepDoneBadge : vi.collection.stepTodo}
          tone={done ? 'ok' : 'neutral'}
        />
      )}
    </View>
  );
}

/** Xác nhận một bước: ngày hôm nay, GPS tự lấy; bước Nhập kho nhập số cuộn (G6-17). */
function ConfirmModal({
  ticket,
  no,
  onClose,
}: {
  ticket: CollectionTicket;
  no: number;
  onClose: () => void;
}) {
  const confirm = useConfirmStep();
  const gps = useGps();
  const [rolls, setRolls] = useState(String(ticket.expectedRolls));
  const [error, setError] = useState<string | null>(null);
  const name = vi.collection.steps[no - 1] ?? '';
  const today = todayVn();
  const save = async () => {
    if (no === 6 && !/^\d{1,9}$/.test(rolls.trim())) {
      setError(vi.collection.err.received);
      return;
    }
    const at = await gps.get();
    confirm.mutate(
      {
        id: ticket.id,
        no,
        body: {
          doneOn: today,
          ...(at ? { lat: at.lat, lng: at.lng } : {}),
          ...(no === 6 ? { receivedRolls: Number(rolls.trim()) } : {}),
        },
      },
      {
        onError: (e) => {
          const f = fieldErrors(e);
          setError(f.receivedRolls ?? f.doneOn ?? firstError(f) ?? loginErrorText(e));
        },
        onSuccess: onClose,
      },
    );
  };
  return (
    <Modal visible transparent animationType="slide" onRequestClose={onClose}>
      <View style={st.sheetWrap}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={vi.collection.cancel}
          style={st.scrim}
          onPress={onClose}
        />
        <View style={st.sheet}>
          <View style={{ gap: 2 }}>
            <Text style={st.sheetTitle}>{vi.collection.confirmTitle(name)}</Text>
            <Text style={st.headSub}>{vi.collection.confirmSub(dmy(today))}</Text>
          </View>
          {error ? <ErrorBanner text={error} /> : null}
          {no === 6 ? (
            <TextField
              label={vi.collection.received}
              required
              keyboardType="number-pad"
              value={rolls}
              onChangeText={setRolls}
              right={<Unit text={vi.collection.rollUnit} />}
            />
          ) : null}
          <View style={st.sheetBtns}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.collection.cancel} onPress={onClose} />
            </View>
            <View style={{ flex: 1.4 }}>
              <Button
                title={vi.collection.confirm}
                onPress={() => void save()}
                loading={confirm.isPending || gps.busy}
              />
            </View>
          </View>
        </View>
      </View>
    </Modal>
  );
}

/** Lập phiếu cân (G6-15): gõ điểm tập kết, chọn các phiếu cùng điểm đã xong Gom cuộn; số cuộn lô = tổng dự kiến. */
function BatchModal({ ticket, onClose }: { ticket: CollectionTicket; onClose: () => void }) {
  const candidates = useWeighCandidates(true);
  const create = useCreateBatch();
  const [id] = useState(() => Crypto.randomUUID());
  const [point, setPoint] = useState('');
  const [ids, setIds] = useState<string[]>([ticket.id]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  // Gửi lại đúng nội dung cũ (mất mạng sau khi máy chủ đã lưu) thì giữ Idempotency-Key, để không tạo hai lô.
  const attempt = useRef<{ content: string; key: string } | null>(null);
  const toggle = (x: string) =>
    setIds((cur) => (cur.includes(x) ? cur.filter((v) => v !== x) : [...cur, x]));
  const save = () => {
    const e: Record<string, string> = {};
    if (!point.trim()) e.collectionPoint = vi.collection.err.point;
    if (ids.length === 0) e.ticketIds = vi.collection.err.tickets;
    setErrors(e);
    if (Object.keys(e).length > 0) return;
    const body = { id, collectionPoint: point.trim(), ticketIds: ids };
    const content = JSON.stringify(body);
    if (attempt.current?.content !== content)
      attempt.current = { content, key: Crypto.randomUUID() };
    create.mutate(
      { key: attempt.current.key, body },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          const text =
            err instanceof NeedsNetworkError ? vi.offline.batchNeedsNetwork : loginErrorText(err);
          setErrors(Object.keys(f).length > 0 ? f : { ticketIds: text });
        },
        onSuccess: () => {
          onClose();
          router.push({ pathname: '/CanMau', params: { id } });
        },
      },
    );
  };
  const items = candidates.data ?? [];
  return (
    <Modal visible animationType="slide" onRequestClose={onClose}>
      <Screen
        bar={<AppBar title={vi.collection.batchTitle} onBack={onClose} />}
        footer={
          <Button
            title={vi.collection.batchSave}
            onPress={save}
            loading={create.isPending}
            disabled={candidates.isError}
          />
        }
      >
        <TextField
          label={vi.collection.batchPoint}
          required
          placeholder={vi.collection.batchPointPlaceholder}
          value={point}
          onChangeText={setPoint}
          error={errors.collectionPoint}
        />
        <Strip text={vi.collection.batchTickets} />
        {errors.ticketIds ? <ErrorBanner text={errors.ticketIds} /> : null}
        {candidates.isPending ? <Loading /> : null}
        {candidates.isError ? (
          <Strip
            text={
              isOffline(candidates.error)
                ? vi.offline.batchNeedsNetwork
                : loginErrorText(candidates.error)
            }
          />
        ) : null}
        {candidates.isSuccess && items.length === 0 ? (
          <Empty text={vi.collection.batchNoTickets} />
        ) : null}
        {items.map((x) => (
          <Pressable key={x.id} style={s.item} accessibilityRole="none">
            <Check
              label={vi.collection.batchTicketRow(
                x.code,
                x.staffName,
                formatNumber(x.expectedRolls),
              )}
              checked={ids.includes(x.id)}
              onPress={() => toggle(x.id)}
            />
          </Pressable>
        ))}
      </Screen>
    </Modal>
  );
}

const st = StyleSheet.create({
  head: { gap: space[2] },
  headRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  headName: {
    flex: 1,
    fontSize: 18,
    letterSpacing: -0.4,
    color: color.text,
    fontFamily: fonts.heavy,
  },
  headSub: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  forecast: { flex: 1, fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  pct: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  steps: { gap: 0, paddingVertical: 2, paddingHorizontal: space[4] },
  step: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
    minHeight: 56,
    paddingVertical: 10,
  },
  stepLine: { borderTopWidth: 1, borderTopColor: color.divider },
  box: {
    width: 32,
    height: 32,
    borderRadius: 10,
    borderWidth: 2,
    alignItems: 'center',
    justifyContent: 'center',
  },
  boxDone: { backgroundColor: color.primary, borderColor: color.primary },
  boxOpen: { backgroundColor: color.surface, borderColor: color.primaryBorder },
  boxFixed: {
    backgroundColor: color.neutralSoft,
    borderColor: color.border,
    borderStyle: 'dashed',
  },
  stepText: { flex: 1, minWidth: 0 },
  stepName: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  stepNameDim: { color: color.textMuted },
  stepSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  info: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 10,
    paddingHorizontal: space[3],
    borderRadius: radius.lg,
    backgroundColor: color.secondarySoft,
  },
  infoText: {
    flex: 1,
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.secondary,
    fontFamily: fonts.regular,
  },
  infoLink: { minHeight: size.touchTarget, justifyContent: 'center' },
  infoLinkText: { fontSize: fontSize.small, color: color.secondary, fontFamily: fonts.bold },
  sheetWrap: { flex: 1, justifyContent: 'flex-end' },
  scrim: { ...StyleSheet.absoluteFill, backgroundColor: color.scrim, opacity: 0.4 },
  sheet: {
    backgroundColor: color.surface,
    borderTopLeftRadius: 20,
    borderTopRightRadius: 20,
    borderTopWidth: 1,
    borderTopColor: color.divider,
    paddingTop: 14,
    paddingHorizontal: space[4],
    paddingBottom: 24,
    gap: space[3],
  },
  sheetTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  sheetBtns: { flexDirection: 'row', gap: 10 },
});
