import { useState } from 'react';
import { FlatList, Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { filterByText } from '@/logic/search';
import { SearchBox } from './listParts';
import { AppBar, fonts } from './ui';

export interface Option {
  value: string;
  label: string;
}

/** Ô chọn từ danh sách (tỉnh, xã), mở danh sách toàn màn; searchable: có ô gõ chữ để gợi ý (lọc không dấu). */
export function SelectField({
  label,
  value,
  options,
  onChange,
  placeholder = vi.admin.choose,
  error,
  required = false,
  disabled = false,
  searchable = false,
}: {
  label: string;
  value: string | null;
  options: Option[];
  onChange: (v: string) => void;
  placeholder?: string;
  error?: string | undefined;
  required?: boolean;
  disabled?: boolean;
  searchable?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const current = options.find((o) => o.value === value);
  const close = () => {
    setOpen(false);
    setQuery('');
  };
  const shown = searchable ? filterByText(options, query) : options;
  return (
    <View style={{ gap: 6 }}>
      <Text style={styles.label}>
        {label}
        {required ? <Text style={{ color: color.danger }}> *</Text> : null}
      </Text>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityState={{ disabled }}
        disabled={disabled}
        onPress={() => setOpen(true)}
        style={[styles.box, error ? styles.boxError : null, disabled && { opacity: 0.6 }]}
      >
        <Text style={[styles.value, !current && { color: color.textDisabled }]} numberOfLines={1}>
          {current?.label ?? placeholder}
        </Text>
        <Text style={styles.caret}>▾</Text>
      </Pressable>
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Modal visible={open} animationType="slide" onRequestClose={close}>
        <SafeAreaView style={{ flex: 1, backgroundColor: color.background }}>
          <AppBar title={label} onBack={close} />
          {searchable ? (
            <View style={styles.search}>
              <SearchBox
                value={query}
                onChangeText={setQuery}
                placeholder={vi.plan.searchPlaceholder}
              />
            </View>
          ) : null}
          <FlatList
            data={shown}
            keyboardShouldPersistTaps="handled"
            ListEmptyComponent={<Text style={styles.none}>{vi.common.noResults}</Text>}
            keyExtractor={(o) => o.value}
            renderItem={({ item }) => (
              <Pressable
                accessibilityRole="button"
                onPress={() => {
                  onChange(item.value);
                  close();
                }}
                style={[
                  styles.option,
                  item.value === value && { backgroundColor: color.primarySoft },
                ]}
              >
                <Text style={styles.value}>{item.label}</Text>
              </Pressable>
            )}
          />
        </SafeAreaView>
      </Modal>
    </View>
  );
}

const styles = StyleSheet.create({
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  box: {
    minHeight: size.inputHeight,
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingHorizontal: 14,
  },
  boxError: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  value: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  caret: { fontSize: fontSize.body, color: color.textMuted },
  error: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.regular },
  search: { paddingHorizontal: space[4], paddingVertical: space[2] },
  none: {
    padding: space[4],
    fontSize: fontSize.body,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  option: {
    minHeight: size.touchTarget + 8,
    justifyContent: 'center',
    paddingHorizontal: space[4],
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
});
