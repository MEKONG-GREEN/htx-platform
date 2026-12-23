import { router } from 'expo-router';
import { useState } from 'react';
import { Alert, Pressable, StyleSheet, Text, View } from 'react-native';
import { ApiClientError, type QrContract } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Badge } from '@/components/production';
import {
  AppBar,
  Empty,
  ErrorBanner,
  LoadError,
  Loading,
  Screen,
  Strip,
  cardShadow,
  fonts,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useCreateQr, useQrList } from '@/hooks/useSales';
import { loginErrorText } from '@/logic/auth';
import { qty } from '@/logic/inventory';
import { canWrite, dm } from '@/logic/production';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Xác thực QR (DSLoQR, FN-22 B1–B2): thẻ theo hợp đồng; Tạo QR chỉ khi đã ký đủ 2 bên (AC-01), Tạo lại QR làm mã cũ
 * hết hiệu lực ngay (BR-01). Trạng thái lỗi LoQRLoi: banner và viền đỏ thẻ.
 */
export default function DSLoQR() {
  const home = useHome();
  const list = useQrList();
  const create = useCreateQr();
  const [failed, setFailed] = useState<{ id: string; text: string } | null>(null);
  // Mất mạng: yêu cầu tạo QR nằm trong hàng đợi, mã cũ vẫn dùng đến khi gửi được.
  const [queued, setQueued] = useState<QueuedReason | null>(null);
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
          setQueued(r.status === 'queued' ? r.reason : null);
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
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {list.isPending ? <Loading /> : null}
      {list.isError ? <LoadError onRetry={() => void list.refetch()} /> : null}
      {list.data?.length === 0 ? <Empty text={vi.qr.empty} /> : null}
      {list.data?.map((c) => (
        <View key={c.contractId} style={[st.card, failed?.id === c.contractId ? st.cardBad : null]}>
          <View style={st.head}>
            <Text style={st.title}>{vi.qr.rowTitle(c.contractCode, c.buyerName)}</Text>
            <Badge
              text={vi.contract.status[c.contractStatus]}
              tone={c.signed ? 'ok' : c.contractStatus === 'pending' ? 'danger' : 'neutral'}
            />
          </View>
          <Text style={st.sub}>
            {vi.qr.rowSub(c.productName, qty(c.qty), c.unit, c.distributorName ?? null)}
          </Text>
          <View style={st.foot}>
            <Text style={st.info}>
              {!c.signed && !c.qrCode
                ? vi.qr.needSign
                : c.qrCode && c.qrCreatedAt
                  ? vi.qr.created(dm(c.qrCreatedAt.slice(0, 10)))
                  : vi.qr.none}
            </Text>
            {c.qrCode ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => router.push({ pathname: '/TemQR', params: { id: c.contractId } })}
                style={({ pressed }) => [st.view, pressed && st.pressed]}
              >
                <Text style={st.viewText}>{vi.qr.view}</Text>
              </Pressable>
            ) : null}
            {write ? <QrButton c={c} onPress={() => ask(c)} /> : null}
          </View>
        </View>
      ))}
    </Screen>
  );
}

/** Nút Tạo QR (đặc xanh) / Tạo lại QR (viền xanh) / chưa ký đủ (xám, không bấm được). */
function QrButton({ c, onPress }: { c: QrContract; onPress: () => void }) {
  const off = !c.signed && !c.qrCode;
  const re = !!c.qrCode;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: off }}
      disabled={off}
      onPress={onPress}
      style={({ pressed }) => [
        st.qb,
        off ? st.qbOff : re ? st.qbRe : st.qbNew,
        pressed && st.pressed,
      ]}
    >
      <Text style={[st.qbText, off ? st.qbTextOff : re ? st.qbTextRe : st.qbTextNew]}>
        {re ? vi.qr.recreate : vi.qr.create}
      </Text>
    </Pressable>
  );
}

const st = StyleSheet.create({
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    paddingVertical: space[3],
    paddingHorizontal: 14,
    gap: space[2],
    borderWidth: 2,
    borderColor: 'transparent',
    ...cardShadow,
  },
  cardBad: { borderColor: color.danger },
  head: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    justifyContent: 'space-between',
    gap: space[2],
  },
  title: { flex: 1, fontSize: 15, lineHeight: 20, color: color.text, fontFamily: fonts.bold },
  sub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  foot: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingTop: space[2],
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  info: { flex: 1, fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  view: {
    minHeight: size.touchTarget,
    paddingHorizontal: space[3],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    justifyContent: 'center',
  },
  viewText: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
  qb: {
    minHeight: size.touchTarget,
    paddingHorizontal: 14,
    borderRadius: radius.md,
    justifyContent: 'center',
  },
  qbNew: { backgroundColor: color.primary },
  qbRe: { backgroundColor: color.surface, borderWidth: 1.5, borderColor: color.primary },
  qbOff: { backgroundColor: color.neutralSoft },
  qbText: { fontSize: fontSize.small, fontFamily: fonts.bold },
  qbTextNew: { color: color.textOnPrimary },
  qbTextRe: { color: color.primary },
  qbTextOff: { color: color.textDisabled },
  pressed: { opacity: 0.8 },
});
