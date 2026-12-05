import { StyleSheet, Text, TextInput, type TextInputProps, View } from 'react-native';
import { color, fontSize, radius, size } from '@htx/ui-tokens';

interface Props extends TextInputProps {
  label: string;
  error?: string | undefined;
}

export function TextField({ label, error, style, ...input }: Props) {
  return (
    <View style={styles.wrap}>
      <Text style={styles.label}>{label}</Text>
      <TextInput
        placeholderTextColor={color.textDisabled}
        style={[styles.input, error ? styles.inputError : null, style]}
        accessibilityLabel={label}
        {...input}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { gap: 6 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: 'BeVietnamPro_700Bold' },
  input: {
    minHeight: size.inputHeight,
    borderWidth: 1,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
    paddingHorizontal: 14,
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: 'BeVietnamPro_400Regular',
  },
  inputError: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  error: { fontSize: fontSize.small, color: color.danger, fontFamily: 'BeVietnamPro_400Regular' },
});
