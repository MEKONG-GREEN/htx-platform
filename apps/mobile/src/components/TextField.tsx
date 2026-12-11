import type { ReactNode } from 'react';
import { StyleSheet, Text, TextInput, type TextInputProps, View } from 'react-native';
import { color, fontSize, radius, size } from '@htx/ui-tokens';
import { Icon } from './icons';

interface Props extends TextInputProps {
  label: string;
  error?: string | undefined;
  hint?: string | undefined;
  required?: boolean;
  /** Nút hoặc đơn vị bên phải ô (nút "Hiện", "ha", "hộ"). */
  right?: ReactNode;
}

export function TextField({ label, error, hint, required = false, right, style, ...input }: Props) {
  return (
    <View style={styles.wrap}>
      <Text style={styles.label}>
        {label}
        {required ? <Text style={styles.star}> *</Text> : null}
      </Text>
      <View style={[styles.box, error ? styles.boxError : null]}>
        <TextInput
          placeholderTextColor={color.textDisabled}
          style={[styles.input, style]}
          accessibilityLabel={label}
          {...input}
        />
        {right}
      </View>
      {error ? (
        <View accessibilityRole="alert" style={styles.errorRow}>
          <Icon name="alert" size={16} strokeWidth={2.2} color={color.danger} />
          <Text style={styles.error}>{error}</Text>
        </View>
      ) : hint ? (
        <Text style={styles.hint}>{hint}</Text>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: 'BeVietnamPro_700Bold' },
  star: { color: color.danger },
  box: {
    minHeight: size.inputHeight,
    flexDirection: 'row',
    alignItems: 'center',
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingRight: 6,
  },
  boxError: { borderColor: color.danger, borderWidth: 1.5, backgroundColor: color.dangerSoft },
  input: {
    flex: 1,
    minHeight: size.inputHeight,
    paddingHorizontal: 14,
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: 'BeVietnamPro_400Regular',
  },
  errorRow: { flexDirection: 'row', alignItems: 'flex-start', gap: 6 },
  error: {
    flex: 1,
    fontSize: fontSize.small,
    color: color.danger,
    fontFamily: 'BeVietnamPro_700Bold',
  },
  hint: { fontSize: fontSize.small, color: color.textMuted, fontFamily: 'BeVietnamPro_400Regular' },
});
