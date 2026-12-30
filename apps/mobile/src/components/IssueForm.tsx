import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import type { IssuePurpose, PaymentStatus, PlanKind } from '@htx/api-client';
import { ENUMS, formatArea, isMaterialGroupAllowed, vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import { DashedButton, FieldBox, FormCard, TotalPanel } from './listParts';
import {
  AppBar,
  ErrorBanner,
  GhostButton,
  LinkButton,
  Screen,
  SectionLabel,
  Strip,
  fonts,
} from './ui';
import {
  useCreateIssue,
  usePlanOptions,
  useStaffOptions,
  useStock,
  useStockMaterials,
} from '@/hooks/useInventory';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoIssue } from '@/logic/failedOps';
import {
  checkIssue,
  dropDisallowedMaterials,
  hasNorm,
  issueLines,
  lineAmount,
  money,
  qty,
  stepLines,
  sumAmounts,
  type IssueLineForm,
} from '@/logic/inventory';
import { groupMoneyInput, unitPrice } from '@/logic/money';
import { dmy, seasonName, todayVn } from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { OutboxItem } from '@/lib/outbox';

const newLine = (): IssueLineForm => ({
  key: Crypto.randomUUID(),
  materialId: null,
  qty: '',
  price: '',
});

/**
 * Phiếu xuất vật tư (PhieuXuat), trạng thái lỗi PhieuXuatLoi (FN-19 B2–B4, ngoại lệ): Dùng cho kế hoạch (chọn bước,
 * gợi ý vật tư với số định mức), Bán cho cán bộ HTX (giá bán, Đã thu / Ghi nợ), Khác (lý do, người nhận). Không xuất
 * quá tồn (AC-01); máy chủ kiểm lại trong transaction. Không tự ghi nhật ký (BR-03, G5-07).
 */
export function IssueForm({
  materialId,
  redo,
}: {
  materialId?: string;
  /** Phiếu bị máy chủ từ chối, mở lại với nội dung đã nhập. */
  redo?: OutboxItem | undefined;
}) {
  const before = redoIssue(redo);
  const create = useCreateIssue();
  const stock = useStock();
  const materials = useStockMaterials();
  const plans = usePlanOptions();
  const staff = useStaffOptions();
  const [id] = useState(() => before?.id ?? Crypto.randomUUID());
  const [date, setDate] = useState(before?.issuedOn ?? todayVn());
  const [pickDate, setPickDate] = useState(false);
  const [purpose, setPurpose] = useState<IssuePurpose | null>(before?.purpose ?? 'plan');
  const [planId, setPlanId] = useState<string | null>(before?.planId ?? null);
  const [stepId, setStepId] = useState<string | null>(before?.stepId ?? null);
  const [staffId, setStaffId] = useState<string | null>(before?.staffId ?? null);
  const [reason, setReason] = useState(before?.reason ?? '');
  const [payment, setPayment] = useState<PaymentStatus | null>(before?.payment ?? null);
  const [note, setNote] = useState(before?.note ?? '');
  const [lines, setLines] = useState<IssueLineForm[]>(() =>
    before
      ? before.lines.map((l) => ({
          ...newLine(),
          materialId: l.materialId,
          qty: l.qty,
          price: l.unitPrice ? groupMoneyInput(l.unitPrice) : '',
        }))
      : [{ ...newLine(), materialId: materialId ?? null }],
  );
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  const [queued, setQueued] = useState<QueuedReason | null>(null);

  const items = stock.data?.items ?? [];
  const plan = plans.data?.find((p) => p.id === planId);
  const step = plan?.steps.find((x) => x.id === stepId);
  // Xuất cho kế hoạch: vật tư theo loại kế hoạch (Thức ăn, Vắc-xin/Thuốc chỉ cho vật nuôi).
  const choices =
    purpose === 'plan' && plan
      ? items.filter((x) => isMaterialGroupAllowed(plan.kind, x.group))
      : items;
  const setLine = (key: string, patch: Partial<IssueLineForm>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  // Đổi kế hoạch (hoặc quay lại xuất cho kế hoạch): bỏ vật tư không dùng được cho loại kế hoạch và báo theo dòng.
  const revalidateLines = (base: readonly IssueLineForm[], kind: PlanKind) => {
    const r = dropDisallowedMaterials(base, kind, items);
    setLines(r.lines);
    setErrors(r.errors);
  };

  const save = () => {
    const v = { purpose, planId, stepId, staffId, reason, payment, planKind: plan?.kind ?? null };
    const e = checkIssue(v, lines, items);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !purpose) return;
    const body = {
      id,
      issuedOn: date,
      purpose,
      lines: issueLines(purpose, lines),
      ...(staffId ? { staffId } : {}),
      ...(purpose === 'plan' && planId ? { planId, ...(stepId ? { stepId } : {}) } : {}),
      ...(purpose === 'sale' && payment ? { payment } : {}),
      ...(reason.trim() ? { reason: reason.trim() } : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
    };
    create.mutate(
      { body, replaces: redo?.id },
      {
        onError: (err) => {
          const f = fieldErrors(err);
          setErrors(f);
          setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(err));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.replace({ pathname: '/PhieuXuatXong', params: { id } });
        },
      },
    );
  };

  const total = sumAmounts(lines.map((l) => ({ qty: l.qty, price: l.price })));
  return (
    <Screen
      bar={
        <AppBar
          title={vi.issue.title}
          sub={vi.issue.sub(stock.data?.warehouseName ?? '', dmy(date))}
        />
      }
      footer={
        <View style={is.foot}>
          <View style={is.cancel}>
            <GhostButton title={vi.common.cancel} onPress={() => router.back()} />
          </View>
          <View style={is.grow}>
            <Button
              title={vi.issue.save}
              onPress={save}
              loading={create.isPending}
              disabled={queued !== null}
            />
          </View>
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {banner ? null : <Strip text={vi.issue.hint} />}
      <FormCard>
        <View style={is.field}>
          <Text style={is.label}>
            {vi.issue.purpose}
            <Text style={is.star}> *</Text>
          </Text>
          <Chips<IssuePurpose>
            options={ENUMS.issuePurpose.map((v) => ({
              value: v,
              label: vi.issue.purposeLabel[v],
            }))}
            value={purpose}
            onChange={(v) => {
              setPurpose(v);
              setErrors({});
              if (v === 'plan' && plan) revalidateLines(lines, plan.kind);
            }}
          />
        </View>
        {purpose === 'plan' ? (
          <>
            <SelectField
              label={vi.issue.planStep}
              required
              searchable
              value={planId && stepId ? `${planId}/${stepId}` : null}
              options={(plans.data ?? []).flatMap((p) =>
                p.steps.map((x) => ({
                  value: `${p.id}/${x.id}`,
                  label: vi.issue.planStepOption(
                    `${p.cropName} ${p.varietyName}`,
                    seasonName(p.seasonKind, p.seasonYear),
                    x.position,
                    x.name,
                  ),
                })),
              )}
              onChange={(v) => {
                const [pid = null, sid = null] = v.split('/');
                setPlanId(pid);
                setStepId(sid);
                const next = plans.data?.find((p) => p.id === pid);
                const st = next?.steps.find((x) => x.id === sid);
                const base =
                  st && st.materials.length > 0
                    ? stepLines(st, () => Crypto.randomUUID(), next)
                    : lines;
                if (next) revalidateLines(base, next.kind);
                else setLines(base);
              }}
              error={errors.planId ?? errors.stepId}
            />
            {plans.isError ? <Text style={s.muted}>{vi.offline.listMissing}</Text> : null}
          </>
        ) : null}
        <SelectField
          label={purpose === 'sale' ? vi.issue.staffBuyer : vi.issue.receiver}
          required
          value={staffId}
          options={(staff.data ?? []).map((p) => ({
            value: p.id,
            label: [p.code, p.fullName, p.hamlet].filter(Boolean).join(' · '),
          }))}
          onChange={setStaffId}
          error={errors.staffId}
        />
        {staff.isError ? <Text style={s.muted}>{vi.offline.listMissing}</Text> : null}
        {purpose === 'other' ? (
          <TextField
            label={vi.issue.reason}
            required
            value={reason}
            onChangeText={setReason}
            error={errors.reason}
          />
        ) : null}
        {purpose === 'sale' ? (
          <View style={is.field}>
            <Text style={is.label}>
              {vi.issue.payment}
              <Text style={is.star}> *</Text>
            </Text>
            <Chips<PaymentStatus>
              options={ENUMS.paymentStatus.map((v) => ({
                value: v,
                label: vi.issue.paymentLabel[v],
              }))}
              value={payment}
              onChange={setPayment}
            />
            {errors.payment ? <Text style={is.err}>{errors.payment}</Text> : null}
          </View>
        ) : null}
        <FieldBox label={vi.issue.date} value={dmy(date)} onPress={() => setPickDate(true)} />
      </FormCard>
      <SectionLabel text={vi.issue.lines} />
      {errors.lines ? <ErrorBanner title={vi.issue.lines} text={errors.lines} /> : null}
      {lines.map((l, i) => {
        const p = `lines.${i}.`;
        const it = items.find((x) => x.materialId === l.materialId);
        const norm = step?.materials.find((m) => m.materialId === l.materialId);
        const ref = materials.data?.find((m) => m.id === l.materialId)?.referencePrice;
        return (
          <FormCard key={l.key}>
            <SelectField
              label={vi.issue.material}
              required
              value={l.materialId}
              options={choices.map((x) => ({
                value: x.materialId,
                label: vi.issue.materialLeft(x.name, qty(x.qty), x.unit),
              }))}
              onChange={(v) => setLine(l.key, { materialId: v })}
              error={errors[`${p}materialId`]}
            />
            <TextField
              label={vi.issue.qty}
              required
              keyboardType="decimal-pad"
              value={l.qty}
              onChangeText={(v) => setLine(l.key, { qty: v })}
              hint={
                norm && plan && hasNorm(plan)
                  ? vi.issue.norm(
                      qty(norm.qtyPerHa),
                      norm.unit,
                      formatArea(plan.areaHa),
                      qty(norm.norm),
                    )
                  : undefined
              }
              error={errors[`${p}qty`]}
              right={<Text style={s.muted}>{it?.unit ?? ''}</Text>}
            />
            {purpose === 'sale' ? (
              <>
                <TextField
                  label={vi.issue.price}
                  required
                  keyboardType="number-pad"
                  value={l.price}
                  onChangeText={(v) => setLine(l.key, { price: groupMoneyInput(v) })}
                  hint={ref ? vi.issue.priceRef(unitPrice(ref, it?.unit ?? '')) : undefined}
                  error={errors[`${p}unitPrice`]}
                />
                <View style={is.amountRow}>
                  <Text style={s.muted}>{vi.issue.amount}</Text>
                  <Text style={is.amount}>{money(lineAmount(l.qty, l.price))}</Text>
                </View>
              </>
            ) : null}
            {lines.length > 1 ? (
              <LinkButton
                danger
                title={vi.issue.removeLine}
                onPress={() => setLines((ls) => ls.filter((x) => x.key !== l.key))}
              />
            ) : null}
          </FormCard>
        );
      })}
      <DashedButton title={vi.issue.addLine} onPress={() => setLines((ls) => [...ls, newLine()])} />
      <TextField
        label={vi.issue.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
      {purpose === 'sale' ? <TotalPanel label={vi.issue.total} value={money(total)} /> : null}
      <DateModal
        visible={pickDate}
        title={vi.issue.date}
        value={date}
        onClose={() => setPickDate(false)}
        onPick={setDate}
      />
    </Screen>
  );
}

const is = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[2] },
  cancel: { width: 96 },
  grow: { flex: 1 },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  err: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  amountRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  amount: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
});
