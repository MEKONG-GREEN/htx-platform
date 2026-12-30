import { router, useLocalSearchParams } from 'expo-router';
import * as Crypto from 'expo-crypto';
import { useState } from 'react';
import { Linking, Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import type { DebtItem } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, s } from '@/components/production';
import { Icon, type IconName } from '@/components/icons';
import {
  AppBar,
  Card,
  ErrorBanner,
  fonts,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
} from '@/components/ui';
import { useStaffDebt, usePay } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { useStaff } from '@/hooks/useStaff';
import { fieldErrors, firstError } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canPay } from '@/logic/inventory';
import { groupMoneyInput, money, moneyValue } from '@/logic/money';
import { canWrite, dmy, seasonName, todayVn } from '@/logic/production';
import { householdTitle, qrLotsText } from '@/logic/staff';

/**
 * Chi tiết nông hộ (FN-13 B5) theo thiết kế ChiTietHo: tiêu đề "Hộ <tên>" + "Liên hệ: … · SĐT"; Gọi, Nhắn tin, Sửa; thẻ
 * Diện tích, Cây trồng, Vào HTX; thẻ dòng Công nợ vật tư, dịch vụ (mở danh sách phiếu với "Ghi đã thu", G5-06) và Lô
 * truy xuất có hộ (mở DSLoQR). Đổi 09/12: bỏ Tổ và thửa phụ trách; trạng thái chỉ hiện khi Ngừng tham gia.
 */
export default function ChiTietHo() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useStaff(id);
  const stockAccess =
    home.data?.modules.some((m) => m.module === 'inventory' && m.enabled) ?? false;
  const qrAccess = home.data?.modules.some((m) => m.module === 'qr' && m.enabled) ?? false;
  const debt = useStaffDebt(id, stockAccess);
  const [paying, setPaying] = useState<DebtItem | null>(null);
  const [debtOpen, setDebtOpen] = useState(false);
  if (q.isPending) return <Loading />;
  if (q.isLoadingError) return <LoadError onRetry={() => void q.refetch()} />;
  const p = q.data;
  const write = canWrite(home.data?.modules, 'staff');
  const area = [p.cropAreaHa ? formatArea(p.cropAreaHa) : null, p.hamlet]
    .filter(Boolean)
    .join(' · ');
  const crops = p.plans
    .map((x) => vi.staff.kvPlan(x.cropName, seasonName(x.seasonKind, x.seasonYear)))
    .join('\n');
  // Gọi, Nhắn tin luôn hiện như thiết kế; hồ sơ chưa có SĐT thì làm mờ, không bấm được.
  const phone = p.phone ?? null;
  const actions: {
    key: string;
    icon: IconName;
    title: string;
    disabled?: boolean;
    onPress: () => void;
  }[] = [
    {
      key: 'call',
      icon: 'phone',
      title: vi.staff.call,
      disabled: !phone,
      onPress: () => void Linking.openURL(`tel:${phone ?? ''}`),
    },
    {
      key: 'sms',
      icon: 'message',
      title: vi.staff.sms,
      disabled: !phone,
      onPress: () => void Linking.openURL(`sms:${phone ?? ''}`),
    },
    ...(write
      ? [
          {
            key: 'edit',
            icon: 'edit' as const,
            title: vi.staff.edit,
            onPress: () => router.push({ pathname: '/SuaHo', params: { id: p.id } }),
          },
        ]
      : []),
  ];
  const head = (
    <View style={styles.head}>
      <AppBar
        title={householdTitle(p.fullName)}
        sub={vi.staff.contactLine(p.contactPerson ?? p.fullName, phone ?? vi.staff.noPhone)}
        right={
          p.status === 'active' ? undefined : (
            <View style={styles.badge}>
              <Badge text={vi.staff.inactive} tone="neutral" />
            </View>
          )
        }
      />
      <View style={styles.acts}>
        {actions.map((a) => (
          <Pressable
            key={a.key}
            accessibilityRole="button"
            accessibilityState={{ disabled: a.disabled ?? false }}
            disabled={a.disabled}
            onPress={a.onPress}
            style={({ pressed }) => [styles.act, pressed && styles.actPressed]}
          >
            <Icon
              name={a.icon}
              size={18}
              strokeWidth={2}
              color={a.disabled ? color.textMuted : color.primary}
            />
            <Text style={[styles.actText, a.disabled && styles.actOff]}>{a.title}</Text>
          </Pressable>
        ))}
      </View>
    </View>
  );
  return (
    <Screen bar={head}>
      <KV
        rows={[
          [vi.staff.kvArea, area || '-'],
          [vi.staff.kvPlans, crops || '-'],
          [
            vi.staff.kvJoinedLabel,
            // dd/MM/yyyy -> MM/yyyy như thiết kế.
            vi.staff.kvJoined(p.joinedOn ? dmy(p.joinedOn).slice(3) : null, p.seasonCount),
          ],
        ]}
      />
      {stockAccess || qrAccess ? (
        <Card style={styles.list}>
          {stockAccess ? (
            <>
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ expanded: debtOpen }}
                onPress={() => setDebtOpen((v) => !v)}
                style={styles.lkRow}
              >
                <View style={styles.lkText}>
                  <Text style={styles.lkTitle}>{vi.staff.debts}</Text>
                  {debt.data ? (
                    <Text style={styles.lkSub}>
                      {debt.data.items.length === 0
                        ? vi.staff.noDebt
                        : vi.staff.debtLeft(money(debt.data.remaining))}
                    </Text>
                  ) : null}
                </View>
                <Text style={[styles.chev, (debt.data?.items.length ?? 0) > 0 && styles.owed]}>
                  {debtOpen ? '⌄' : '›'}
                </Text>
              </Pressable>
              {!debtOpen ? null : debt.data ? (
                debt.data.items.map((d) => (
                  <View key={d.id} style={[styles.lk, styles.lkLine]}>
                    <Text style={styles.rowTitle}>
                      {vi.staff.debtRow(d.code, dmy(d.issuedOn), money(d.total))}
                    </Text>
                    <Text style={styles.lkSub}>
                      {vi.staff.debtPaid(money(d.paid), money(d.remaining))}
                    </Text>
                    {canWrite(
                      home.data?.modules,
                      d.kind === 'service' ? 'service' : 'inventory',
                    ) ? (
                      <View style={styles.payBtn}>
                        <GhostButton small title={vi.staff.pay} onPress={() => setPaying(d)} />
                      </View>
                    ) : null}
                  </View>
                ))
              ) : debt.isError ? (
                <View style={[styles.lk, styles.lkLine]}>
                  <GhostButton small title={vi.common.retry} onPress={() => void debt.refetch()} />
                </View>
              ) : (
                <Loading />
              )}
            </>
          ) : null}
          {qrAccess ? (
            <Pressable
              accessibilityRole="link"
              onPress={() => router.push('/DSLoQR')}
              style={[styles.lkRow, stockAccess && styles.lkLine]}
            >
              <View style={styles.lkText}>
                <Text style={styles.lkTitle}>{vi.staff.qrLots}</Text>
                <Text style={styles.lkSub}>{qrLotsText(p.qrLots)}</Text>
              </View>
              <Text style={styles.chev}>›</Text>
            </Pressable>
          ) : null}
        </Card>
      ) : null}
      {paying ? <PayModal item={paying} onClose={() => setPaying(null)} /> : null}
    </Screen>
  );
}

/** Ghi đã thu cho một phiếu bán ghi nợ: thu đủ hoặc một phần (G5-06). */
function PayModal({ item, onClose }: { item: DebtItem; onClose: () => void }) {
  const pay = usePay();
  const [id] = useState(() => Crypto.randomUUID());
  const [amount, setAmount] = useState(() => groupMoneyInput(item.remaining));
  const [error, setError] = useState<string | null>(null);
  const save = () => {
    if (!canPay(item.remaining, amount)) {
      setError(vi.staff.err.amount);
      return;
    }
    pay.mutate(
      {
        kind: item.kind,
        id: item.id,
        body: { id, amount: moneyValue(amount), paidOn: todayVn() },
      },
      {
        onError: (e) =>
          setError(fieldErrors(e).amount ?? firstError(fieldErrors(e)) ?? loginErrorText(e)),
        onSuccess: onClose,
      },
    );
  };
  return (
    <Modal visible animationType="slide" onRequestClose={onClose}>
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar title={vi.staff.payTitle} sub={item.code} onBack={onClose} />
        {error ? <ErrorBanner text={error} /> : null}
        <TextField
          label={vi.staff.payAmount}
          keyboardType="number-pad"
          value={amount}
          onChangeText={(t) => setAmount(groupMoneyInput(t))}
          hint={vi.staff.payAll(money(item.remaining))}
        />
        <Pressable
          accessibilityRole="button"
          onPress={() => setAmount(groupMoneyInput(item.remaining))}
        >
          <Text style={s.muted}>
            {vi.staff.payDate}: {dmy(todayVn())}
          </Text>
        </Pressable>
        <Button title={vi.staff.paySave} onPress={save} loading={pay.isPending} />
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  head: { backgroundColor: color.surface },
  badge: { paddingRight: space[2] },
  acts: {
    flexDirection: 'row',
    gap: space[2],
    paddingHorizontal: space[4],
    paddingBottom: space[3],
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  act: {
    flex: 1,
    minHeight: size.touchTarget,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 6,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surface,
  },
  actPressed: { backgroundColor: color.primarySoft },
  actText: { fontSize: 15, color: color.primary, fontFamily: fonts.bold },
  actOff: { color: color.textMuted },
  list: { gap: 0, paddingVertical: space[1] },
  lkRow: {
    minHeight: 56,
    paddingVertical: space[2],
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[3],
  },
  lkText: { flex: 1, gap: 2 },
  chev: { fontSize: fontSize.title, color: color.textMuted, fontFamily: fonts.bold },
  lk: { minHeight: 56, paddingVertical: space[2], justifyContent: 'center', gap: 2 },
  lkLine: { borderTopWidth: 1, borderTopColor: color.divider },
  lkTitle: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  rowTitle: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  lkSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  owed: { color: color.danger, fontFamily: fonts.bold },
  payBtn: { alignSelf: 'flex-start', marginTop: space[1] },
});
