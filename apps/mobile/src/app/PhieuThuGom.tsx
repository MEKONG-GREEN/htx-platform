import * as Crypto from 'expo-crypto';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, Text, View } from 'react-native';
import type { CollectionTicket } from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Check, Progress, s } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  GhostButton,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useGps } from '@/hooks/useGps';
import { useHome } from '@/hooks/usePlatform';
import {
  useCollection,
  useConfirmStep,
  useCreateBatch,
  useWeighCandidates,
} from '@/hooks/useSales';
import { fieldErrors } from '@/logic/area';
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
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const t = q.data;
  const write = canWrite(home.data?.modules, 'sales');
  const step4 = t.steps.find((x) => x.no === 4)?.done ?? false;
  const canBatch =
    write && t.status === 'waiting_weigh' && step4 && (!t.batchId || t.batchStatus === 'failed');
  return (
    <Screen bar={<AppBar title={vi.collection.detailTitle} sub={t.code} />}>
      <Card style={{ gap: space[2] }}>
        <View style={[s.row, { justifyContent: 'space-between' }]}>
          <Text style={[s.checkLabel, { flex: 1 }]}>{t.staffName}</Text>
          <Badge
            text={
              t.status === 'waiting_weigh'
                ? vi.collection.collecting
                : vi.collection.status[t.status]
            }
            tone={t.status === 'done' ? 'ok' : t.status === 'ended' ? 'neutral' : 'info'}
          />
        </View>
        <Text style={s.muted}>
          {vi.collection.detailSub(
            seasonName(t.seasonKind, t.seasonYear),
            t.planName,
            `${t.parcelName} · ${formatArea(t.areaHa)}`,
            t.harvestedOn ? dm(t.harvestedOn) : null,
          )}
        </Text>
        <View style={[s.row, { justifyContent: 'space-between' }]}>
          <Text style={s.strong}>
            {vi.collection.forecast(
              t.forecastTon ? formatNumber(t.forecastTon) : null,
              formatNumber(t.forecastRolls ?? t.expectedRolls),
            )}
          </Text>
          <Text style={s.strong}>{`${Math.round(ticketProgress(t) * 100)}%`}</Text>
        </View>
        <Progress value={ticketProgress(t)} />
      </Card>
      {vi.collection.steps.map((name, i) => {
        const no = i + 1;
        const st = t.steps.find((x) => x.no === no);
        const state = stepState(t, no);
        const sub =
          state === 'done' && st?.doneOn
            ? vi.collection.stepDone(dm(st.doneOn))
            : no === 1
              ? vi.collection.required
              : no === 2
                ? vi.collection.optional
                : state === 'auto'
                  ? vi.collection.autoStep
                  : state === 'locked'
                    ? vi.collection.lockedStep
                    : null;
        return (
          <View key={name} style={[s.item, s.row, { gap: space[2] }]}>
            <View style={{ flex: 1 }}>
              <Check
                label={name}
                sub={sub}
                checked={state === 'done'}
                disabled={!write || state !== 'open'}
                onPress={() => setConfirming(no)}
              />
            </View>
            <Badge
              text={state === 'done' ? vi.collection.stepDoneBadge : vi.collection.stepTodo}
              tone={state === 'done' ? 'ok' : 'neutral'}
            />
          </View>
        );
      })}
      {t.status === 'waiting_weigh' ? (
        <Card style={{ gap: space[2], backgroundColor: color.primarySoft }}>
          <Text style={s.strong}>{vi.collection.weighHint}</Text>
          {t.batchId && t.batchStatus === 'draft' && t.batchCode ? (
            <LinkButton
              title={vi.collection.openBatch(t.batchCode)}
              onPress={() => router.push({ pathname: '/CanMau', params: { id: t.batchId } })}
            />
          ) : canBatch ? (
            <LinkButton title={vi.collection.makeBatch} onPress={() => setBatching(true)} />
          ) : null}
        </Card>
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
          setError(f.receivedRolls ?? f.doneOn ?? loginErrorText(e));
        },
        onSuccess: onClose,
      },
    );
  };
  return (
    <Modal visible animationType="slide" onRequestClose={onClose}>
      <View style={{ flex: 1, justifyContent: 'flex-end', backgroundColor: color.background }}>
        <View style={{ backgroundColor: color.surface, padding: space[4], gap: space[3] }}>
          <Text style={s.checkLabel}>{vi.collection.confirmTitle(name)}</Text>
          <Text style={s.muted}>{vi.collection.confirmSub(dmy(today))}</Text>
          {error ? <ErrorBanner text={error} /> : null}
          {no === 6 ? (
            <TextField
              label={vi.collection.received}
              required
              keyboardType="number-pad"
              value={rolls}
              onChangeText={setRolls}
              right={<Text style={s.muted}>{vi.collection.rollUnit}</Text>}
            />
          ) : null}
          <View style={[s.row, { gap: space[2] }]}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.collection.cancel} onPress={onClose} />
            </View>
            <View style={{ flex: 1 }}>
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
  const toggle = (x: string) =>
    setIds((cur) => (cur.includes(x) ? cur.filter((v) => v !== x) : [...cur, x]));
  const save = () => {
    const e: Record<string, string> = {};
    if (!point.trim()) e.collectionPoint = vi.collection.err.point;
    if (ids.length === 0) e.ticketIds = vi.collection.err.tickets;
    setErrors(e);
    if (Object.keys(e).length > 0) return;
    create.mutate(
      { id, collectionPoint: point.trim(), ticketIds: ids },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          setErrors(Object.keys(f).length > 0 ? f : { ticketIds: loginErrorText(err) });
        },
        onSuccess: (r) => {
          onClose();
          if (r.status === 'sent') router.push({ pathname: '/CanMau', params: { id } });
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
          <Button title={vi.collection.batchSave} onPress={save} loading={create.isPending} />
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
        {!candidates.isPending && items.length === 0 ? (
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
              sub={x.parcelName}
              checked={ids.includes(x.id)}
              onPress={() => toggle(x.id)}
            />
          </Pressable>
        ))}
      </Screen>
    </Modal>
  );
}
