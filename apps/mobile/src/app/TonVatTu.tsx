import { router } from 'expo-router';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import type { StockItem } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Icon, type IconName } from '@/components/icons';
import { Badge, s } from '@/components/production';
import {
  AppBar,
  Card,
  cardShadow,
  Empty,
  ErrorBanner,
  GhostButton,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  Strip,
  fonts,
} from '@/components/ui';
import { useSetMinimum, useStock } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { fieldErrors, firstError } from '@/logic/area';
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
  if (q.isLoadingError) return <LoadError error={q.error} onRetry={() => void q.refetch()} />;
  const o = q.data;
  const write = canWrite(home.data?.modules, 'inventory');
  const stocktakeSub = o.draftStocktakeId
    ? vi.stock.stocktakeDraft
    : vi.stock.stocktakeLast(o.lastStocktakeOn ? dmy(o.lastStocktakeOn) : null);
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
          <View style={st.foot}>
            <View style={st.half}>
              <GhostButton title={vi.stock.newReceipt} onPress={() => router.push('/PhieuNhap')} />
            </View>
            <View style={st.half}>
              <Button title={vi.stock.newIssue} onPress={() => router.push('/PhieuXuat')} />
            </View>
          </View>
        ) : undefined
      }
    >
      {write ? null : <Strip text={vi.stock.viewOnly} />}
      <View style={st.grid}>
        <Tile
          icon="download"
          title={vi.stock.receipts}
          sub={vi.stock.receiptsSub(o.receiptsThisMonth)}
          onPress={() => router.push('/DSPhieuNhap')}
        />
        <Tile
          icon="upload"
          title={vi.stock.issues}
          sub={vi.stock.issuesSub(o.issuesThisMonth)}
          onPress={() => router.push('/DSPhieuXuat')}
        />
        <Tile
          icon="clipboard"
          title={vi.stock.stocktake}
          sub={stocktakeSub}
          onPress={() => router.push('/KiemKe')}
        />
        <Tile
          icon="chart"
          title={vi.stock.consumption}
          sub={vi.stock.consumptionSub}
          onPress={() => router.push('/BCTieuThu')}
        />
      </View>
      <SectionLabel text={vi.stock.onHand} />
      {o.items.length === 0 ? (
        <Empty text={vi.stock.empty} />
      ) : (
        <Card style={st.list}>
          {o.items.map((i, n) => (
            <Pressable
              key={i.materialId}
              accessibilityRole="button"
              disabled={!write}
              onPress={() => setEditing(i)}
              style={[st.item, n > 0 && st.itemLine]}
            >
              <View style={st.itemHead}>
                <Text style={st.itemName}>{i.name}</Text>
                <Badge
                  text={i.low ? vi.stock.low : vi.stock.enough}
                  tone={i.low ? 'danger' : 'ok'}
                />
              </View>
              <View style={st.itemSub}>
                <Text style={st.muted}>{vi.catalog.materialGroup[i.group]}</Text>
                <Text style={st.qty}>
                  {vi.stock.qtyLine(qty(i.qty), i.unit, i.minQty === null ? null : qty(i.minQty))}
                </Text>
              </View>
              <View style={st.track}>
                <View
                  style={[
                    st.fill,
                    { width: `${Math.round(stockBar(i) * 100)}%` },
                    i.low && st.fillLow,
                  ]}
                />
              </View>
            </Pressable>
          ))}
        </Card>
      )}
      {editing ? <MinModal item={editing} onClose={() => setEditing(null)} /> : null}
    </Screen>
  );
}

/** Thẻ lối tắt (.ag a): ô icon xanh nhạt, tên, dòng phụ. */
function Tile({
  icon,
  title,
  sub,
  onPress,
}: {
  icon: IconName;
  title: string;
  sub: string;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [st.tile, pressed && { backgroundColor: color.primarySoft }]}
    >
      <View style={st.tileIcon}>
        <Icon name={icon} size={20} strokeWidth={2} color={color.primary} />
      </View>
      <View style={st.tileText}>
        <Text style={st.tileTitle}>{title}</Text>
        <Text style={st.muted}>{sub}</Text>
      </View>
    </Pressable>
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
      {
        onError: (e) =>
          setError(fieldErrors(e).minQty ?? firstError(fieldErrors(e)) ?? loginErrorText(e)),
        onSuccess: onClose,
      },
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

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[2] },
  half: { flex: 1 },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: space[2] },
  tile: {
    flexBasis: '48%',
    flexGrow: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minHeight: 60,
    paddingHorizontal: space[3],
    paddingVertical: 10,
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    ...cardShadow,
  },
  tileIcon: {
    width: 36,
    height: 36,
    borderRadius: radius.md,
    backgroundColor: color.primarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  tileText: { flex: 1, gap: 1 },
  tileTitle: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  muted: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  list: { paddingVertical: space[1], gap: 0 },
  item: { gap: 5, paddingVertical: 10 },
  itemLine: { borderTopWidth: 1, borderTopColor: color.divider },
  itemHead: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  itemName: { flex: 1, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  itemSub: { flexDirection: 'row', justifyContent: 'space-between', gap: space[2] },
  qty: { fontSize: fontSize.caption, color: color.text, fontFamily: fonts.bold },
  track: { height: 6, borderRadius: 3, backgroundColor: color.divider, overflow: 'hidden' },
  fill: { height: 6, borderRadius: 3, backgroundColor: color.primary },
  fillLow: { backgroundColor: color.danger },
});
