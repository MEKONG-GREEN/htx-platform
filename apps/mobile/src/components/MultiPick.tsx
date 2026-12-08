import { Modal, ScrollView, View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from './Button';
import { Check } from './production';
import { AppBar, Empty } from './ui';

export interface PickItem {
  id: string;
  label: string;
  sub?: string | null;
}

/** Chọn nhiều mục trong danh sách toàn màn (thửa phụ trách, thành viên tổ). */
export function MultiPick({
  visible,
  title,
  items,
  selected,
  onToggle,
  onClose,
}: {
  visible: boolean;
  title: string;
  items: readonly PickItem[];
  selected: readonly string[];
  onToggle: (id: string) => void;
  onClose: () => void;
}) {
  return (
    <Modal visible={visible} animationType="slide" onRequestClose={onClose}>
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar title={title} onBack={onClose} />
        {items.length === 0 ? <Empty /> : null}
        <ScrollView contentContainerStyle={{ gap: space[2] }}>
          {items.map((it) => (
            <Check
              key={it.id}
              label={it.label}
              sub={it.sub ?? null}
              checked={selected.includes(it.id)}
              onPress={() => onToggle(it.id)}
            />
          ))}
        </ScrollView>
        <Button title={vi.common.done} onPress={onClose} />
      </View>
    </Modal>
  );
}
