import { useState } from 'react';
import { Modal } from 'react-native';
import { vi } from '@htx/shared';
import { Button } from './Button';
import { TextField } from './TextField';
import { FormCard, GreyStrip } from './listParts';
import { AppBar, ErrorBanner, Screen } from './ui';

/** Hỏi lý do rồi hủy phiếu (phiếu nhập, phiếu xuất): hủy bằng chứng từ đảo, không xóa (CLAUDE.md). */
export function CancelModal({
  title,
  note,
  label,
  pending,
  error,
  onCancel,
  onClose,
}: {
  title: string;
  note: string;
  label: string;
  pending: boolean;
  error: string | null;
  onCancel: (reason: string) => void;
  onClose: () => void;
}) {
  const [reason, setReason] = useState('');
  const [missing, setMissing] = useState(false);
  return (
    <Modal visible animationType="slide" onRequestClose={onClose}>
      <Screen
        bar={<AppBar title={title} onBack={onClose} />}
        footer={
          <Button
            title={title}
            loading={pending}
            onPress={() => {
              if (!reason.trim()) {
                setMissing(true);
                return;
              }
              onCancel(reason.trim());
            }}
          />
        }
      >
        {error ? <ErrorBanner text={error} /> : null}
        <GreyStrip text={note} />
        <FormCard>
          <TextField
            label={label}
            required
            multiline
            value={reason}
            onChangeText={setReason}
            error={missing ? vi.receipt.err.cancelReason : undefined}
          />
        </FormCard>
      </Screen>
    </Modal>
  );
}
