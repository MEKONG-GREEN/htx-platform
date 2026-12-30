import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Linking, StyleSheet, Text, View } from 'react-native';
import { formatNumber, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { QrCode } from '@/components/QrCode';
import {
  AppBar,
  Card,
  ErrorBanner,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
  fonts,
} from '@/components/ui';
import { useQrLabel } from '@/hooks/useSales';
import { printLabel } from '@/lib/printLabel';
import { loginErrorText } from '@/logic/auth';
import { qty } from '@/logic/inventory';
import { dmy, seasonName } from '@/logic/production';
import { planAmount } from '@/logic/report';

/** Tem QR (TemQR, FN-22 B3–B4): tem, số lượt quét (BR-03), thông tin in trên mã, Xem trang quét, In tem QR. */
export default function TemQR() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useQrLabel(id);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const l = q.data;
  const rows: [string, string][] = [
    [vi.qr.product, `${l.productName} · ${qty(l.qty)} ${l.unit}`],
    [vi.qr.origin, vi.qr.originProcess(seasonName(l.seasonKind, l.seasonYear), l.processCode)],
  ];
  const herd = l.kind === 'livestock';
  if (l.harvestFrom) {
    rows.push([
      herd ? vi.qr.herdOut : vi.qr.harvest,
      l.harvestTo && l.harvestTo !== l.harvestFrom
        ? vi.contract.deliverValue(dmy(l.harvestFrom).slice(0, 5), dmy(l.harvestTo))
        : dmy(l.harvestFrom),
    ]);
  }
  rows.push([vi.qr.supplier, vi.qr.supplierValue(l.htxName, l.registrationNo)]);
  rows.push([
    herd ? vi.qr.herdArea : vi.qr.area,
    vi.qr.areaValue(l.address ?? null, planAmount(l), l.lat && l.lng ? `${l.lat}, ${l.lng}` : null),
  ]);
  rows.push([vi.qr.buyer, l.buyerName]);
  if (l.distributorName) rows.push([vi.qr.distributor, l.distributorName]);
  const print = async () => {
    setBusy(true);
    setError(null);
    try {
      await printLabel(l);
    } catch (e) {
      setError(loginErrorText(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Screen
      bar={
        <AppBar
          title={vi.qr.labelTitle(l.contractCode)}
          sub={vi.qr.labelSub(dmy(l.createdAt.slice(0, 10)), formatNumber(l.scanCount))}
        />
      }
      footer={
        <View style={st.foot}>
          <View style={{ flex: 1 }}>
            <GhostButton title={vi.qr.openPage} onPress={() => void Linking.openURL(l.url)} />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.qr.print} onPress={() => void print()} loading={busy} />
          </View>
        </View>
      }
    >
      {error ? <ErrorBanner text={error} /> : null}
      <Card style={st.tem}>
        <View style={st.qr} accessibilityRole="image" accessibilityLabel={vi.qr.labelCode(l.code)}>
          <QrCode value={l.url} size={136} />
        </View>
        <View style={st.temText}>
          <Text style={st.temTitle}>{vi.qr.labelProduct(l.productName, l.htxName)}</Text>
          <Text style={st.temSub}>{vi.qr.labelCode(l.code)}</Text>
          <Text style={st.temSub}>{vi.qr.labelScan}</Text>
        </View>
      </Card>
      <SectionLabel text={vi.qr.printed} />
      <KV rows={rows} />
    </Screen>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  tem: { flexDirection: 'row', alignItems: 'center', gap: space[3], padding: space[3] },
  qr: {
    padding: 6,
    borderWidth: 1,
    borderColor: color.divider,
    borderRadius: radius.sm,
    backgroundColor: color.surface,
  },
  temText: { flex: 1, minWidth: 0, gap: 3 },
  temTitle: { fontSize: 15, lineHeight: 20, color: color.text, fontFamily: fonts.bold },
  temSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
});
