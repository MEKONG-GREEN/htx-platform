import * as Crypto from 'expo-crypto';
import { useState } from 'react';
import { Modal, StyleSheet, Text, View } from 'react-native';
import type { Contract } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { AppBar, Card, ErrorBanner, GhostButton, Strip, fonts } from '@/components/ui';
import { useContractPayment } from '@/hooks/useReport';
import { fieldErrors, firstError } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { groupMoneyInput, money, parseMoney } from '@/logic/money';
import { dmy, todayVn } from '@/logic/production';
import { contractRemaining } from '@/logic/report';
import { queuedText, type QueuedReason } from '@/logic/outbox';

/**
 * Tiền khách đã trả của hợp đồng đã ký / hoàn thành (G8-15): Đã thu, Khách còn nợ = giá trị − đã thu, các lần thu và
 * nút "Ghi đã thu" (số tiền, ngày thu hôm nay); ghi qua outbox với Idempotency-Key.
 */
export function ContractPayments({ contract }: { contract: Contract }) {
  const [open, setOpen] = useState(false);
  const [queued, setQueued] = useState<QueuedReason | null>(null);
  const remaining = contractRemaining(contract);
  return (
    <Card style={st.card}>
      <Text style={st.title}>{vi.contractPay.title}</Text>
      <View style={st.row}>
        <Text style={st.key}>{vi.contractPay.paid}</Text>
        <Text style={st.value}>{money(contract.paid)}</Text>
      </View>
      <View style={[st.row, st.line]}>
        <Text style={st.key}>{vi.contractPay.remaining}</Text>
        <Text style={[st.value, { color: remaining > 0n ? color.warning : color.success }]}>
          {remaining > 0n ? money(remaining) : vi.contractPay.full}
        </Text>
      </View>
      {contract.payments.map((p) => (
        <Text key={p.id} style={[st.pay, st.line]}>
          {vi.contractPay.row(dmy(p.paidOn), money(p.amount))}
        </Text>
      ))}
      {queued ? <Strip text={queuedText(queued)} /> : null}
      {remaining > 0n ? (
        <GhostButton title={vi.contractPay.add} onPress={() => setOpen(true)} />
      ) : null}
      {open ? (
        <PayModal
          contract={contract}
          remaining={remaining}
          onClose={(q) => {
            setOpen(false);
            if (q) setQueued(q);
          }}
        />
      ) : null}
    </Card>
  );
}

function PayModal({
  contract,
  remaining,
  onClose,
}: {
  contract: Contract;
  remaining: bigint;
  onClose: (queued: QueuedReason | null) => void;
}) {
  const pay = useContractPayment();
  const [id] = useState(() => Crypto.randomUUID());
  const [amount, setAmount] = useState(() => groupMoneyInput(remaining.toString()));
  const [error, setError] = useState<string | null>(null);
  const save = () => {
    const v = parseMoney(amount);
    if (v === null || v <= 0n || v > remaining) {
      setError(vi.contractPay.errAmount);
      return;
    }
    pay.mutate(
      { id: contract.id, body: { id, amount: v.toString(), paidOn: todayVn() } },
      {
        onError: (e) =>
          setError(fieldErrors(e).amount ?? firstError(fieldErrors(e)) ?? loginErrorText(e)),
        onSuccess: (r) => onClose(r.status === 'queued' ? r.reason : null),
      },
    );
  };
  return (
    <Modal visible animationType="slide" onRequestClose={() => onClose(null)}>
      <View style={st.modal}>
        <AppBar
          title={vi.contractPay.modalTitle}
          sub={contract.code}
          onBack={() => onClose(null)}
        />
        {error ? <ErrorBanner text={error} /> : null}
        <TextField
          label={vi.contractPay.amount}
          keyboardType="number-pad"
          value={amount}
          onChangeText={(t) => setAmount(groupMoneyInput(t))}
          hint={vi.contractPay.amountHint(money(remaining))}
        />
        <Text style={st.key}>
          {vi.contractPay.date}: {dmy(todayVn())}
        </Text>
        <Button title={vi.contractPay.save} onPress={save} loading={pay.isPending} />
      </View>
    </Modal>
  );
}

const st = StyleSheet.create({
  card: { gap: space[2] },
  title: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  row: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: space[3],
    paddingVertical: space[1],
  },
  line: { borderTopWidth: 1, borderTopColor: color.divider, paddingTop: space[2] },
  key: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  value: { fontSize: 15, color: color.text, fontFamily: fonts.bold },
  pay: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  modal: { flex: 1, padding: space[4], gap: space[3], backgroundColor: color.background },
});
