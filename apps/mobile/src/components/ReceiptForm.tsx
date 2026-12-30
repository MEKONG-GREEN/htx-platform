import * as Crypto from 'expo-crypto';
import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Image, Modal, StyleSheet, Text, View } from 'react-native';
import type { Receipt, StockSource } from '@htx/api-client';
import { ENUMS, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from './Button';
import { CancelModal } from './CancelModal';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { DateModal } from './WorkEditor';
import { Chips, s } from './production';
import {
  DangerZone,
  DashedButton,
  FieldBox,
  FieldError,
  FormCard,
  GreyStrip,
  ListCard,
  ListRow,
  PhotoButton,
  TotalPanel,
} from './listParts';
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
  useCancelReceipt,
  useCreateReceipt,
  useSendInvoicePhotos,
  useStock,
  useStockMaterials,
  useSuppliers,
  useUpdateReceipt,
  type InvoicePhoto,
} from '@/hooks/useInventory';
import { errorCount, errorListText, fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { redoReceipt } from '@/logic/failedOps';
import {
  checkReceipt,
  expiryText,
  lineAmount,
  money,
  expiryOptions,
  receiptLineText,
  receiptLines,
  sumAmounts,
  type ReceiptLineForm,
} from '@/logic/inventory';
import { dmy, todayVn } from '@/logic/production';
import { compactMoney, groupMoneyInput } from '@/logic/money';
import { takePhoto } from '@/lib/photos';
import { queuedText, type QueuedReason } from '@/logic/outbox';
import type { OutboxItem, SubmitResult } from '@/lib/outbox';

const MAX_PHOTOS = 5;
/** Giá trị của lựa chọn "Không ghi hạn sử dụng" trong ô HSD. */
const NO_EXPIRY = 'none';

const newLine = (): ReceiptLineForm => ({
  key: Crypto.randomUUID(),
  materialId: null,
  qty: '',
  price: '',
  lot: '',
  expiry: '',
});

/** Lỗi đầu tiên của dòng thứ i (lines.i.*) để hiện dưới dòng gọn. */
const lineError = (errors: Record<string, string>, i: number) =>
  Object.entries(errors).find(([k]) => k.startsWith(`lines.${i}.`))?.[1];

/**
 * Lập phiếu nhập (PhieuNhap) và sửa (SuaPhieuNhap); trạng thái lỗi PhieuNhapLoi (FN-18 B2–B4, ngoại lệ). Nhiều dòng
 * vật tư (G5-10) hiện gọn như thiết kế (tên, số lượng × đơn giá · lô · HSD, thành tiền), bấm dòng để sửa; đơn giá bắt
 * buộc với Mua (G5-11); HSD tháng/năm (G5-12); ảnh hóa đơn tối đa 5, không tự điền (G5-13).
 */
export function ReceiptForm({
  receipt,
  redo,
}: {
  receipt?: Receipt;
  /** Phiếu mới bị máy chủ từ chối, mở lại với nội dung đã nhập; ảnh đã chụp vẫn nằm trong hàng đợi. */
  redo?: OutboxItem | undefined;
}) {
  const before = redoReceipt(redo);
  const from = receipt ?? before;
  const create = useCreateReceipt();
  const update = useUpdateReceipt();
  const cancel = useCancelReceipt();
  const sendInvoicePhotos = useSendInvoicePhotos();
  const stock = useStock();
  const materials = useStockMaterials();
  const suppliers = useSuppliers();
  const [id] = useState(() => from?.id ?? Crypto.randomUUID());
  const [date, setDate] = useState(from?.receivedOn ?? todayVn());
  const [pickDate, setPickDate] = useState(false);
  const [source, setSource] = useState<StockSource | null>(from?.source ?? 'purchase');
  const [supplierId, setSupplierId] = useState<string | null>(from?.supplierId ?? null);
  const [typedSupplier, setSupplierName] = useState(from?.supplierName ?? '');
  // Phiếu mở lại chỉ giữ id nhà cung cấp trong danh bạ: tra tên.
  const supplierName =
    typedSupplier || (suppliers.data?.find((p) => p.id === supplierId)?.name ?? '');
  const [note, setNote] = useState(from?.note ?? '');
  const [reason, setReason] = useState('');
  const [lines, setLines] = useState<ReceiptLineForm[]>(
    receipt
      ? receipt.lines.map((l) => ({
          key: l.id,
          materialId: l.materialId,
          qty: l.qty,
          price: l.unitPrice === '0' ? '' : groupMoneyInput(l.unitPrice),
          lot: l.lotNo ?? '',
          expiry: l.expiry ? expiryText(l.expiry) : '',
        }))
      : (before?.lines ?? []).map((l) => ({
          key: Crypto.randomUUID(),
          materialId: l.materialId,
          qty: l.qty,
          price: l.unitPrice ? groupMoneyInput(l.unitPrice) : '',
          lot: l.lotNo ?? '',
          expiry: l.expiry ? expiryText(l.expiry) : '',
        })),
  );
  const [editing, setEditing] = useState<string | null>(null);
  const [photos, setPhotos] = useState<InvoicePhoto[]>([]);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [banner, setBanner] = useState<string | null>(
    redo?.lastError ? vi.failedOps.reason(redo.lastError) : null,
  );
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  // Từ lúc bấm Lưu tới lúc rời màn, gồm cả lúc gửi ảnh: không cho bấm lại.
  const [busy, setBusy] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);

  const onError = (e: unknown) => {
    const f = fieldErrors(e);
    setErrors(f);
    setBanner(errorCount(f) > 0 ? errorListText(f) : loginErrorText(e));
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
  const nameOf = (mid: string | null) =>
    materials.data?.find((m) => m.id === mid)?.name ??
    receipt?.lines.find((l) => l.materialId === mid)?.materialName;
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

  /** Ảnh nào bị từ chối thì báo; phiếu đã lưu rồi nên không giữ người dùng ở form. */
  const sendPhotos = async () => {
    const rejected = await sendInvoicePhotos(photos);
    if (rejected.length > 0) Alert.alert(vi.receipt.photosRejected(rejected.length), rejected[0]);
  };

  const save = () => {
    if (busy) return;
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
    setBusy(true);
    const done = {
      onError: (err: unknown) => {
        setBusy(false);
        onError(err);
      },
      onSuccess: async (r: SubmitResult<unknown>) => {
        if (r.status === 'queued') {
          // Ảnh đã nằm trong hàng đợi ngay sau phiếu.
          setQueued(r.reason);
          setBusy(false);
          return;
        }
        await sendPhotos();
        router.replace({ pathname: '/PhieuNhapXong', params: { id } });
      },
    };
    (receipt ? update : create).mutate({ id, body, photos, replaces: redo?.id }, done);
  };

  const total = sumAmounts(lines.map((l) => ({ qty: l.qty, price: l.price })));
  const saveButton = (
    <Button
      title={receipt ? vi.receipt.saveChanges : vi.receipt.save}
      onPress={save}
      loading={busy}
      disabled={queued !== null}
    />
  );
  return (
    <Screen
      bar={
        <AppBar
          title={receipt ? vi.receipt.editTitle : vi.receipt.title}
          sub={
            receipt
              ? vi.receipt.sub(receipt.code, dmy(receipt.receivedOn))
              : vi.receipt.sub(stock.data?.warehouseName ?? '', dmy(date))
          }
        />
      }
      footer={
        receipt ? (
          saveButton
        ) : (
          <View style={rs.foot}>
            <View style={rs.cancel}>
              <GhostButton title={vi.common.cancel} onPress={() => router.back()} />
            </View>
            <View style={rs.grow}>{saveButton}</View>
          </View>
        )
      }
    >
      {banner ? <ErrorBanner text={banner} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {receipt ? (
        <GreyStrip text={vi.receipt.editStrip(dmy(receipt.receivedOn), receipt.createdByName)} />
      ) : null}
      <PhotoButton
        title={`${vi.receipt.photo} · ${vi.receipt.photos(shotCount)}`}
        onPress={() => void shoot()}
      />
      {photos.length > 0 ? (
        <View style={rs.photos}>
          {photos.map((p) => (
            <Image key={p.id} source={{ uri: p.uri }} style={rs.thumb} />
          ))}
        </View>
      ) : null}
      <FormCard>
        <View style={rs.field}>
          <Text style={rs.label}>{vi.receipt.source}</Text>
          <Chips<StockSource>
            options={ENUMS.stockSource.map((v) => ({ value: v, label: vi.receipt.sourceLabel[v] }))}
            value={source}
            onChange={setSource}
          />
          {errors.source ? <Text style={rs.err}>{errors.source}</Text> : null}
        </View>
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
        <View style={rs.pair}>
          <View style={rs.grow}>
            <FieldBox
              label={vi.receipt.warehouse}
              value={stock.data?.warehouseName ?? ''}
              icon={null}
            />
          </View>
          <View style={rs.grow}>
            <FieldBox label={vi.receipt.date} value={dmy(date)} onPress={() => setPickDate(true)} />
          </View>
        </View>
      </FormCard>
      <SectionLabel text={vi.receipt.lines} />
      {errors.lines ? <ErrorBanner title={vi.receipt.lines} text={errors.lines} /> : null}
      {lines.length > 0 ? (
        <ListCard>
          {lines.map((l, i) => {
            const amount = lineAmount(l.qty, l.price);
            return (
              <ListRow
                key={l.key}
                first={i === 0}
                title={nameOf(l.materialId) ?? vi.receipt.linePick}
                sub={receiptLineText(l, unitOf(l.materialId))}
                extra={<FieldError text={lineError(errors, i)} />}
                right={amount > 0n ? <Text style={rs.amount}>{compactMoney(amount)}</Text> : null}
                chevron={false}
                onPress={() => setEditing(l.key)}
              />
            );
          })}
        </ListCard>
      ) : null}
      <DashedButton
        title={vi.receipt.addLine}
        onPress={() => {
          const n = newLine();
          setLines((ls) => [...ls, n]);
          setEditing(n.key);
        }}
      />
      <TextField
        label={vi.receipt.note}
        multiline
        value={note}
        onChangeText={setNote}
        error={errors.note}
      />
      {receipt ? (
        <TextField
          label={vi.receipt.reason}
          required
          value={reason}
          onChangeText={setReason}
          error={errors.reason}
        />
      ) : null}
      <TotalPanel label={`${vi.receipt.total} · ${vi.receipt.totalNote}`} value={money(total)} />
      {receipt ? (
        <DangerZone
          note={vi.receipt.cancelNote}
          title={vi.receipt.cancel}
          onPress={() => setCancelling(true)}
        />
      ) : null}
      {(() => {
        const i = lines.findIndex((l) => l.key === editing);
        const l = lines[i];
        if (!l) return null;
        return (
          <LineModal
            line={l}
            initialErrors={Object.fromEntries(
              Object.entries(errors)
                .filter(([k]) => k.startsWith(`lines.${i}.`))
                .map(([k, v]) => [k.replace(`lines.${i}.`, 'lines.0.'), v]),
            )}
            unit={unitOf(l.materialId)}
            options={options}
            expiries={expiryOptions(date, l.expiry)}
            source={source}
            date={date}
            onChange={(patch) => setLine(l.key, patch)}
            onRemove={() => {
              setLines((ls) => ls.filter((x) => x.key !== l.key));
              setErrors({});
              setEditing(null);
            }}
            onClose={(valid) => {
              if (!l.materialId && !l.qty.trim())
                setLines((ls) => ls.filter((x) => x.key !== l.key));
              if (valid)
                setErrors((e) =>
                  Object.fromEntries(
                    Object.entries(e).filter(([k]) => !k.startsWith(`lines.${i}.`)),
                  ),
                );
              setEditing(null);
            }}
          />
        );
      })()}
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

/** Khung sửa một dòng vật tư (mở khi bấm dòng gọn hoặc "+ Thêm vật tư"); "Xong" kiểm dòng trước khi đóng. */
function LineModal({
  line,
  initialErrors,
  unit,
  options,
  expiries,
  source,
  date,
  onChange,
  onRemove,
  onClose,
}: {
  line: ReceiptLineForm;
  initialErrors: Record<string, string>;
  unit: string;
  options: { value: string; label: string }[];
  expiries: string[];
  source: StockSource | null;
  date: string;
  onChange: (patch: Partial<ReceiptLineForm>) => void;
  onRemove: () => void;
  onClose: (valid: boolean) => void;
}) {
  const [errors, setErrors] = useState(initialErrors);
  const done = () => {
    const e = checkReceipt(source ?? 'purchase', date, [line], null);
    setErrors(e);
    if (errorCount(e) === 0) onClose(true);
  };
  return (
    <Modal visible animationType="slide" onRequestClose={() => onClose(false)}>
      <Screen
        bar={<AppBar title={vi.receipt.lines} onBack={() => onClose(false)} />}
        footer={<Button title={vi.receipt.lineDone} onPress={done} />}
      >
        <LineCard
          line={line}
          errors={errors}
          unit={unit}
          options={options}
          expiries={expiries}
          priceRequired={source === 'purchase'}
          onChange={onChange}
          onRemove={onRemove}
        />
      </Screen>
    </Modal>
  );
}

/** Thẻ một dòng vật tư nhập: vật tư, số lượng + đơn giá, số lô + HSD, thành tiền. */
function LineCard({
  line,
  errors,
  unit,
  options,
  expiries,
  priceRequired,
  onChange,
  onRemove,
}: {
  line: ReceiptLineForm;
  errors: Record<string, string>;
  unit: string;
  options: { value: string; label: string }[];
  expiries: string[];
  priceRequired: boolean;
  onChange: (patch: Partial<ReceiptLineForm>) => void;
  onRemove: () => void;
}) {
  const p = 'lines.0.';
  return (
    <FormCard>
      <SelectField
        label={vi.receipt.material}
        required
        value={line.materialId}
        options={options}
        onChange={(v) => onChange({ materialId: v })}
        error={errors[`${p}materialId`]}
      />
      <View style={rs.pair}>
        <View style={rs.grow}>
          <TextField
            label={vi.receipt.qty}
            required
            keyboardType="decimal-pad"
            value={line.qty}
            onChangeText={(v) => onChange({ qty: v })}
            error={errors[`${p}qty`]}
            right={<Text style={s.muted}>{unit}</Text>}
          />
        </View>
        <View style={rs.grow}>
          <TextField
            label={vi.receipt.unitPrice}
            required={priceRequired}
            keyboardType="number-pad"
            value={line.price}
            placeholder={vi.receipt.unitPricePh}
            onChangeText={(v) => onChange({ price: groupMoneyInput(v) })}
            right={<Text style={s.muted}>{vi.receipt.unitPriceSuffix(unit)}</Text>}
            hint={priceRequired ? undefined : vi.receipt.unitPriceOptional}
            error={errors[`${p}unitPrice`]}
          />
        </View>
      </View>
      <View style={rs.pair}>
        <View style={rs.grow}>
          <TextField
            label={vi.receipt.lot}
            value={line.lot}
            onChangeText={(v) => onChange({ lot: v })}
            error={errors[`${p}lotNo`]}
          />
        </View>
        <View style={rs.grow}>
          <SelectField
            label={vi.receipt.expiry}
            searchable
            value={line.expiry.trim() ? line.expiry.trim() : NO_EXPIRY}
            options={[
              { value: NO_EXPIRY, label: vi.receipt.expiryNone },
              ...expiries.map((e) => ({ value: e, label: e })),
            ]}
            onChange={(v) => onChange({ expiry: v === NO_EXPIRY ? '' : v })}
            error={errors[`${p}expiry`]}
          />
        </View>
      </View>
      <View style={rs.amountRow}>
        <Text style={s.muted}>{vi.issue.amount}</Text>
        <Text style={rs.amount}>{money(lineAmount(line.qty, line.price))}</Text>
      </View>
      <LinkButton danger title={vi.receipt.removeLine} onPress={onRemove} />
    </FormCard>
  );
}

const rs = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[2] },
  cancel: { width: 96 },
  grow: { flex: 1 },
  pair: { flexDirection: 'row', gap: space[2], alignItems: 'flex-start' },
  photos: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  thumb: { width: 64, height: 64, borderRadius: radius.md },
  field: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  err: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.bold },
  amountRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  amount: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
});
