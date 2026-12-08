import { useState } from 'react';
import { FlatList, Modal, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { AppBar, fonts } from './ui';

export interface Option {
  value: string;
  label: string;
}

/** Ô chọn từ danh sách (tỉnh, xã, loại đất), mở danh sách toàn màn. */
export function SelectField({
  label,
  value,
  options,
  onChange,
  placeholder = vi.admin.choose,
  error,
  required = false,
  disabled = false,
}: {
  label: string;
  value: string | null;
  options: Option[];
  onChange: (v: string) => void;
  placeholder?: string;
  error?: string | undefined;
  required?: boolean;
  disabled?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const current = options.find((o) => o.value === value);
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
      <Modal visible={open} animationType="slide" onRequestClose={() => setOpen(false)}>
        <SafeAreaView style={{ flex: 1, backgroundColor: color.background }}>
          <AppBar title={label} onBack={() => setOpen(false)} />
          <FlatList
            data={options}
            keyExtractor={(o) => o.value}
            renderItem={({ item }) => (
              <Pressable
                accessibilityRole="button"
                onPress={() => {
                  onChange(item.value);
                  setOpen(false);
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
    borderWidth: 1,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingHorizontal: 14,
  },
  boxError: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  value: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.regular },
  caret: { fontSize: fontSize.body, color: color.textMuted },
  error: { fontSize: fontSize.small, color: color.danger, fontFamily: fonts.regular },
  option: {
    minHeight: size.touchTarget + 8,
    justifyContent: 'center',
    paddingHorizontal: space[4],
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
});
