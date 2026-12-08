import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Modal, Pressable, Text, View } from 'react-native';
import type { Contract, ContractInput, Partner } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { CancelModal } from './CancelModal';
import { ContractPayments } from './ContractPayments';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { RangeCalendar, s } from './production';
import { AppBar, Card, ErrorBanner, GhostButton, LinkButton, Screen, Strip } from './ui';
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
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { money, qty } from '@/logic/inventory';
import { dmy, isManager, normalizeQty, seasonName } from '@/logic/production';
import { canRecordPayment } from '@/logic/report';
import {
  checkContract,
  contractAmount,
  productKey,
  type ContractForm as Form,
} from '@/logic/sales';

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
  price: c.price,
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
  const [queued, setQueued] = useState(false);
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
      price: f.price.replace(/[.\s]/g, ''),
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
        setBanner(
          errorCount(fe) > 0 ? vi.form.errorCountSave(errorCount(fe)) : loginErrorText(err),
        );
      },
      onSuccess: (r) => {
        if (r.status === 'queued') setQueued(true);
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
        <View style={{ gap: space[2] }}>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>{vi.contract.amount}</Text>
            <Text style={s.strong}>{money(contractAmount(opt, f.qty, f.price))}</Text>
          </View>
          {closed ? null : (
            <Button
              title={contract ? vi.contract.saveEdit : vi.contract.saveNew}
              onPress={save}
              loading={create.isPending || update.isPending}
              disabled={queued || contract?.cancelRequested === true}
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
      {queued ? <Strip text={vi.form.queued} /> : null}
      {info ? <Strip text={info} /> : null}
      {contract ? null : <Strip text={vi.contract.newHint} />}
      {contract?.status === 'signed' && contract.effectiveOn ? (
        <Strip text={vi.contract.signedStrip(dmy(contract.effectiveOn).slice(0, 5))} />
      ) : null}
      {contract?.cancelRequested ? <Strip text={vi.contract.cancelRequested} /> : null}
      {contract?.status === 'cancelled' && contract.cancelReason ? (
        <Strip text={`${vi.contract.status.cancelled}: ${contract.cancelReason}`} />
      ) : null}
      {contract && canRecordPayment(contract) ? <ContractPayments contract={contract} /> : null}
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
      <PartnerPick items={distributors.data ?? []} onPick={(p) => pickPartner('distributor', p)} />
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
        right={<Text style={s.muted}>{opt?.unit ?? ''}</Text>}
      />
      <TextField
        label={vi.contract.price}
        required
        keyboardType="number-pad"
        value={f.price}
        onChangeText={(v) => set({ price: v })}
        error={errors.price}
        right={<Text style={s.muted}>{opt?.priceUnit ?? ''}</Text>}
      />
      <Text style={s.strong}>{vi.contract.deliver}</Text>
      <Pressable accessibilityRole="button" onPress={() => setPickDates(true)} style={s.item}>
        <Text style={s.strong}>
          {f.deliverFrom && f.deliverTo
            ? vi.contract.deliverValue(dmy(f.deliverFrom).slice(0, 5), dmy(f.deliverTo))
            : vi.contract.pickDeliver}
        </Text>
      </Pressable>
      {errors.deliverFrom ? (
        <ErrorBanner title={vi.contract.deliver} text={errors.deliverFrom} />
      ) : null}
      {contract && !closed && !contract.cancelRequested ? (
        <Card style={{ gap: space[1] }}>
          <LinkButton danger title={vi.contract.cancel} onPress={() => setAsking(true)} />
          <Text style={s.muted}>{vi.contract.cancelNote}</Text>
        </Card>
      ) : null}
      <Modal visible={pickDates} animationType="slide" onRequestClose={() => setPickDates(false)}>
        <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
          <AppBar title={vi.contract.deliver} onBack={() => setPickDates(false)} />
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
