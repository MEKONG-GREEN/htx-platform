import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Text, View } from 'react-native';
import { ApiClientError, type QrContract } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import {
  GhostButton,
  AppBar,
  Card,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
} from '@/components/ui';
import { Badge, s } from '@/components/production';
import { useHome } from '@/hooks/usePlatform';
import { useCreateQr, useQrList } from '@/hooks/useSales';
import { loginErrorText } from '@/logic/auth';
import { qty } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';

/**
 * Xác thực QR (DSLoQR, FN-22 B1–B2): thẻ theo hợp đồng; Tạo QR chỉ khi đã ký đủ 2 bên (AC-01), Tạo lại QR làm mã cũ
 * hết hiệu lực ngay (BR-01). Trạng thái lỗi LoQRLoi: banner và viền đỏ thẻ.
 */
export default function DSLoQR() {
  const home = useHome();
  const list = useQrList();
  const create = useCreateQr();
  const [failed, setFailed] = useState<{ id: string; text: string } | null>(null);
  const write = canWrite(home.data?.modules, 'qr');

  const make = (c: QrContract) =>
    create.mutate(
      { contractId: c.contractId },
      {
        onError: (e) =>
          setFailed({
            id: c.contractId,
            text:
              e instanceof ApiClientError && e.code === 'CONTRACT_NOT_SIGNED'
                ? vi.qr.errNotSigned(c.contractCode)
                : loginErrorText(e),
          }),
        onSuccess: (r) => {
          setFailed(null);
          if (r.status === 'sent') {
            router.push({ pathname: '/LoQRXong', params: { id: c.contractId } });
          }
        },
      },
    );
  const ask = (c: QrContract) =>
    c.qrCode
      ? Alert.alert(vi.qr.recreateTitle, vi.qr.recreateNote, [
          { text: vi.common.cancel, style: 'cancel' },
          { text: vi.qr.recreate, onPress: () => make(c) },
        ])
      : make(c);

  return (
    <Screen bar={<AppBar title={vi.qr.listTitle} sub={vi.qr.listSub} />}>
      {failed ? <ErrorBanner title={vi.qr.errTitle} text={failed.text} /> : null}
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.length === 0 ? <Empty text={vi.qr.empty} /> : null}
      {list.data?.map((c) => (
        <Card
          key={c.contractId}
          style={[
            { gap: space[2] },
            failed?.id === c.contractId ? { borderWidth: 1, borderColor: color.danger } : null,
          ]}
        >
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            <Text style={[s.checkLabel, { flex: 1 }]}>
              {vi.qr.rowTitle(c.contractCode, c.buyerName)}
            </Text>
            <Badge
              text={vi.contract.status[c.contractStatus]}
              tone={c.signed ? 'ok' : c.contractStatus === 'pending' ? 'danger' : 'neutral'}
            />
          </View>
          <Text style={s.muted}>
            {vi.qr.rowSub(c.productName, qty(c.qty), c.unit, c.distributorName ?? null)}
          </Text>
          <Text style={s.strong}>
            {!c.signed && !c.qrCode
              ? vi.qr.needSign
              : c.qrCode && c.qrCreatedAt
                ? vi.qr.created(dm(c.qrCreatedAt.slice(0, 10)))
                : vi.qr.none}
          </Text>
          <View style={[s.row, { gap: space[2] }]}>
            {c.qrCode ? (
              <View style={{ flex: 1 }}>
                <GhostButton
                  small
                  title={vi.qr.view}
                  onPress={() => router.push({ pathname: '/TemQR', params: { id: c.contractId } })}
                />
              </View>
            ) : null}
            {write && (c.signed || c.qrCode) ? (
              <View style={{ flex: 1 }}>
                <GhostButton
                  small
                  title={c.qrCode ? vi.qr.recreate : vi.qr.create}
                  onPress={() => ask(c)}
                />
              </View>
            ) : null}
          </View>
        </Card>
      ))}
    </Screen>
  );
}
