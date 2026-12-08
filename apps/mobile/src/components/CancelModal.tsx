import { useState } from 'react';
import { Modal, Text, View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { TextField } from './TextField';
import { s } from './production';
import { AppBar, ErrorBanner } from './ui';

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
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar title={title} onBack={onClose} />
        {error ? <ErrorBanner text={error} /> : null}
        <Text style={s.muted}>{note}</Text>
        <TextField
          label={label}
          required
          multiline
          value={reason}
          onChangeText={setReason}
          error={missing ? vi.receipt.err.cancelReason : undefined}
        />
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
      </View>
    </Modal>
  );
}
