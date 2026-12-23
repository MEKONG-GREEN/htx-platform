import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Modal, StyleSheet, Text, View } from 'react-native';
import type { Contract, ContractInput, Partner } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { CancelModal } from './CancelModal';
import { ContractPayments } from './ContractPayments';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { CancelSaveFooter, DangerZone, MutedNote, FieldBox, Unit } from './listParts';
import { RangeCalendar } from './production';
import { AppBar, Card, ErrorBanner, GhostButton, Screen, Strip, fonts } from './ui';
import { useHome } from '@/hooks/usePlatform';
import {
  useCancelContract,
  useCompleteContract,
  useCreateContract,
  usePartners,
  useProductOptions,
  useResendContract,
  useUpdateContract,
} from '@/hooks/useSales';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { qty } from '@/logic/inventory';
import { groupMoneyInput, money, moneyValue } from '@/logic/money';
import { dmy, isManager, normalizeQty, seasonName } from '@/logic/production';
import { canRecordPayment } from '@/logic/report';
import {
  checkContract,
  contractAmount,
  productKey,
  type ContractForm as Form,
} from '@/logic/sales';
import { queuedText, type QueuedReason } from '@/logic/outbox';

interface Extra {
  buyerPartnerId: string | null;
  buyerContact: string;
  distributorName: string;
  distributorPartnerId: string | null;
}

const fromContract = (c: Contract): Form & Extra => ({
  buyerName: c.buyerName,
  buyerEmail: c.buyerEmail,
  buyerContact: c.buyerContact ?? '',
  buyerPartnerId: c.buyerPartnerId ?? null,
  distributorName: c.distributorName ?? '',
  distributorPartnerId: c.distributorPartnerId ?? null,
  product: `${c.planId}:${c.product}`,
  qty: c.qty,
  price: groupMoneyInput(c.price),
  deliverFrom: c.deliverFrom,
  deliverTo: c.deliverTo,
});

const empty = (): Form & Extra => ({
  buyerName: '',
  buyerEmail: '',
  buyerContact: '',
  buyerPartnerId: null,
  distributorName: '',
  distributorPartnerId: null,
  product: null,
  qty: '',
  price: '',
  deliverFrom: null,
  deliverTo: null,
});

/**
 * TaoDonBan / SuaDonBan, trạng thái lỗi DonBanLoi (FN-21 B2–B3, AC-01, AC-03). Đơn vị mua, phân phối gõ tự do, chọn
 * nhanh từ danh bạ (BR-05); thêm Người liên hệ và Email bên mua (G6-08). Sửa hợp đồng Đã ký thì về Chờ ký, gửi lại
 * link. "Đã giao đủ" chỉ Quản lý HTX, khi Đã ký (G6-07). Hủy hợp đồng Đã ký cần bên mua xác nhận (G6-09).
 */
export function ContractForm({ contract }: { contract?: Contract }) {
  const home = useHome();
  const products = useProductOptions(contract?.id);
  const buyers = usePartners('buyer');
  const distributors = usePartners('distributor');
  const create = useCreateContract();
  const update = useUpdateContract();
  const cancel = useCancelContract();
  const complete = useCompleteContract();
  const resend = useResendContract();
  const [id] = useState(() => contract?.id ?? Crypto.randomUUID());
  const [f, setF] = useState(() => (contract ? fromContract(contract) : empty()));
  const [pickDates, setPickDates] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const [asking, setAsking] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);
  const set = (patch: Partial<Form & Extra>) => setF((v) => ({ ...v, ...patch }));

  const options = products.data ?? [];
  const opt = options.find((o) => productKey(o) === f.product);
  const manager = isManager(home.data);
  const closed = contract?.status === 'cancelled' || contract?.status === 'completed';

  const pickPartner = (kind: 'buyer' | 'distributor', p: Partner) =>
    kind === 'buyer'
      ? set({
          buyerPartnerId: p.id,
          buyerName: p.name,
          ...(p.email ? { buyerEmail: p.email } : {}),
        })
      : set({ distributorPartnerId: p.id, distributorName: p.name });

  const save = () => {
    const e = checkContract(f, options);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !opt || !f.deliverFrom || !f.deliverTo) return;
    const body: ContractInput = {
      id,
      buyerName: f.buyerName.trim(),
      buyerEmail: f.buyerEmail.trim(),
      planId: opt.planId,
      product: opt.product,
      qty: normalizeQty(f.qty),
      price: moneyValue(f.price),
      deliverFrom: f.deliverFrom,
      deliverTo: f.deliverTo,
      ...(f.buyerPartnerId ? { buyerPartnerId: f.buyerPartnerId } : {}),
      ...(f.buyerContact.trim() ? { buyerContact: f.buyerContact.trim() } : {}),
      ...(f.distributorName.trim() ? { distributorName: f.distributorName.trim() } : {}),
      ...(f.distributorPartnerId ? { distributorPartnerId: f.distributorPartnerId } : {}),
    };
    (contract ? update : create).mutate(body, {
      onError: (err) => {
        const fe = fieldErrors(err);
        setErrors(fe);
        setBanner(errorCount(fe) > 0 ? errorListText(fe) : loginErrorText(err));
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(r.reason);
        else
          router.replace({
            pathname: '/DonBanXong',
            params: { id, ...(contract ? { edit: '1' } : {}) },
          });
      },
    });
  };

  const onFail = (e: unknown) => setBanner(loginErrorText(e));
  const askComplete = (c: Contract) =>
    Alert.alert(vi.contract.completeTitle, vi.contract.completeNote, [
      { text: vi.common.cancel, style: 'cancel' },
      {
        text: vi.contract.complete,
        onPress: () =>
          complete.mutate(
            { id: c.id, body: {} },
            { onError: onFail, onSuccess: () => router.replace('/DSSanPham') },
          ),
      },
    ]);

  return (
    <Screen
      bar={
        <AppBar
          title={contract ? vi.contract.editTitle(contract.code) : vi.contract.newTitle}
          sub={contract ? vi.contract.editSub(home.data?.htxName ?? '') : home.data?.htxName}
        />
      }
      footer={
        <View style={{ gap: space[3] }}>
          <View style={st.amount}>
            <Text style={st.amountKey}>{vi.contract.amount}</Text>
            <Text style={st.amountValue}>{money(contractAmount(opt, f.qty, f.price))}</Text>
          </View>
          {closed ? null : contract ? (
            <Button
              title={vi.contract.saveEdit}
              onPress={save}
              loading={update.isPending}
              disabled={queued !== null || contract.cancelRequested === true}
            />
          ) : (
            <CancelSaveFooter
              onCancel={() => router.back()}
              title={vi.contract.saveNew}
              onPress={save}
              loading={create.isPending}
              disabled={queued !== null}
            />
          )}
          {contract?.status === 'signed' && manager && !contract.cancelRequested ? (
            <GhostButton title={vi.contract.complete} onPress={() => askComplete(contract)} />
          ) : null}
          {contract?.status === 'pending' ? (
            <GhostButton
              title={vi.contract.resend}
              onPress={() =>
                resend.mutate(
                  { id: contract.id, body: {} },
                  { onError: onFail, onSuccess: () => setInfo(vi.contract.resent) },
                )
              }
            />
          ) : null}
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {info ? <Strip text={info} /> : null}
      {contract ? null : <Strip text={vi.contract.newHint} />}
      {contract?.status === 'signed' && contract.effectiveOn ? (
        <MutedNote text={vi.contract.signedStrip(dmy(contract.effectiveOn).slice(0, 5))} />
      ) : null}
      {contract?.cancelRequested ? <Strip text={vi.contract.cancelRequested} /> : null}
      {contract?.status === 'cancelled' && contract.cancelReason ? (
        <Strip text={`${vi.contract.status.cancelled}: ${contract.cancelReason}`} />
      ) : null}
      {contract && canRecordPayment(contract) ? <ContractPayments contract={contract} /> : null}
      <Card>
        <TextField
          label={vi.contract.buyer}
          required
          placeholder={vi.contract.buyerPlaceholder}
          value={f.buyerName}
          onChangeText={(v) => set({ buyerName: v, buyerPartnerId: null })}
          hint={vi.contract.buyerHint}
          error={errors.buyerName}
        />
        <PartnerPick items={buyers.data ?? []} onPick={(p) => pickPartner('buyer', p)} />
        <TextField
          label={vi.contract.buyerContact}
          value={f.buyerContact}
          onChangeText={(v) => set({ buyerContact: v })}
          error={errors.buyerContact}
        />
        <TextField
          label={vi.contract.buyerEmail}
          required
          keyboardType="email-address"
          autoCapitalize="none"
          autoCorrect={false}
          value={f.buyerEmail}
          onChangeText={(v) => set({ buyerEmail: v })}
          hint={vi.contract.buyerEmailHint}
          error={errors.buyerEmail}
        />
        <TextField
          label={vi.contract.distributor}
          placeholder={vi.contract.distributorPlaceholder}
          value={f.distributorName}
          onChangeText={(v) => set({ distributorName: v, distributorPartnerId: null })}
          error={errors.distributorName}
        />
        <PartnerPick
          items={distributors.data ?? []}
          onPick={(p) => pickPartner('distributor', p)}
        />
        <SelectField
          label={vi.contract.product}
          required
          value={f.product}
          options={options.map((o) => ({
            value: productKey(o),
            label: vi.contract.productOption(
              o.productName,
              seasonName(o.seasonKind, o.seasonYear),
              qty(o.available.startsWith('-') ? '0' : o.available),
              o.unit,
            ),
          }))}
          onChange={(v) => set({ product: v })}
          error={errors.product ?? errors.planId}
        />
        <TextField
          label={vi.contract.qty}
          required
          keyboardType="decimal-pad"
          value={f.qty}
          onChangeText={(v) => set({ qty: v })}
          error={errors.qty}
          right={<Unit text={opt?.unit ?? ''} />}
        />
        <TextField
          label={vi.contract.price}
          required
          keyboardType="number-pad"
          value={f.price}
          onChangeText={(v) => set({ price: groupMoneyInput(v) })}
          error={errors.price}
          right={<Unit text={opt?.priceUnit ?? ''} />}
        />
        <FieldBox
          label={vi.contract.deliver}
          required
          value={
            f.deliverFrom && f.deliverTo
              ? vi.contract.deliverValue(dmy(f.deliverFrom).slice(0, 5), dmy(f.deliverTo))
              : null
          }
          placeholder={vi.contract.pickDeliver}
          error={errors.deliverFrom}
          onPress={() => setPickDates(true)}
        />
      </Card>
      {contract && !closed && !contract.cancelRequested ? (
        <DangerZone
          note={vi.contract.cancelNote}
          title={vi.contract.cancel}
          onPress={() => setAsking(true)}
        />
      ) : null}
      <Modal visible={pickDates} animationType="slide" onRequestClose={() => setPickDates(false)}>
        <View style={st.modal}>
          <AppBar title={vi.contract.deliver} onBack={() => setPickDates(false)} />
          <Text style={st.pickHint}>
            {f.deliverFrom && !f.deliverTo
              ? vi.contract.pickDeliverTo(dmy(f.deliverFrom))
              : vi.contract.pickDeliverFrom}
          </Text>
          <RangeCalendar
            from={f.deliverFrom ?? ''}
            to={f.deliverTo ?? ''}
            onChange={(from, to) => {
              set({ deliverFrom: from, deliverTo: to || null });
              if (to) setPickDates(false);
            }}
          />
        </View>
      </Modal>
      {asking && contract ? (
        <CancelModal
          title={vi.contract.cancelTitle}
          note={vi.contract.cancelNote}
          label={vi.contract.cancelReason}
          pending={cancel.isPending}
          error={cancelError}
          onClose={() => setAsking(false)}
          onCancel={(reason) =>
            cancel.mutate(
              { id: contract.id, body: { reason } },
              {
                onError: (e) => setCancelError(loginErrorText(e)),
                onSuccess: () => {
                  setAsking(false);
                  if (contract.status === 'signed') setInfo(vi.contract.cancelSent);
                  else router.replace('/DSSanPham');
                },
              },
            )
          }
        />
      ) : null}
    </Screen>
  );
}

/** Chọn nhanh đối tác đã lưu trong danh bạ (BR-05); không có ai thì ẩn. */
function PartnerPick({ items, onPick }: { items: Partner[]; onPick: (p: Partner) => void }) {
  if (items.length === 0) return null;
  return (
    <SelectField
      label={vi.contract.fromContacts}
      value={null}
      options={items.map((p) => ({ value: p.id, label: p.name }))}
      onChange={(v) => {
        const p = items.find((x) => x.id === v);
        if (p) onPick(p);
      }}
    />
  );
}

const st = StyleSheet.create({
  pickHint: {
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: fonts.bold,
    paddingHorizontal: space[4],
    paddingTop: space[3],
  },
  amount: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  amountKey: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  amountValue: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.heavy },
  modal: { flex: 1, padding: space[4], gap: space[3], backgroundColor: color.background },
});
