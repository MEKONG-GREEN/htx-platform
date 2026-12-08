import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, Text, View } from 'react-native';
import type { Receipt, StockSource } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { radius, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { CancelModal } from './CancelModal';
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
  useAddReceiptPhoto,
  useCancelReceipt,
  useCreateReceipt,
  useStock,
  useStockMaterials,
  useSuppliers,
  useUpdateReceipt,
} from '@/hooks/useInventory';
import { htx } from '@/hooks/useProduction';
import { errorCount, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import {
  checkReceipt,
  expiryText,
  lineAmount,
  money,
  receiptLines,
  sumAmounts,
  type ReceiptLineForm,
} from '@/logic/inventory';
import { dmy, todayVn } from '@/logic/production';
import { queueUpload, receiptOwner, takePhoto, uploadPending } from '@/lib/photos';

const MAX_PHOTOS = 5;

const newLine = (): ReceiptLineForm => ({
  key: Crypto.randomUUID(),
  materialId: null,
  qty: '',
  price: '',
  lot: '',
  expiry: '',
});

/**
 * Lập phiếu nhập (PhieuNhap) và sửa (SuaPhieuNhap); trạng thái lỗi PhieuNhapLoi (FN-18 B2–B4, ngoại lệ). Nhiều dòng
 * vật tư (G5-10); đơn giá bắt buộc với Mua (G5-11); HSD tháng/năm (G5-12); ảnh hóa đơn tối đa 5, không tự điền (G5-13).
 */
export function ReceiptForm({ receipt }: { receipt?: Receipt }) {
  const create = useCreateReceipt();
  const update = useUpdateReceipt();
  const cancel = useCancelReceipt();
  const addPhoto = useAddReceiptPhoto();
  const stock = useStock();
  const materials = useStockMaterials();
  const suppliers = useSuppliers();
  const [id] = useState(() => receipt?.id ?? Crypto.randomUUID());
  const [date, setDate] = useState(receipt?.receivedOn ?? todayVn());
  const [pickDate, setPickDate] = useState(false);
  const [source, setSource] = useState<StockSource | null>(receipt?.source ?? 'purchase');
  const [supplierId, setSupplierId] = useState<string | null>(receipt?.supplierId ?? null);
  const [supplierName, setSupplierName] = useState(receipt?.supplierName ?? '');
  const [note, setNote] = useState(receipt?.note ?? '');
  const [reason, setReason] = useState('');
  const [lines, setLines] = useState<ReceiptLineForm[]>(
    receipt
      ? receipt.lines.map((l) => ({
          key: l.id,
          materialId: l.materialId,
          qty: l.qty,
          price: l.unitPrice === '0' ? '' : l.unitPrice,
          lot: l.lotNo ?? '',
          expiry: l.expiry ? expiryText(l.expiry) : '',
        }))
      : [newLine()],
  );
  const [photos, setPhotos] = useState<{ id: string; uri: string; takenAt?: string }[]>([]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(null);
  const [queued, setQueued] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);

  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? vi.form.errorCountSave(errorCount(f)) : loginErrorText(e));
  };
  const setLine = (key: string, patch: Partial<ReceiptLineForm>) =>
    setLines((ls) => ls.map((l) => (l.key === key ? { ...l, ...patch } : l)));

  // Vật tư chọn được: đang hiện trong danh mục, cộng vật tư cũ của phiếu (đã ẩn vẫn giữ khi sửa).
  const options = [
    ...(materials.data ?? []).map((m) => ({ value: m.id, label: `${m.name} (${m.unit})` })),
    ...(receipt?.lines ?? [])
      .filter((l) => !(materials.data ?? []).some((m) => m.id === l.materialId))
      .map((l) => ({ value: l.materialId, label: `${l.materialName} (${l.unit})` })),
  ];
  const unitOf = (mid: string | null) =>
    materials.data?.find((m) => m.id === mid)?.unit ??
    receipt?.lines.find((l) => l.materialId === mid)?.unit ??
    '';
  const matches = supplierName.trim()
    ? (suppliers.data ?? []).filter(
        (p) =>
          p.name.toLowerCase().includes(supplierName.trim().toLowerCase()) && p.id !== supplierId,
      )
    : [];
  const shotCount = (receipt?.photos.length ?? 0) + photos.length;

  const shoot = async () => {
    if (shotCount >= MAX_PHOTOS) {
      setBanner(vi.receipt.photoMax);
      return;
    }
    const r = await takePhoto(null);
    if (r.status === 'ok')
      setPhotos((p) => [
        ...p,
        { id: r.input.id, uri: r.uri, ...(r.input.takenAt ? { takenAt: r.input.takenAt } : {}) },
      ]);
  };

  /** Khai báo ảnh qua outbox rồi xếp tệp vào hàng đợi tải lên. */
  const sendPhotos = async (receiptId: string) => {
    for (const p of photos) {
      await addPhoto.mutateAsync({
        receiptId,
        body: { id: p.id, ...(p.takenAt ? { takenAt: p.takenAt } : {}) },
      });
      await queueUpload(htx(), receiptOwner(receiptId), p.id, p.uri);
    }
    if (photos.length > 0) void uploadPending();
  };

  const save = () => {
    const e = checkReceipt(source, date, lines, receipt ? reason : null);
    setErrors(e);
    setBanner(errorCount(e) > 0 ? vi.form.errorCountSave(errorCount(e)) : null);
    if (errorCount(e) > 0 || !source) return;
    const body = {
      receivedOn: date,
      source,
      lines: receiptLines(lines),
      ...(supplierId
        ? { supplierId }
        : supplierName.trim()
          ? { supplierName: supplierName.trim() }
          : {}),
      ...(note.trim() ? { note: note.trim() } : {}),
      ...(receipt ? { reason: reason.trim() } : { id }),
    };
    const done = {
      onError,
      onSuccess: (r: { status: string }) => {
        if (r.status === 'queued') {
          setQueued(true);
          return;
        }
        void sendPhotos(id)
          .catch(() => undefined)
          .finally(() => router.replace({ pathname: '/PhieuNhapXong', params: { id } }));
      },
    };
    if (receipt) update.mutate({ id, body }, done);
    else create.mutate(body, done);
  };

  const total = sumAmounts(lines.map((l) => ({ qty: l.qty, price: l.price })));
  return (
    <Screen
      bar={
        <AppBar
          title={receipt ? vi.receipt.editTitle : vi.receipt.title}
          sub={
            receipt ? vi.receipt.sub(receipt.code, dmy(receipt.receivedOn)) : vi.receipt.codeAuto
          }
        />
      }
      footer={
        <View style={{ gap: space[2] }}>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.muted}>
              {vi.receipt.total} · {vi.receipt.totalNote}
            </Text>
            <Text style={s.strong}>{money(total)}</Text>
          </View>
          <Button
            title={receipt ? vi.receipt.saveChanges : vi.receipt.save}
            onPress={save}
            loading={create.isPending || update.isPending}
            disabled={queued}
          />
          {receipt ? (
            <LinkButton danger title={vi.receipt.cancel} onPress={() => setCancelling(true)} />
          ) : null}
        </View>
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {receipt ? (
        <Strip text={vi.receipt.editStrip(dmy(receipt.receivedOn), receipt.createdByName)} />
      ) : null}
      {receipt ? (
        <TextField
          label={vi.receipt.reason}
          required
          value={reason}
          onChangeText={setReason}
          error={errors.reason}
        />
      ) : null}
      <GhostButton
        title={`${vi.receipt.photo} · ${vi.receipt.photos(shotCount)}`}
        onPress={() => void shoot()}
      />
      {photos.length > 0 ? (
        <View style={[s.row, { gap: space[2], flexWrap: 'wrap' }]}>
          {photos.map((p) => (
            <Image
              key={p.id}
              source={{ uri: p.uri }}
              style={{ width: 64, height: 64, borderRadius: radius.md }}
            />
          ))}
        </View>
      ) : null}
      <SectionLabel text={vi.receipt.date} />
      <Pressable accessibilityRole="button" onPress={() => setPickDate(true)} style={s.item}>
        <Text style={s.strong}>{dmy(date)}</Text>
      </Pressable>
      <SectionLabel text={vi.receipt.source} />
      <Chips<StockSource>
        options={ENUMS.stockSource.map((v) => ({ value: v, label: vi.receipt.sourceLabel[v] }))}
        value={source}
        onChange={setSource}
      />
      {errors.source ? <ErrorBanner title={vi.receipt.source} text={errors.source} /> : null}
      <TextField
        label={vi.receipt.supplier}
        value={supplierName}
        onChangeText={(v) => {
          setSupplierName(v);
          setSupplierId(null);
        }}
        hint={vi.receipt.supplierHint}
        error={errors.supplierName ?? errors.supplierId}
      />
      {matches.slice(0, 5).map((p) => (
        <LinkButton
          key={p.id}
          title={`${p.code} · ${p.name}`}
          onPress={() => {
            setSupplierId(p.id);
            setSupplierName(p.name);
          }}
        />
      ))}
      <Text style={s.muted}>
        {vi.receipt.warehouse}: {stock.data?.warehouseName ?? ''}
      </Text>
      <SectionLabel text={vi.receipt.lines} />
      {errors.lines ? <ErrorBanner title={vi.receipt.lines} text={errors.lines} /> : null}
      {lines.map((l, i) => {
        const p = `lines.${i}.`;
        const unit = unitOf(l.materialId);
        return (
          <Card key={l.key} style={{ gap: space[2] }}>
            <SelectField
              label={vi.receipt.material}
              required
              value={l.materialId}
              options={options}
              onChange={(v) => setLine(l.key, { materialId: v })}
              error={errors[`${p}materialId`]}
            />
            <TextField
              label={vi.receipt.qty}
              required
              keyboardType="decimal-pad"
              value={l.qty}
              onChangeText={(v) => setLine(l.key, { qty: v })}
              error={errors[`${p}qty`]}
              right={<Text style={s.muted}>{unit}</Text>}
            />
            <TextField
              label={vi.receipt.unitPrice}
              required={source === 'purchase'}
              keyboardType="number-pad"
              value={l.price}
              onChangeText={(v) => setLine(l.key, { price: v })}
              hint={source === 'purchase' ? undefined : vi.receipt.unitPriceOptional}
              error={errors[`${p}unitPrice`]}
            />
            <TextField
              label={vi.receipt.lot}
              value={l.lot}
              onChangeText={(v) => setLine(l.key, { lot: v })}
              error={errors[`${p}lotNo`]}
            />
            <TextField
              label={vi.receipt.expiry}
              placeholder={vi.receipt.expiryPh}
              keyboardType="numbers-and-punctuation"
              value={l.expiry}
              onChangeText={(v) => setLine(l.key, { expiry: v })}
              error={errors[`${p}expiry`]}
            />
            <View style={[s.row, { justifyContent: 'space-between' }]}>
              <Text style={s.muted}>{vi.issue.amount}</Text>
              <Text style={s.strong}>{money(lineAmount(l.qty, l.price))}</Text>
            </View>
            {lines.length > 1 ? (
              <LinkButton
                danger
                title={vi.receipt.removeLine}
                onPress={() => setLines((ls) => ls.filter((x) => x.key !== l.key))}
              />
            ) : null}
          </Card>
        );
      })}
      <GhostButton
        title={vi.receipt.addLine}
        onPress={() => setLines((ls) => [...ls, newLine()])}
      />
      <TextField
        label={vi.receipt.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
      <DateModal
        visible={pickDate}
        title={vi.receipt.date}
        value={date}
        onClose={() => setPickDate(false)}
        onPick={setDate}
      />
      {cancelling && receipt ? (
        <CancelModal
          title={vi.receipt.cancel}
          note={vi.receipt.cancelNote}
          label={vi.receipt.cancelReason}
          pending={cancel.isPending}
          error={cancelError}
          onClose={() => setCancelling(false)}
          onCancel={(r) =>
            cancel.mutate(
              { id: receipt.id, body: { reason: r } },
              {
                onError: (e) => setCancelError(loginErrorText(e)),
                onSuccess: () => router.replace('/DSPhieuNhap'),
              },
            )
          }
        />
      ) : null}
    </Screen>
  );
}
