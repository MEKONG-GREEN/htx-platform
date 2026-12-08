import { router, useLocalSearchParams } from 'expo-router';
import * as Crypto from 'expo-crypto';
import { useState } from 'react';
import { Linking, Modal, Pressable, Text, View } from 'react-native';
import type { DebtItem } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { Badge, s } from '@/components/production';
import {
  AppBar,
  ErrorBanner,
  GhostButton,
  KV,
  LoadError,
  Loading,
  Screen,
  SectionLabel,
} from '@/components/ui';
import { useStaffDebt, usePay } from '@/hooks/useInventory';
import { useHome } from '@/hooks/usePlatform';
import { useStaff } from '@/hooks/useStaff';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { canPay, money, parseMoney } from '@/logic/inventory';
import { canWrite, dmy, seasonName, todayVn } from '@/logic/production';

/**
 * Chi tiết Cán bộ HTX (FN-13 B5): SĐT, CCCD đầy đủ (máy chủ ghi nhật ký truy cập), thửa, tổ, kế hoạch; Gọi, Nhắn tin mở
 * app của máy; công nợ vật tư với "Ghi đã thu" (G5-06).
 */
export default function ChiTietHo() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const home = useHome();
  const q = useStaff(id);
  const stockAccess =
    home.data?.modules.some((m) => m.module === 'inventory' && m.enabled) ?? false;
  const debt = useStaffDebt(id, stockAccess);
  const [paying, setPaying] = useState<DebtItem | null>(null);
  if (q.isPending) return <Loading />;
  if (q.isError) return <LoadError onRetry={() => void q.refetch()} />;
  const p = q.data;
  const write = canWrite(home.data?.modules, 'staff');
  const area = [
    p.cropAreaHa ? formatArea(p.cropAreaHa) : null,
    p.hamlet,
    ...p.parcels.map((x) => x.code),
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <Screen
      bar={
        <AppBar
          title={p.fullName}
          sub={p.phone ? vi.staff.contactLine(p.contactPerson ?? p.fullName, p.phone) : p.code}
        />
      }
    >
      <View style={[s.row, { gap: space[2], flexWrap: 'wrap' }]}>
        <Badge
          text={p.status === 'active' ? vi.staff.active : vi.staff.inactive}
          tone={p.status === 'active' ? 'ok' : 'neutral'}
        />
      </View>
      <View style={[s.row, { gap: space[2] }]}>
        {p.phone ? (
          <>
            <GhostButton
              small
              title={vi.staff.call}
              onPress={() => void Linking.openURL(`tel:${p.phone}`)}
            />
            <GhostButton
              small
              title={vi.staff.sms}
              onPress={() => void Linking.openURL(`sms:${p.phone}`)}
            />
          </>
        ) : null}
        {write ? (
          <GhostButton
            small
            title={vi.staff.edit}
            onPress={() => router.push({ pathname: '/SuaHo', params: { id: p.id } })}
          />
        ) : null}
      </View>
      <KV
        rows={[
          [vi.staff.kvCode, p.code],
          [vi.staff.nationalId, p.nationalId ?? ''],
          [vi.staff.kvArea, area || vi.staff.parcelsNone],
          [
            vi.staff.kvPlans,
            p.plans
              .map(
                (x) => `${x.cropName} ${x.varietyName} · ${seasonName(x.seasonKind, x.seasonYear)}`,
              )
              .join('\n') || '-',
          ],
          [vi.staff.kvTeams, p.teams.map((t) => t.name).join(', ') || '-'],
          [
            vi.staff.joinedOn,
            vi.staff.kvJoined(p.joinedOn ? dmy(p.joinedOn) : null, p.seasonCount),
          ],
          [vi.staff.kvAccount, p.hasAccount ? vi.staff.hasAccount : vi.staff.noAccount],
        ]}
      />
      {stockAccess ? (
        <>
          <SectionLabel text={vi.staff.debts} />
          {debt.data ? (
            <>
              <Text style={s.strong}>
                {debt.data.items.length === 0
                  ? vi.staff.noDebt
                  : vi.staff.debtLeft(money(debt.data.remaining))}
              </Text>
              {debt.data.items.map((d) => (
                <View key={d.id} style={[s.item, { gap: space[1] }]}>
                  <Text style={s.checkLabel}>
                    {vi.staff.debtRow(d.code, dmy(d.issuedOn), money(d.total))}
                  </Text>
                  <Text style={s.muted}>
                    {vi.staff.debtPaid(money(d.paid), money(d.remaining))}
                  </Text>
                  {canWrite(home.data?.modules, d.kind === 'service' ? 'service' : 'inventory') ? (
                    <GhostButton small title={vi.staff.pay} onPress={() => setPaying(d)} />
                  ) : null}
                </View>
              ))}
            </>
          ) : debt.isError ? (
            <GhostButton small title={vi.common.retry} onPress={() => void debt.refetch()} />
          ) : (
            <Loading />
          )}
        </>
      ) : null}
      {paying ? <PayModal item={paying} onClose={() => setPaying(null)} /> : null}
    </Screen>
  );
}

/** Ghi đã thu cho một phiếu bán ghi nợ: thu đủ hoặc một phần (G5-06). */
function PayModal({ item, onClose }: { item: DebtItem; onClose: () => void }) {
  const pay = usePay();
  const [id] = useState(() => Crypto.randomUUID());
  const [amount, setAmount] = useState(item.remaining);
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
        body: { id, amount: (parseMoney(amount) ?? 0n).toString(), paidOn: todayVn() },
      },
      {
        onError: (e) => setError(fieldErrors(e).amount ?? loginErrorText(e)),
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
          onChangeText={setAmount}
          hint={vi.staff.payAll(money(item.remaining))}
        />
        <Pressable accessibilityRole="button" onPress={() => setAmount(item.remaining)}>
          <Text style={s.muted}>
            {vi.staff.payDate}: {dmy(todayVn())}
          </Text>
        </Pressable>
        <Button title={vi.staff.paySave} onPress={save} loading={pay.isPending} />
      </View>
    </Modal>
  );
}
