import { router } from 'expo-router';
import { useState } from 'react';
import { KeyboardAvoidingView, Platform, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { loginErrorMessage, useLogin } from '@/hooks/useLogin';

export default function LoginScreen() {
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const login = useLogin();

  const submit = () =>
    login.mutate(
      { phone, password, deviceId: `${Platform.OS}-app` },
      { onSuccess: () => router.replace('/home') },
    );

  return (
    <SafeAreaView style={styles.safe}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={styles.body}
      >
        <View style={styles.header}>
          <Text style={styles.brand}>{vi.app.name}</Text>
          <Text style={styles.title}>{vi.auth.title}</Text>
          <Text style={styles.subtitle}>{vi.app.tagline}</Text>
        </View>
        <View style={styles.card}>
          <TextField
            label={vi.auth.phone}
            placeholder={vi.auth.phonePlaceholder}
            keyboardType="phone-pad"
            autoComplete="tel"
            value={phone}
            onChangeText={setPhone}
          />
          <TextField
            label={vi.auth.password}
            secureTextEntry
            autoComplete="current-password"
            value={password}
            onChangeText={setPassword}
            onSubmitEditing={submit}
          />
          {login.isError ? (
            <Text accessibilityRole="alert" style={styles.error}>
              {loginErrorMessage(login.error)}
            </Text>
          ) : null}
          <Button title={vi.auth.submit} onPress={submit} loading={login.isPending} />
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  body: { flex: 1, padding: space[4], justifyContent: 'center', gap: space[6] },
  header: { gap: space[1] },
  brand: { color: color.primary, fontSize: fontSize.small, fontFamily: 'BeVietnamPro_700Bold' },
  title: { color: color.text, fontSize: fontSize.heading, fontFamily: 'BeVietnamPro_800ExtraBold' },
  subtitle: {
    color: color.textMuted,
    fontSize: fontSize.small,
    fontFamily: 'BeVietnamPro_400Regular',
  },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    gap: space[4],
  },
  error: {
    color: color.danger,
    backgroundColor: color.dangerSoft,
    borderColor: color.dangerBorder,
    borderWidth: 1,
    borderRadius: radius.md,
    padding: space[3],
    fontSize: fontSize.small,
    fontFamily: 'BeVietnamPro_400Regular',
  },
});
