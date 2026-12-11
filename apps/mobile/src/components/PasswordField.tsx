import { useState } from 'react';
import { Pressable, StyleSheet, Text, type TextInputProps } from 'react-native';
import { vi } from '@htx/shared';
import { color, fontSize, size, space } from '@htx/ui-tokens';
import { TextField } from './TextField';

interface Props extends Omit<TextInputProps, 'secureTextEntry'> {
  label: string;
  error?: string | undefined;
  hint?: string | undefined;
  required?: boolean;
}

/** Ô mật khẩu có nút "Hiện" / "Ẩn" để xem lại mật khẩu đang nhập. */
export function PasswordField(props: Props) {
  const [show, setShow] = useState(false);
  return (
    <TextField
      {...props}
      secureTextEntry={!show}
      autoCapitalize="none"
      autoCorrect={false}
      right={
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={show ? vi.main.hide : vi.main.show}
          accessibilityState={{ checked: show }}
          onPress={() => setShow((v) => !v)}
          hitSlop={6}
          style={styles.toggle}
        >
          <Text style={styles.toggleText}>{show ? vi.main.hide : vi.main.show}</Text>
        </Pressable>
      }
    />
  );
}

const styles = StyleSheet.create({
  toggle: {
    minHeight: size.touchTarget,
    minWidth: size.touchTarget,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[2],
  },
  toggleText: {
    color: color.primary,
    fontSize: fontSize.small,
    fontFamily: 'BeVietnamPro_700Bold',
  },
});
