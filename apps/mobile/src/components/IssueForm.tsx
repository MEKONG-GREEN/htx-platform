import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { IssuePurpose, PaymentStatus } from '@htx/api-client';
import { ENUMS, formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  LinkButton,
  Screen,
  SectionLabel,
  Strip,
} from './ui';
import {
  useCreateIssue,
  usePlanOptions,
  useStaffOptions,
  useStock,
  useStockMaterials,
} from '@/hooks/useInventory';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  checkIssue,
  issueLines,
  lineAmount,
  money,
  qty,
  stepLines,
  sumAmounts,
  type IssueLineForm,
} from '@/logic/inventory';
import { dm, dmy, seasonName, todayVn } from '@/logic/production';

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
export function IssueForm({ materialId }: { materialId?: string }) {
  const create = useCreateIssue();
  const stock = useStock();
  const materials = useStockMaterials();
  const plans = usePlanOptions();
  const staff = useStaffOptions();
  const [id] = useState(() => Crypto.randomUUID());
  const [date, setDate] = useState(todayVn());
  const [pickDate, setPickDate] = useState(false);
  const [purpose, setPurpose] = useState<IssuePurpose | null>('plan');
  const [planId, setPlanId] = useState<string | null>(null);
  const [stepId, setStepId] = useState<string | null>(null);
  const [staffId, setStaffId] = useState<string | null>(null);
  const [reason, setReason] = useState('');
  const [payment, setPayment] = useState<PaymentStatus | null>(null);
  const [note, setNote] = useState('');
  const [lines, setLines] = useState<IssueLineForm[]>(() => [
    { ...newLine(), materialId: materialId ?? null },
  ]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);

  const items = stock.data?.items ?? [];
  const plan = plans.data?.find((p) => p.id === planId);
  const step = plan?.steps.find((x) => x.id === stepId);
  const setLine = (key: string, patch: Partial<IssueLineForm>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)));

  const save = () => {
    const v = { purpose, planId, stepId, staffId, reason, payment };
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
    create.mutate(body, {
      onError: (err) => {
        const f = fieldErrors(err);
        setErrors(f);
        setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(err));
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(true);
        else router.replace({ pathname: '/PhieuXuatXong', params: { id } });
      },
    });
  };

  const total = sumAmounts(lines.map((l) => ({ qty: l.qty, price: l.price })));
  return (
    <Screen
      bar={<AppBar title={vi.issue.title} sub={stock.data?.warehouseName} />}
      footer={
        <View style={{ gap: space[2] }}>
          {purpose === 'sale' ? (
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={s.muted}>{vi.issue.total}</Text>
              <Text style={s.strong}>{money(total)}</Text>
            </View>
          ) : null}
          <Button
            title={vi.issue.save}
            onPress={save}
            loading={create.isPending}
            disabled={queued}
          />
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      <Strip text={vi.issue.hint} />
      <SectionLabel text={vi.issue.date} />
      <Pressable accessibilityRole="button" onPress={() => setPickDate(true)} style={s.item}>
        <Text style={s.strong}>{dmy(date)}</Text>
      </Pressable>
      <SectionLabel text={vi.issue.purpose} />
      <Chips<IssuePurpose>
        options={ENUMS.issuePurpose.map((v) => ({ value: v, label: vi.issue.purposeLabel[v] }))}
        value={purpose}
        onChange={(v) => {
          setPurpose(v);
          setErrors({});
        }}
      />
      {purpose === 'plan' ? (
        <>
          <SelectField
            label={vi.issue.plan}
            required
            value={planId}
            options={(plans.data ?? []).map((p) => ({
              value: p.id,
              label: `${p.cropName} ${p.varietyName} · ${seasonName(p.seasonKind, p.seasonYear)} · ${formatArea(p.areaHa)}`,
            }))}
            onChange={(v) => {
              setPlanId(v);
              setStepId(null);
            }}
            error={errors.planId}
          />
          <SelectField
            label={vi.issue.step}
            required
            disabled={!plan}
            value={stepId}
            options={(plan?.steps ?? []).map((x) => ({
              value: x.id,
              label: vi.issue.stepDate(`${x.position}. ${x.name}`, dm(x.dueOn)),
            }))}
            onChange={(v) => {
              setStepId(v);
              const st = plan?.steps.find((x) => x.id === v);
              if (st && st.materials.length > 0) setLines(stepLines(st, () => Crypto.randomUUID()));
            }}
            error={errors.stepId}
          />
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
        <>
          <SectionLabel text={vi.issue.payment} />
          <Chips<PaymentStatus>
            options={ENUMS.paymentStatus.map((v) => ({
              value: v,
              label: vi.issue.paymentLabel[v],
            }))}
            value={payment}
            onChange={setPayment}
          />
          {errors.payment ? <ErrorBanner title={vi.issue.payment} text={errors.payment} /> : null}
        </>
      ) : null}
      <SectionLabel text={vi.issue.lines} />
      {errors.lines ? <ErrorBanner title={vi.issue.lines} text={errors.lines} /> : null}
      {lines.map((l, i) => {
        const p = `lines.${i}.`;
        const it = items.find((x) => x.materialId === l.materialId);
        const norm = step?.materials.find((m) => m.materialId === l.materialId);
        const ref = materials.data?.find((m) => m.id === l.materialId)?.referencePrice;
        return (
          <Card key={l.key} style={{ gap: space[2] }}>
            <SelectField
              label={vi.issue.material}
              required
              value={l.materialId}
              options={items.map((x) => ({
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
                norm && plan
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
                  onChangeText={(v) => setLine(l.key, { price: v })}
                  hint={ref ? vi.issue.priceRef(money(ref)) : undefined}
                  error={errors[`${p}unitPrice`]}
                />
                <View style={[s.row, { justifyContent: 'space-between' }]}>
                  <Text style={s.muted}>{vi.issue.amount}</Text>
                  <Text style={s.strong}>{money(lineAmount(l.qty, l.price))}</Text>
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
          </Card>
        );
      })}
      <GhostButton title={vi.issue.addLine} onPress={() => setLines((ls) => [...ls, newLine()])} />
      <TextField
        label={vi.issue.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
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
