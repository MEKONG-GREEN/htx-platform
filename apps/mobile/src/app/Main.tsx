import { router } from 'expo-router';
import { useState } from 'react';
import {
  Alert,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { fonts, LinkButton } from '@/components/ui';
import { useAuthSettings, useLogin } from '@/hooks/useAuth';
import { afterLogin, loginErrorText } from '@/logic/auth';

/** Artboard Main: đăng nhập (FN-09). */
export default function Main() {
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [show, setShow] = useState(false);
  const login = useLogin();
  const settings = useAuthSettings();

  const submit = () =>
    login.mutate({ phone, password }, { onSuccess: (s) => router.replace(afterLogin(s.user)) });

  const forgot = () => {
    if (settings.data?.otpEnabled === false) Alert.alert(vi.main.forgot, vi.main.forgotOff);
    else router.push('/QuenMatKhau');
  };

  return (
    <SafeAreaView style={styles.safe}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={{ flex: 1 }}
      >
        <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
          <View style={styles.hero}>
            <Text style={styles.eyebrow}>{vi.main.eyebrow}</Text>
            <Text style={styles.title}>
              {vi.main.titleLead}
              <Text style={{ color: color.brand }}>{vi.main.titleApp}</Text>
            </Text>
            <Text style={styles.lead}>{vi.main.lead}</Text>
            <Text style={styles.partner}>{vi.main.partner}</Text>
          </View>
          <View style={styles.card}>
            <TextField
              label={vi.main.login}
              keyboardType="phone-pad"
              autoComplete="tel"
              value={phone}
              onChangeText={setPhone}
            />
            <TextField
              label={vi.main.password}
              secureTextEntry={!show}
              autoComplete="current-password"
              value={password}
              onChangeText={setPassword}
              onSubmitEditing={submit}
              error={login.isError ? loginErrorText(login.error) : undefined}
              right={
                <Pressable
                  accessibilityRole="button"
                  onPress={() => setShow((v) => !v)}
                  style={styles.show}
                >
                  <Text style={styles.showText}>{show ? vi.main.hide : vi.main.show}</Text>
                </Pressable>
              }
            />
            <View style={{ alignItems: 'flex-end' }}>
              <LinkButton title={vi.main.forgot} onPress={forgot} />
            </View>
            <Button title={vi.main.submit} onPress={submit} loading={login.isPending} />
            <LinkButton
              title={vi.main.noAccount}
              onPress={() => Alert.alert(vi.main.noAccount, vi.contact.adminByEmail)}
            />
          </View>
        </ScrollView>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.sidebar },
  body: { flexGrow: 1, justifyContent: 'flex-end', padding: space[4], gap: space[6] },
  hero: { gap: space[2], paddingTop: space[8] },
  eyebrow: {
    color: color.sidebarText,
    fontSize: fontSize.caption,
    fontFamily: fonts.bold,
    letterSpacing: 1,
  },
  title: { color: color.textOnPrimary, fontSize: fontSize.heading + 4, fontFamily: fonts.heavy },
  lead: { color: color.sidebarText, fontSize: fontSize.body, fontFamily: fonts.regular },
  partner: { color: color.sidebarMuted, fontSize: fontSize.small, fontFamily: fonts.regular },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    gap: space[3],
  },
  show: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[2] },
  showText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
});
