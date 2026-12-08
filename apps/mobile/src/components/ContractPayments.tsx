import * as Crypto from 'expo-crypto';
import { useState } from 'react';
import { Modal, Text, View } from 'react-native';
import type { Contract } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { s } from '@/components/production';
import { TextField } from '@/components/TextField';
import { AppBar, Card, ErrorBanner, GhostButton, Strip } from '@/components/ui';
import { useContractPayment } from '@/hooks/useReport';
import { fieldErrors } from '@/logic/area';
import { loginErrorText } from '@/logic/auth';
import { money, parseMoney } from '@/logic/inventory';
import { dmy, todayVn } from '@/logic/production';
import { contractRemaining } from '@/logic/report';

/**
 * Tiền khách đã trả của hợp đồng đã ký / hoàn thành (G8-15): Đã thu, Khách còn nợ = giá trị − đã thu, các lần thu và
 * nút "Ghi đã thu" (số tiền, ngày thu hôm nay); ghi qua outbox với Idempotency-Key.
 */
export function ContractPayments({ contract }: { contract: Contract }) {
  const [open, setOpen] = useState(false);
  const [queued, setQueued] = useState(false);
  const remaining = contractRemaining(contract);
  return (
    <Card style={{ gap: space[2] }}>
      <Text style={s.checkLabel}>{vi.contractPay.title}</Text>
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <Text style={s.muted}>{vi.contractPay.paid}</Text>
        <Text style={s.strong}>{money(contract.paid)}</Text>
      </View>
      <View style={[s.row, { justifyContent: 'space-between' }]}>
        <Text style={s.muted}>{vi.contractPay.remaining}</Text>
        <Text
          style={[s.strong, remaining > 0n ? { color: color.warning } : { color: color.success }]}
        >
          {remaining > 0n ? money(remaining) : vi.contractPay.full}
        </Text>
      </View>
      {contract.payments.map((p) => (
        <Text key={p.id} style={s.muted}>
          {vi.contractPay.row(dmy(p.paidOn), money(p.amount))}
        </Text>
      ))}
      {queued ? <Strip text={vi.form.queued} /> : null}
      {remaining > 0n ? (
        <GhostButton title={vi.contractPay.add} onPress={() => setOpen(true)} />
      ) : null}
      {open ? (
        <PayModal
          contract={contract}
          remaining={remaining}
          onClose={(q) => {
            setOpen(false);
            if (q) setQueued(true);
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
  onClose: (queued: boolean) => void;
}) {
  const pay = useContractPayment();
  const [id] = useState(() => Crypto.randomUUID());
  const [amount, setAmount] = useState(remaining.toString());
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
        onError: (e) => setError(fieldErrors(e).amount ?? loginErrorText(e)),
        onSuccess: (r) => onClose(r.status === 'queued'),
      },
    );
  };
  return (
    <Modal visible animationType="slide" onRequestClose={() => onClose(false)}>
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar
          title={vi.contractPay.modalTitle}
          sub={contract.code}
          onBack={() => onClose(false)}
        />
        {error ? <ErrorBanner text={error} /> : null}
        <TextField
          label={vi.contractPay.amount}
          keyboardType="number-pad"
          value={amount}
          onChangeText={setAmount}
          hint={vi.contractPay.amountHint(money(remaining))}
        />
        <Text style={s.muted}>
          {vi.contractPay.date}: {dmy(todayVn())}
        </Text>
        <Button title={vi.contractPay.save} onPress={save} loading={pay.isPending} />
      </View>
    </Modal>
  );
}
