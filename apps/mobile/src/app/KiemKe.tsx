import * as Crypto from 'expo-crypto';
import { Redirect, router, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { Text, TextInput, View } from 'react-native';
import type { Stocktake, StocktakeInput, StocktakeReason } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Chips, s } from '@/components/production';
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
} from '@/components/ui';
import { useOpenStocktake, useSaveStocktake, useStock, useStocktake } from '@/hooks/useInventory';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  countForm,
  countSummary,
  diffOf,
  formatSigned,
  qty,
  type CountForm,
} from '@/logic/inventory';
import { dmy, normalizeQty, todayVn } from '@/logic/production';

/**
 * Kiểm kê vật tư (FN-17 B2–B4): phiếu gồm mọi vật tư đã từng có trong kho (G5-14); lệch = thực tế − hệ thống; dòng
 * lệch phải chọn lý do (AC-02); "Lưu tạm" giữ nháp, "Lưu số kiểm kê" tạo điều chỉnh tồn (AC-01). Chỉ một phiếu nháp.
 */
export default function KiemKe() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  const stock = useStock();
  if (id) return <Editor id={id} />;
  if (stock.isPending) return <Loading />;
  if (stock.isError) return <LoadError onRetry={() => void stock.refetch()} />;
  const draft = stock.data.draftStocktakeId;
  if (draft) return <Redirect href={{ pathname: '/KiemKe', params: { id: draft } }} />;
  return <Opener />;
}

/** Mở phiếu nháp mới (máy chủ trả phiếu nháp đang có nếu người khác vừa mở). */
function Opener() {
  const open = useOpenStocktake();
  const { mutate } = open;
  const [queued, setQueued] = useState(false);
  useEffect(() => {
    mutate(
      { id: Crypto.randomUUID(), countedOn: todayVn() },
      {
        onSuccess: (r) => {
          if (r.status === 'sent')
            router.replace({ pathname: '/KiemKe', params: { id: r.data.id } });
          else setQueued(true);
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
      <Screen bar={<AppBar title={vi.stocktake.title} />}>
        <Strip text={vi.form.offline} />
      </Screen>
    );
  return <Loading />;
}

function Editor({ id }: { id: string }) {
  const q = useStocktake(id);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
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
  const sum = countSummary(st.lines, form);
  const set = (m: string, patch: Partial<CountForm>) =>
    setForm((f) => ({ ...f, [m]: { actual: '', reason: null, note: '', ...f[m], ...patch } }));

  const send = (final: boolean) => {
    if (final && sum.missingReason.length > 0) {
      const e: Record<string, string> = {};
      for (const m of sum.missingReason) e[`lines.${m}.reason`] = vi.common.required;
      setErrors(e);
      setBanner(vi.stocktake.missingReason(sum.missingReason.length));
      return;
    }
    const body: StocktakeInput = {
      countedOn: st.countedOn,
      save: final,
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
          setBanner(
            f.lines ??
              (Object.keys(f).length > 0
                ? vi.form.errorCountSave(Object.keys(f).length)
                : loginErrorText(e)),
          );
        },
        onSuccess: (r) => {
          setErrors({});
          setBanner(null);
          if (r.status === 'queued') setNotice(vi.form.queued);
          else if (final) router.replace({ pathname: '/KiemKeXong', params: { id: st.id } });
          else setNotice(vi.stocktake.savedDraft);
        },
      },
    );
  };

  const summary =
    sum.missingReason.length > 0
      ? vi.stocktake.missingReason(sum.missingReason.length)
      : sum.diffs > 0
        ? vi.stocktake.diffs(sum.diffs)
        : vi.stocktake.match;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.stocktake.title}
          sub={vi.stocktake.sub(
            stock.data?.warehouseName ?? '',
            dmy(st.countedOn),
            st.createdByName,
          )}
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          <Text style={[s.muted, sum.missingReason.length > 0 && { color: color.danger }]}>
            {summary}
          </Text>
          <Button title={vi.stocktake.save} onPress={() => send(true)} loading={save.isPending} />
          <GhostButton title={vi.stocktake.saveDraft} onPress={() => send(false)} />
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {notice ? <Strip text={notice} /> : null}
      <Text style={s.muted}>{vi.stocktake.notCounted}</Text>
      {st.lines.length === 0 ? <Empty text={vi.stocktake.empty} /> : null}
      {st.lines.map((l) => {
        const f = form[l.materialId];
        const d = f ? diffOf(l.systemQty, f.actual) : null;
        const reasonErr = errors[`lines.${l.materialId}.reason`];
        return (
          <Card key={l.materialId} style={{ gap: space[2] }}>
            <Text style={s.checkLabel}>{l.materialName}</Text>
            <View style={[s.row, { gap: space[3], alignItems: 'center' }]}>
              <View style={{ flex: 1 }}>
                <Text style={s.muted}>{vi.stocktake.colSystem}</Text>
                <Text style={s.strong}>{`${qty(l.systemQty)} ${l.unit}`}</Text>
              </View>
              <View style={{ flex: 1 }}>
                <Text style={s.muted}>{vi.stocktake.colActual}</Text>
                <TextInput
                  accessibilityLabel={vi.stocktake.actual(l.materialName)}
                  keyboardType="decimal-pad"
                  value={f?.actual ?? ''}
                  onChangeText={(v) => set(l.materialId, { actual: v })}
                  style={[
                    s.item,
                    { paddingVertical: space[2] },
                    errors[`lines.${l.materialId}.actualQty`]
                      ? { borderColor: color.danger }
                      : null,
                  ]}
                />
              </View>
              <View style={{ flex: 1 }}>
                <Text style={s.muted}>{vi.stocktake.colDiff}</Text>
                <Text style={[s.strong, d !== null && d !== 0n && { color: color.danger }]}>
                  {d === null ? '-' : qty(formatSigned(d))}
                </Text>
              </View>
            </View>
            {d !== null && d !== 0n ? (
              <>
                <Text style={[s.muted, reasonErr ? { color: color.danger } : null]}>
                  {vi.stocktake.reason} *
                </Text>
                <Chips<StocktakeReason>
                  options={ENUMS.stocktakeReason.map((r) => ({
                    value: r,
                    label: vi.stocktake.reasonLabel[r],
                  }))}
                  value={f?.reason ?? null}
                  onChange={(r) => set(l.materialId, { reason: r })}
                />
                <TextField
                  label={vi.stocktake.note}
                  value={f?.note ?? ''}
                  onChangeText={(v) => set(l.materialId, { note: v })}
                />
              </>
            ) : null}
          </Card>
        );
      })}
    </Screen>
  );
}
