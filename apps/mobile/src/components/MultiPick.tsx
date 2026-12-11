import { useState } from 'react';
import { Modal, StyleSheet, View } from 'react-native';
import { vi } from '@htx/shared';
import { color, space } from '@htx/ui-tokens';
import { filterByText } from '@/logic/search';
import { Button } from './Button';
import { SearchBox } from './listParts';
import { Check } from './production';
import { AppBar, Card, Empty, Screen } from './ui';

export interface PickItem {
  id: string;
  label: string;
  sub?: string | null;
}

/** Chọn nhiều mục trong danh sách toàn màn (thành viên tham gia kế hoạch, thành viên tổ); searchable: có ô gõ chữ để lọc. */
export function MultiPick({
  visible,
  title,
  items,
  selected,
  onToggle,
  onClose,
  searchable = false,
  searchPlaceholder,
}: {
  visible: boolean;
  title: string;
  items: readonly PickItem[];
  selected: readonly string[];
  onToggle: (id: string) => void;
  onClose: () => void;
  searchable?: boolean;
  searchPlaceholder?: string;
}) {
  const [query, setQuery] = useState('');
  const close = () => {
    setQuery('');
    onClose();
  };
  const shown = searchable ? filterByText(items, query) : items;
  return (
    <Modal visible={visible} animationType="slide" onRequestClose={close}>
      <Screen
        bar={<AppBar title={title} onBack={close} />}
        footer={<Button title={vi.common.done} onPress={close} />}
      >
        {searchable ? (
          <SearchBox
            value={query}
            onChangeText={setQuery}
            placeholder={searchPlaceholder ?? vi.plan.searchPlaceholder}
          />
        ) : null}
        {shown.length === 0 ? (
          <Empty />
        ) : (
          <Card style={st.list}>
            {shown.map((it, i) => (
              <View key={it.id} style={[st.row, i > 0 && st.line]}>
                <Check
                  label={it.label}
                  sub={it.sub ?? null}
                  checked={selected.includes(it.id)}
                  onPress={() => onToggle(it.id)}
                />
              </View>
            ))}
          </Card>
        )}
      </Screen>
    </Modal>
  );
}

const st = StyleSheet.create({
  list: { gap: 0, paddingVertical: space[1] },
  row: { paddingVertical: space[1], minHeight: 56, justifyContent: 'center' },
  line: { borderTopWidth: 1, borderTopColor: color.divider },
});
