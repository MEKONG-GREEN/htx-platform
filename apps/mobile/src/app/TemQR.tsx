import { useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Linking, Text, View } from 'react-native';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { QrCode } from '@/components/QrCode';
import { s } from '@/components/production';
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
} from '@/components/ui';
import { useQrLabel } from '@/hooks/useSales';
import { printLabel } from '@/lib/printLabel';
import { loginErrorText } from '@/logic/auth';
import { qty } from '@/logic/inventory';
import { dmy, seasonName } from '@/logic/production';

/** Tem QR (TemQR, FN-22 B3–B4): tem, số lượt quét (BR-03), thông tin in trên mã, Xem trang quét, In tem QR. */
export default function TemQR() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const q = useQrLabel(id);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const l = q.data;
  const rows: [string, string][] = [
    [vi.qr.product, `${l.productName} · ${qty(l.qty)} ${l.unit}`],
    [vi.qr.origin, vi.qr.originProcess(seasonName(l.seasonKind, l.seasonYear), l.processCode)],
  ];
  if (l.harvestFrom) {
    rows.push([
      vi.qr.harvest,
      l.harvestTo && l.harvestTo !== l.harvestFrom
        ? vi.contract.deliverValue(dmy(l.harvestFrom).slice(0, 5), dmy(l.harvestTo))
        : dmy(l.harvestFrom),
    ]);
  }
  rows.push([vi.qr.supplier, vi.qr.supplierValue(l.htxName, l.registrationNo)]);
  rows.push([
    vi.qr.area,
    vi.qr.areaValue(
      l.address ?? null,
      formatArea(l.areaHa),
      l.lat && l.lng ? `${l.lat}, ${l.lng}` : null,
    ),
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
        <View style={[s.row, { gap: space[2] }]}>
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
      <Card style={{ alignItems: 'center', gap: space[2] }}>
        <QrCode value={l.url} size={200} />
        <Text style={s.checkLabel}>{vi.qr.labelProduct(l.productName, l.htxName)}</Text>
        <Text style={s.strong}>{vi.qr.labelCode(l.code)}</Text>
        <Text style={s.muted}>{vi.qr.labelScan}</Text>
      </Card>
      <SectionLabel text={vi.qr.printed} />
      <KV rows={rows} />
    </Screen>
  );
}
