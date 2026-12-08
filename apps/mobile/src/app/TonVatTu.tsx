import { router } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, Text, View } from 'react-native';
import type { StockItem } from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, Progress, s } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  GhostButton,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
} from '@/components/ui';
import { useSetMinimum, useStock } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { qty, stockBar } from '@/logic/inventory';
import { canWrite, dmy, normalizeQty } from '@/logic/production';
import { parseArea } from '@/logic/area';

/**
 * Kho vật tư (FN-17 B1): thẻ Nhập kho, Xuất kho, Kiểm kê, Vật tư tiêu thụ; danh sách tồn, Sắp hết khi dưới mức tối
 * thiểu (BR-02). Chạm dòng vật tư để sửa mức tối thiểu riêng của HTX (G5-15).
 */
export default function TonVatTu() {
  const home = useHome();
  const q = useStock();
  const [editing, setEditing] = useState<StockItem | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const o = q.data;
  const write = canWrite(home.data?.modules, 'inventory');
  const tile = (title: string, sub: string, onPress: () => void) => (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={[s.item, { flexBasis: '47%', flexGrow: 1, gap: space[1] }]}
    >
      <Text style={s.checkLabel}>{title}</Text>
      <Text style={s.muted}>{sub}</Text>
    </Pressable>
  );
  return (
    <Screen
      bar={
        <AppBar
          title={vi.stock.title}
          sub={vi.stock.sub(o.warehouseName, o.materialCount, o.lowCount)}
        />
      }
      footer={
        write ? (
          <View style={[s.row, { gap: space[2] }]}>
            <View style={{ flex: 1 }}>
              <GhostButton title={vi.stock.newReceipt} onPress={() => router.push('/PhieuNhap')} />
            </View>
            <View style={{ flex: 1 }}>
              <Button title={vi.stock.newIssue} onPress={() => router.push('/PhieuXuat')} />
            </View>
          </View>
        ) : undefined
      }
    >
      {write ? null : <Strip text={vi.stock.viewOnly} />}
      <View style={[s.row, { flexWrap: 'wrap', gap: space[2] }]}>
        {tile(vi.stock.receipts, vi.stock.receiptsSub(o.receiptsThisMonth), () =>
          router.push('/DSPhieuNhap'),
        )}
        {tile(vi.stock.issues, vi.stock.issuesSub(o.issuesThisMonth), () =>
          router.push('/DSPhieuXuat'),
        )}
        {tile(
          vi.stock.stocktake,
          o.draftStocktakeId
            ? vi.stock.stocktakeDraft
            : vi.stock.stocktakeLast(o.lastStocktakeOn ? dmy(o.lastStocktakeOn) : null),
          () => router.push('/KiemKe'),
        )}
        {tile(vi.stock.consumption, vi.stock.consumptionSub, () => router.push('/BCTieuThu'))}
      </View>
      <SectionLabel text={vi.stock.onHand} />
      {o.items.length === 0 ? <Empty text={vi.stock.empty} /> : null}
      {o.items.map((i) => (
        <Pressable
          key={i.materialId}
          accessibilityRole="button"
          disabled={!write}
          onPress={() => setEditing(i)}
          style={[s.item, { gap: space[1] }]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={s.checkLabel}>{i.name}</Text>
            <Badge text={i.low ? vi.stock.low : vi.stock.enough} tone={i.low ? 'warn' : 'ok'} />
          </View>
          <Text style={s.muted}>
            {vi.catalog.materialGroup[i.group]} ·{' '}
            {vi.stock.qtyLine(qty(i.qty), i.unit, i.minQty === null ? null : qty(i.minQty))}
          </Text>
          <Progress value={stockBar(i)} />
        </Pressable>
      ))}
      {editing ? <MinModal item={editing} onClose={() => setEditing(null)} /> : null}
    </Screen>
  );
}

/** Mức tối thiểu riêng của HTX; "Dùng mức của danh mục" bỏ mức riêng (G5-15). */
function MinModal({ item, onClose }: { item: StockItem; onClose: () => void }) {
  const set = useSetMinimum();
  const [v, setV] = useState(item.minCustom && item.minQty !== null ? item.minQty : '');
  const [error, setError] = useState<string | null>(null);
  const send = (minQty: string | null) =>
    set.mutate(
      { materialId: item.materialId, body: { minQty } },
      { onError: (e) => setError(fieldErrors(e).minQty ?? loginErrorText(e)), onSuccess: onClose },
    );
  const save = () => {
    if (parseArea(v) === null) {
      setError(vi.stock.minInvalid);
      return;
    }
    send(normalizeQty(v));
  };
  return (
    <Modal visible animationType="slide" onRequestClose={onClose}>
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar title={vi.stock.minTitle} sub={item.name} onBack={onClose} />
        {error ? <ErrorBanner text={error} /> : null}
        <TextField
          label={vi.stock.minTitle}
          keyboardType="decimal-pad"
          value={v}
          onChangeText={setV}
          hint={vi.stock.minHint(item.unit)}
          right={<Text style={s.muted}>{item.unit}</Text>}
        />
        <Button title={vi.stock.minSave} onPress={save} loading={set.isPending} />
        <LinkButton title={vi.stock.minCatalog} onPress={() => send(null)} />
      </View>
    </Modal>
  );
}
