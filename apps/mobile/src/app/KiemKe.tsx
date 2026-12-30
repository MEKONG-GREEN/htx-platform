import * as Crypto from 'expo-crypto';
import { Redirect, router, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { FlatList, Modal, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import type { Stocktake, StocktakeInput, StocktakeReason } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { s } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useOpenStocktake, useSaveStocktake, useStock, useStocktake } from '@/hooks/useInventory';
import { errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  countForm,
  countSummary,
  diffOf,
  formatSigned,
  qty,
  stepQty,
  type CountForm,
} from '@/logic/inventory';
import { dmy, normalizeQty, todayVn } from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Kiểm kê vật tư (FN-17 B2–B4) theo thiết kế KiemKe: phiếu gồm mọi vật tư đã từng có trong kho (G5-14); ô Thực tế bắt
 * đầu bằng số hệ thống, chỉnh bằng −/+ hoặc gõ số lẻ; lệch = thực tế − hệ thống; dòng lệch phải chọn lý do (AC-02), còn
 * thiếu thì nút "Lưu số kiểm kê" mờ. Lưu tạo điều chỉnh tồn (AC-01). Không có "Lưu tạm" (thiết kế); máy chủ vẫn giữ một
 * phiếu nháp đang mở để hai người không kiểm kê cùng lúc.
 */
export default function KiemKe() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const stock = useStock();
  if (id) return <Editor id={id} />;
  if (stock.isPending) return <Loading />;
  if (stock.isLoadingError) return <LoadError onRetry={() => void stock.refetch()} />;
  const draft = stock.data.draftStocktakeId;
  if (draft) return <Redirect href={{ pathname: '/KiemKe', params: { id: draft } }} />;
  return <Opener />;
}

/** Mở phiếu nháp mới (máy chủ trả phiếu nháp đang có nếu người khác vừa mở). */
function Opener() {
  const open = useOpenStocktake();
  const { mutate } = open;
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  useEffect(() => {
    mutate(
      { id: Crypto.randomUUID(), countedOn: todayVn() },
      {
        onSuccess: (r) => {
          if (r.status === 'sent')
            router.replace({ pathname: '/KiemKe', params: { id: r.data.id } });
          else setQueued(r.reason);
        },
      },
    );
  }, [mutate]);
  if (open.isError)
    return (
      <LoadError text={loginErrorText(open.error)} onRetry={() => router.replace('/KiemKe')} />
    );
  if (queued)
    return (
      <Screen bar={<AppBar title={vi.stocktake.title} close />}>
        <Strip text={queued === 'server' ? queuedText(queued) : vi.form.offline} />
      </Screen>
    );
  return <Loading />;
}

function Editor({ id }: { id: string }) {
  const q = useStocktake(id);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  if (q.data.status === 'saved')
    return <Redirect href={{ pathname: '/KiemKeXong', params: { id } }} />;
  return <CountForm key={q.data.id} st={q.data} />;
}

function CountForm({ st }: { st: Stocktake }) {
  const save = useSaveStocktake();
  const stock = useStock();
  const [form, setForm] = useState<Record<string, CountForm>>(() => countForm(st.lines));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [picking, setPicking] = useState<string | null>(null);
  const sum = countSummary(st.lines, form);
  const set = (m: string, patch: Partial<CountForm>) =>
    setForm((f) => ({ ...f, [m]: { actual: '', reason: null, note: '', ...f[m], ...patch } }));

  const missing = sum.missingReason.length > 0;
  const send = () => {
    if (missing) return;
    const body: StocktakeInput = {
      countedOn: st.countedOn,
      save: true,
      lines: st.lines.map((l) => {
        const f = form[l.materialId];
        const actual = f?.actual.trim() ? normalizeQty(f.actual) : null;
        const d = actual === null ? null : diffOf(l.systemQty, actual);
        return {
          materialId: l.materialId,
          actualQty: actual,
          reason: d !== null && d !== 0n ? (f?.reason ?? null) : null,
          ...(f?.note.trim() ? { note: f.note.trim() } : {}),
        };
      }),
    };
    save.mutate(
      { id: st.id, body },
      {
        onError: (e) => {
          const f = fieldErrors(e);
          setErrors(f);
          setBanner(Object.keys(f).length > 0 ? errorListText(f) : loginErrorText(e));
        },
        onSuccess: (r) => {
          setErrors({});
          setBanner(null);
          if (r.status === 'queued') setNotice(queuedText(r.reason));
          else router.replace({ pathname: '/KiemKeXong', params: { id: st.id } });
        },
      },
    );
  };

  const summary = missing
    ? vi.stocktake.missingReason(sum.missingReason.length)
    : sum.diffs > 0
      ? vi.stocktake.diffs(sum.diffs)
      : vi.stocktake.match;
  const pickingLine = st.lines.find((l) => l.materialId === picking);
  return (
    <Screen
      bar={
        <>
          <AppBar
            title={vi.stocktake.title}
            close
            sub={vi.stocktake.sub(
              stock.data?.warehouseName ?? '',
              dmy(st.countedOn),
              st.createdByName,
            )}
          />
          {st.lines.length > 0 ? (
            <View style={[k.grid, k.headRow]}>
              <Text style={[k.head, k.cName]}>{vi.stocktake.colMaterial.toUpperCase()}</Text>
              <Text style={[k.head, k.cSys]}>{vi.stocktake.colSystem.toUpperCase()}</Text>
              <Text style={[k.head, k.cAct, k.center]}>{vi.stocktake.colActual.toUpperCase()}</Text>
              <Text style={[k.head, k.cDiff, k.right]}>{vi.stocktake.colDiff.toUpperCase()}</Text>
            </View>
          ) : null}
        </>
      }
      footer={
        <View style={k.foot}>
          <Text style={[k.summary, missing && k.summaryBad]}>{summary}</Text>
          <Button
            title={vi.stocktake.save}
            onPress={send}
            loading={save.isPending}
            disabled={missing || st.lines.length === 0}
          />
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {notice ? <Strip text={notice} /> : null}
      {st.lines.length === 0 ? <Empty text={vi.stocktake.empty} /> : null}
      {st.lines.map((l) => {
        const f = form[l.materialId];
        const actual = f?.actual ?? '';
        const d = diffOf(l.systemQty, actual);
        const off = d !== null && d !== 0n;
        const needsReason = off && !f?.reason;
        return (
          <View key={l.materialId} style={[k.row, needsReason && k.rowBad]}>
            <View style={k.grid}>
              <View style={k.cName}>
                <Text style={k.name}>{l.materialName}</Text>
                <Text style={s.muted}>{l.unit}</Text>
              </View>
              <Text style={[k.sys, k.cSys]}>{qty(l.systemQty)}</Text>
              <View style={[k.cAct, k.stepper]}>
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={vi.stocktake.dec(l.materialName)}
                  onPress={() => set(l.materialId, { actual: stepQty(actual, -1) })}
                  style={({ pressed }) => [k.stp, pressed && k.stpPressed]}
                >
                  <Text style={k.stpText}>−</Text>
                </Pressable>
                <TextInput
                  accessibilityLabel={vi.stocktake.actual(l.materialName)}
                  keyboardType="decimal-pad"
                  value={actual}
                  onChangeText={(v) => set(l.materialId, { actual: v })}
                  style={[k.input, errors[`lines.${l.materialId}.actualQty`] ? k.inputBad : null]}
                />
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={vi.stocktake.inc(l.materialName)}
                  onPress={() => set(l.materialId, { actual: stepQty(actual, 1) })}
                  style={({ pressed }) => [k.stp, pressed && k.stpPressed]}
                >
                  <Text style={k.stpText}>+</Text>
                </Pressable>
              </View>
              <Text
                style={[
                  k.diff,
                  k.cDiff,
                  d !== null && d < 0n && k.minus,
                  d !== null && d > 0n && k.plus,
                ]}
              >
                {d === null ? '-' : qty(formatSigned(d))}
              </Text>
            </View>
            {off ? (
              <View style={k.reason}>
                <Text style={k.reasonLabel}>{vi.stocktake.reason} *</Text>
                <Pressable
                  accessibilityRole="button"
                  onPress={() => setPicking(l.materialId)}
                  style={[k.rs, f?.reason ? k.rsOn : k.rsOff]}
                >
                  <Text style={[k.rsText, f?.reason ? k.rsTextOn : k.rsTextOff]}>
                    {f?.reason ? vi.stocktake.reasonLabel[f.reason] : vi.stocktake.reasonPick} ▾
                  </Text>
                </Pressable>
              </View>
            ) : null}
          </View>
        );
      })}
      <ReasonPicker
        visible={pickingLine !== undefined}
        title={pickingLine ? `${vi.stocktake.reason} · ${pickingLine.materialName}` : ''}
        value={pickingLine ? (form[pickingLine.materialId]?.reason ?? null) : null}
        onPick={(r) => {
          if (pickingLine) set(pickingLine.materialId, { reason: r });
          setPicking(null);
        }}
        onClose={() => setPicking(null)}
      />
    </Screen>
  );
}

/** Danh sách lý do lệch (nút "Chọn lý do ▾" của thiết kế KiemKe). */
function ReasonPicker({
  visible,
  title,
  value,
  onPick,
  onClose,
}: {
  visible: boolean;
  title: string;
  value: StocktakeReason | null;
  onPick: (r: StocktakeReason) => void;
  onClose: () => void;
}) {
  return (
    <Modal visible={visible} animationType="slide" onRequestClose={onClose}>
      <SafeAreaView style={k.modal}>
        <AppBar title={title} onBack={onClose} />
        <FlatList
          data={ENUMS.stocktakeReason}
          keyExtractor={(r) => r}
          renderItem={({ item }) => (
            <Pressable
              accessibilityRole="radio"
              accessibilityState={{ selected: item === value }}
              onPress={() => onPick(item)}
              style={({ pressed }) => [k.opt, pressed && k.stpPressed]}
            >
              <Text style={[k.optText, item === value && k.rsTextOn]}>
                {vi.stocktake.reasonLabel[item]}
              </Text>
            </Pressable>
          )}
        />
      </SafeAreaView>
    </Modal>
  );
}

const k = StyleSheet.create({
  foot: { gap: space[2] },
  summary: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  summaryBad: { color: color.danger },
  grid: { flexDirection: 'row', alignItems: 'center', gap: 6 },
  headRow: {
    paddingHorizontal: space[4] + space[3],
    paddingTop: 10,
    paddingBottom: 4,
    backgroundColor: color.background,
  },
  cName: { flex: 1.4, minWidth: 0 },
  cSys: { flex: 0.8 },
  cAct: { flex: 1.8 },
  cDiff: { flex: 0.7 },
  center: { textAlign: 'center' },
  right: { textAlign: 'right' },
  head: {
    fontSize: fontSize.small,
    letterSpacing: 0.9,
    color: color.textMuted,
    fontFamily: fonts.bold,
  },
  row: {
    backgroundColor: color.surface,
    borderWidth: 1,
    borderColor: color.divider,
    borderRadius: radius.lg,
    paddingHorizontal: space[3],
    paddingVertical: 10,
    gap: space[2],
  },
  rowBad: { borderWidth: 2, borderColor: color.danger },
  name: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  sys: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  stepper: { flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: 4 },
  stp: {
    width: size.touchTarget - 4,
    height: size.touchTarget - 4,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.divider,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stpPressed: { backgroundColor: color.primarySoft },
  stpText: { fontSize: 20, color: color.primary, fontFamily: fonts.bold },
  input: {
    flex: 1,
    minWidth: 30,
    minHeight: size.touchTarget,
    textAlign: 'center',
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: fonts.bold,
    padding: 0,
  },
  inputBad: { color: color.danger },
  diff: { textAlign: 'right', fontSize: 15, color: color.textMuted, fontFamily: fonts.bold },
  minus: { color: color.danger },
  plus: { color: color.primary },
  reason: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingTop: space[2],
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  reasonLabel: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  rs: {
    minHeight: size.touchTarget,
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    borderWidth: 1,
    justifyContent: 'center',
  },
  rsOff: { backgroundColor: color.dangerSoft, borderColor: color.dangerBorder },
  rsOn: { backgroundColor: color.primarySoft, borderColor: color.primary },
  rsText: { fontSize: fontSize.small, fontFamily: fonts.bold },
  rsTextOff: { color: color.danger },
  rsTextOn: { color: color.primary },
  modal: { flex: 1, backgroundColor: color.background },
  opt: {
    minHeight: 56,
    justifyContent: 'center',
    paddingHorizontal: space[4],
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
    backgroundColor: color.surface,
  },
  optText: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
});
