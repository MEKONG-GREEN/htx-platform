import { router, Stack, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { SignaturePad, type Strokes } from '@/components/SignaturePad';
import { Badge, Check } from '@/components/production';
import {
  AppBar,
  Card,
  ErrorBanner,
  KV,
  LinkButton,
  LoadError,
  Loading,
  Screen,
  Strip,
  fonts,
} from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';
import { useContract, useSignContract } from '@/hooks/useSales';
import { fieldErrors, firstError } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { money, qty } from '@/logic/inventory';
import { unitPrice } from '@/logic/money';
import { canWrite, isManager } from '@/logic/production';
import { hasSignature } from '@/logic/sales';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Ký hợp đồng (KyHopDong, FN-21 B4): Quản lý HTX ký bằng ngón tay và tích đồng ý điều khoản (BR-07); bên mua ký qua
 * link trong email. Đủ 2 chữ ký thì Đã ký ngay (AC-02).
 */
export default function KyHopDong() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useContract(id);
  const sign = useSignContract();
  const [strokes, setStrokes] = useState<Strokes>([]);
  const [agreed, setAgreed] = useState(false);
  const [drawing, setDrawing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const c = q.data;
  const manager = isManager(home.data);
  const sellerSigned = !!c.sellerSignedAt;
  const canSign = manager && !sellerSigned && c.status === 'pending';
  const rows: [string, string][] = [[vi.sign.buyer, c.buyerName]];
  if (c.distributorName) rows.push([vi.sign.distributor, c.distributorName]);
  rows.push([
    vi.sign.goods,
    vi.sign.goodsValue(c.productName, qty(c.qty), c.unit, unitPrice(c.price, c.priceUnit)),
  ]);
  rows.push([vi.sign.value, money(c.amount)]);

  const submit = () => {
    setError(null);
    sign.mutate(
      { id: c.id, body: { signature: { strokes }, agreed } },
      {
        onError: (e) => {
          const f = fieldErrors(e);
          setError(f.signature ?? f.agreed ?? firstError(f) ?? loginErrorText(e));
        },
        onSuccess: (r) => {
          if (r.status === 'queued') setQueued(r.reason);
          else router.replace({ pathname: '/KyHopDongXong', params: { id: c.id } });
        },
      },
    );
  };

  return (
    <Screen
      scrollEnabled={!drawing}
      bar={<AppBar title={vi.sign.title(c.code)} sub={vi.sign.sub} />}
      footer={
        canSign ? (
          <View style={st.foot}>
            <View style={{ flex: 1 }}>
              <Button
                title={vi.sign.confirm}
                onPress={submit}
                loading={sign.isPending}
                disabled={!hasSignature(strokes) || !agreed || queued !== null}
              />
            </View>
          </View>
        ) : undefined
      }
    >
      {/* Màn ký cố định: tắt vuốt cạnh màn hình để quay lại trang trước (iOS), tránh lỡ tay rời màn khi đang ký.
          Nút quay lại trên thanh tiêu đề và phím Back của Android vẫn dùng được. */}
      <Stack.Screen options={{ gestureEnabled: false, fullScreenGestureEnabled: false }} />
      {error ? <ErrorBanner text={error} /> : null}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {!manager ? <Strip text={vi.sign.managerOnly} /> : null}
      <KV rows={rows} />
      <Card style={st.block}>
        <View style={st.head}>
          <Text style={st.headText}>{vi.sign.seller(home.data?.htxName ?? '')}</Text>
          <Badge
            text={sellerSigned ? vi.sign.signed : vi.sign.notSigned}
            tone={sellerSigned ? 'ok' : 'neutral'}
          />
        </View>
        {canSign ? (
          <>
            <View style={st.pad}>
              <SignaturePad strokes={strokes} onChange={setStrokes} onDrawing={setDrawing} />
            </View>
            <View style={st.padRow}>
              <Text style={[st.signer, { flex: 1 }]}>
                {vi.sign.signer(home.data?.fullName ?? '')}
              </Text>
              {strokes.length > 0 ? (
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={vi.sign.clearSignature}
                  onPress={() => setStrokes([])}
                  disabled={sign.isPending}
                  style={st.clear}
                >
                  <Text style={st.clearText}>{vi.sign.clearSignature}</Text>
                </Pressable>
              ) : null}
            </View>
            <Check label={vi.sign.agree} checked={agreed} onPress={() => setAgreed((v) => !v)} />
          </>
        ) : sellerSigned && c.sellerSignerName ? (
          <Text style={st.muted}>{vi.sign.signer(c.sellerSignerName)}</Text>
        ) : null}
      </Card>
      <Card style={st.block}>
        <View style={st.head}>
          <Text style={st.headText}>{vi.sign.buyerBlock(c.buyerName)}</Text>
          <Badge
            text={c.buyerSignedAt ? vi.sign.signed : vi.sign.linkSent}
            tone={c.buyerSignedAt ? 'ok' : 'info'}
          />
        </View>
        <Text style={st.muted}>
          {c.buyerSignedAt && c.buyerSignerName
            ? c.buyerSignerName
            : vi.sign.buyerNote(c.buyerContact ?? null, c.buyerEmail)}
        </Text>
      </Card>
      {canWrite(home.data?.modules, 'sales') && c.status === 'pending' ? (
        <LinkButton
          title={vi.contract.editTitle(c.code)}
          onPress={() => router.push({ pathname: '/SuaDonBan', params: { id: c.id } })}
        />
      ) : null}
    </Screen>
  );
}

const st = StyleSheet.create({
  foot: { flexDirection: 'row', gap: space[3] },
  block: { gap: space[2], paddingVertical: space[3] },
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space[2],
  },
  headText: { flex: 1, fontSize: 15, color: color.text, fontFamily: fonts.bold },
  pad: { borderRadius: radius.md, overflow: 'hidden' },
  padRow: { flexDirection: 'row', alignItems: 'center', gap: space[2] },
  clear: {
    minHeight: size.touchTarget,
    paddingHorizontal: space[3],
    borderWidth: 1,
    borderColor: color.primary,
    borderRadius: radius.md,
    justifyContent: 'center',
  },
  clearText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
  signer: { fontSize: fontSize.caption, color: color.textDisabled, fontFamily: fonts.regular },
  muted: {
    fontSize: fontSize.caption,
    lineHeight: 18,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
});
