import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { PaymentStatus, ServiceInput, ServiceKind, ServiceTicket } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { CancelModal } from './CancelModal';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import { AppBar, Card, ErrorBanner, LinkButton, Screen, SectionLabel, Strip } from './ui';
import { useHome } from '@/hooks/usePlatform';
import {
  useCancelService,
  useCreateService,
  useServiceOptions,
  useUpdateService,
} from '@/hooks/useSales';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { money, qty } from '@/logic/inventory';
import { dmy, normalizeQty, todayVn } from '@/logic/production';
import {
  checkService,
  isMachineKind,
  serviceAmount,
  serviceLocked,
  type ServiceForm as Form,
} from '@/logic/sales';

type Source = 'own' | 'rented';

const fromTicket = (t: ServiceTicket): Form => ({
  kind: t.kind,
  customName: t.customName ?? '',
  staffId: t.staffId ?? null,
  teamId: t.teamId ?? null,
  workOn: t.workOn,
  machineTypeId: t.machineTypeId ?? null,
  machineSource: t.machineSource === 'own' || t.machineSource === 'rented' ? t.machineSource : null,
  materialId: t.materialId ?? null,
  qty: t.qty ?? '',
  workDays: t.workDays ?? '',
  unitPrice: t.unitPrice,
  payment: t.payment,
});

const empty = (): Form => ({
  kind: null,
  customName: '',
  staffId: null,
  teamId: null,
  workOn: todayVn(),
  machineTypeId: null,
  machineSource: null,
  materialId: null,
  qty: '',
  workDays: '',
  unitPrice: '',
  payment: null,
});

/**
 * PhieuDichVu (tạo) và SuaDichVu (sửa), trạng thái lỗi DichVuLoi (FN-20 B2, ngoại lệ). Thêm loại máy, nguồn máy cho
 * dịch vụ thuê máy (G6-01); người nhận là Cán bộ HTX hoặc tổ (G6-03); bán vật tư trừ kho, không quá tồn (G6-05).
 */
export function ServiceForm({ ticket }: { ticket?: ServiceTicket }) {
  const home = useHome();
  const opts = useServiceOptions();
  const create = useCreateService();
  const update = useUpdateService();
  const cancel = useCancelService();
  const [id] = useState(() => ticket?.id ?? Crypto.randomUUID());
  const [f, setF] = useState<Form>(() => (ticket ? fromTicket(ticket) : empty()));
  const [note, setNote] = useState(ticket?.note ?? '');
  const [pickDate, setPickDate] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const [asking, setAsking] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);
  const set = (patch: Partial<Form>) => setF((v) => ({ ...v, ...patch }));

  const stock = opts.data?.materials ?? [];
  const locked = ticket ? serviceLocked(ticket) : false;
  const machine = isMachineKind(f.kind);
  const amountQty = f.kind === 'material' ? f.qty : f.workDays;
  const amount = serviceAmount(f.kind, amountQty, f.unitPrice);
  const unit = stock.find((m) => m.materialId === f.materialId)?.unit ?? '';

  const recipients = [
    ...(opts.data?.staff ?? []).map((p) => ({
      value: `s:${p.id}`,
      label: [p.code, p.fullName, p.hamlet].filter(Boolean).join(' · '),
    })),
    ...(f.kind === 'material'
      ? []
      : (opts.data?.teams ?? []).map((t) => ({
          value: `t:${t.id}`,
          label: `${vi.service.recipientTeam}: ${t.name} · ${t.memberCount}`,
        }))),
  ];
  const recipient = f.staffId ? `s:${f.staffId}` : f.teamId ? `t:${f.teamId}` : null;

  const save = () => {
    const e = checkService(f, stock);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !f.kind || !f.workOn || !f.payment) return;
    const body: ServiceInput = {
      id,
      kind: f.kind,
      workOn: f.workOn,
      unitPrice: f.unitPrice.replace(/[.\s]/g, ''),
      payment: f.payment,
      ...(f.kind === 'custom' ? { customName: f.customName.trim() } : {}),
      ...(f.staffId ? { staffId: f.staffId } : f.teamId ? { teamId: f.teamId } : {}),
      ...(f.kind === 'material'
        ? { ...(f.materialId ? { materialId: f.materialId } : {}), qty: normalizeQty(f.qty) }
        : {
            workDays: normalizeQty(f.workDays),
            ...(f.machineTypeId ? { machineTypeId: f.machineTypeId } : {}),
            ...(f.machineSource ? { machineSource: f.machineSource } : {}),
          }),
      ...(note.trim() ? { note: note.trim() } : {}),
    };
    (ticket ? update : create).mutate(body, {
      onError: (err) => {
        const fe = fieldErrors(err);
        setErrors(fe);
        setBanner(
          errorCount(fe) > 0 ? vi.form.errorCountSave(errorCount(fe)) : loginErrorText(err),
        );
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(true);
        else router.replace({ pathname: '/DichVuXong', params: { id } });
      },
    });
  };

  return (
    <Screen
      bar={
        <AppBar
          title={ticket ? vi.service.editTitle(ticket.code) : vi.service.newTitle}
          sub={
            ticket
              ? vi.service.editSub(vi.service.kind[ticket.kind], home.data?.htxName ?? '')
              : dmy(todayVn())
          }
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>{vi.service.amount}</Text>
            <Text style={s.strong}>{money(amount)}</Text>
          </View>
          <Button
            title={vi.service.save}
            onPress={save}
            loading={create.isPending || update.isPending}
            disabled={queued || locked}
          />
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {ticket ? (
        <Strip
          text={
            ticket.cancelled
              ? vi.service.cancelledNote(ticket.cancelReason ?? '')
              : vi.service.created(dmy(ticket.createdAt.slice(0, 10)), BigInt(ticket.paid) > 0n)
          }
        />
      ) : null}
      {locked && !ticket?.cancelled ? <Strip text={vi.service.paidLocked} /> : null}
      <SectionLabel text={vi.service.kindLabel} />
      <Chips<ServiceKind>
        options={ENUMS.serviceKind.map((k) => ({
          value: k,
          label: k === 'custom' ? vi.service.addKind : vi.service.kind[k],
        }))}
        value={f.kind}
        onChange={(k) => {
          set({ kind: k, ...(k === 'material' ? { teamId: null } : {}) });
          setErrors({});
        }}
      />
      {errors.kind ? <ErrorBanner title={vi.service.kindLabel} text={errors.kind} /> : null}
      {f.kind === 'custom' ? (
        <TextField
          label={vi.service.customName}
          required
          value={f.customName}
          onChangeText={(v) => set({ customName: v })}
          error={errors.customName}
        />
      ) : null}
      <SelectField
        label={vi.service.recipient}
        required
        value={recipient}
        options={recipients}
        onChange={(v) =>
          v.startsWith('s:')
            ? set({ staffId: v.slice(2), teamId: null })
            : set({ teamId: v.slice(2), staffId: null, payment: 'paid' })
        }
        error={errors.staffId ?? errors.teamId}
      />
      <SectionLabel text={vi.service.workOn} />
      <Pressable
        accessibilityRole="button"
        onPress={() => setPickDate(true)}
        style={[s.item, errors.workOn ? { borderWidth: 1 } : null]}
      >
        <Text style={s.strong}>{f.workOn ? dmy(f.workOn) : vi.admin.choose}</Text>
      </Pressable>
      {errors.workOn ? <ErrorBanner title={vi.service.workOn} text={errors.workOn} /> : null}
      {f.kind === 'material' ? (
        <>
          <SelectField
            label={vi.service.material(null)}
            required
            value={f.materialId}
            options={stock.map((m) => ({
              value: m.materialId,
              label: vi.service.materialLeft(m.name, qty(m.qty), m.unit),
            }))}
            onChange={(v) => set({ materialId: v })}
            error={errors.materialId}
          />
          <TextField
            label={vi.service.qty}
            required
            keyboardType="decimal-pad"
            value={f.qty}
            onChangeText={(v) => set({ qty: v })}
            error={errors.qty}
            right={<Text style={s.muted}>{unit}</Text>}
          />
        </>
      ) : null}
      {machine ? (
        <>
          <SelectField
            label={vi.service.machineType}
            required
            value={f.machineTypeId}
            options={(opts.data?.machineTypes ?? []).map((m) => ({ value: m.id, label: m.name }))}
            onChange={(v) => set({ machineTypeId: v })}
            error={errors.machineTypeId}
          />
          <SectionLabel text={vi.service.machineSource} />
          <Chips<Source>
            options={[
              { value: 'own', label: vi.service.source.own },
              { value: 'rented', label: vi.service.source.rented },
            ]}
            value={f.machineSource}
            onChange={(v) => set({ machineSource: v })}
          />
          {errors.machineSource ? (
            <ErrorBanner title={vi.service.machineSource} text={errors.machineSource} />
          ) : null}
          <TextField
            label={vi.service.workDays}
            required
            keyboardType="decimal-pad"
            value={f.workDays}
            onChangeText={(v) => set({ workDays: v })}
            error={errors.workDays}
            right={<Text style={s.muted}>{vi.service.dayUnit}</Text>}
          />
        </>
      ) : null}
      <TextField
        label={f.kind === 'material' ? vi.service.unitPrice : vi.service.dayPrice}
        required
        keyboardType="number-pad"
        value={f.unitPrice}
        onChangeText={(v) => set({ unitPrice: v })}
        hint={vi.service.priceHint}
        error={errors.unitPrice}
      />
      <SectionLabel text={vi.service.payment} />
      <Chips<PaymentStatus>
        options={ENUMS.paymentStatus
          .filter((p) => !f.teamId || p === 'paid')
          .map((p) => ({ value: p, label: vi.issue.paymentLabel[p] }))}
        value={f.payment}
        onChange={(v) => set({ payment: v })}
      />
      {errors.payment ? <ErrorBanner title={vi.service.payment} text={errors.payment} /> : null}
      <TextField
        label={vi.service.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
      {ticket && !ticket.cancelled ? (
        <Card style={{ gap: space[1] }}>
          <LinkButton danger title={vi.service.cancel} onPress={() => setAsking(true)} />
          <Text style={s.muted}>{vi.service.cancelNote}</Text>
        </Card>
      ) : null}
      <DateModal
        visible={pickDate}
        title={vi.service.workOn}
        value={f.workOn ?? todayVn()}
        onClose={() => setPickDate(false)}
        onPick={(d) => set({ workOn: d })}
      />
      {asking && ticket ? (
        <CancelModal
          title={vi.service.cancelTitle}
          note={vi.service.cancelNote}
          label={vi.service.cancelReason}
          pending={cancel.isPending}
          error={cancelError}
          onClose={() => setAsking(false)}
          onCancel={(reason) =>
            cancel.mutate(
              { id: ticket.id, body: { reason } },
              {
                onError: (e) => setCancelError(loginErrorText(e)),
                onSuccess: () => {
                  setAsking(false);
                  router.replace('/DSDichVu');
                },
              },
            )
          }
        />
      ) : null}
    </Screen>
  );
}
