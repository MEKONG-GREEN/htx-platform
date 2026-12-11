import { router } from 'expo-router';
import { useState } from 'react';
import {
  Alert,
  Image,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';
import { SafeAreaView, useSafeAreaInsets } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, size, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { PhotoHero, SHADE_LOGIN } from '@/components/PhotoHero';
import { TextField } from '@/components/TextField';
import { fonts, LinkButton } from '@/components/ui';
import { useAuthSettings, useLogin } from '@/hooks/useAuth';
import { afterLogin, loginErrorText } from '@/logic/auth';
import HERO from '../../assets/images/hero-login.jpg';
import LOGO from '../../assets/images/logo-white.png';

/** Artboard Main: đăng nhập (FN-09). Đầu trang là ảnh ruộng lúa phủ tối, logo Mekong Green trắng. */
export default function Main() {
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [show, setShow] = useState(false);
  const login = useLogin();
  const settings = useAuthSettings();
  const insets = useSafeAreaInsets();

  const submit = () =>
    login.mutate({ phone, password }, { onSuccess: (s) => router.replace(afterLogin(s.user)) });

  const forgot = () => {
    if (settings.data?.otpEnabled === false) Alert.alert(vi.main.forgot, vi.main.forgotOff);
    else router.push('/QuenMatKhau');
  };

  return (
    <SafeAreaView style={styles.safe} edges={['bottom']}>
      <KeyboardAvoidingView
        behavior={Platform.OS === 'ios' ? 'padding' : undefined}
        style={{ flex: 1 }}
      >
        <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
          <PhotoHero source={HERO} shade={SHADE_LOGIN} style={styles.hero}>
            <View style={[styles.heroInner, { paddingTop: insets.top + space[8] }]}>
              <Image
                source={LOGO}
                style={styles.logo}
                resizeMode="contain"
                accessibilityLabel={vi.main.brand}
              />
              <Text style={styles.eyebrow}>{vi.main.eyebrow}</Text>
              <Text accessibilityRole="header" style={styles.title}>
                {vi.main.titleLead}
                <Text style={{ color: color.brand }}>{vi.main.titleApp}</Text>
              </Text>
              <Text style={styles.lead}>{vi.main.lead}</Text>
              <Text style={styles.partner}>{vi.main.partner}</Text>
            </View>
          </PhotoHero>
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

const shadow = {
  textShadowColor: color.textShadow,
  textShadowOffset: { width: 0, height: 1 },
  textShadowRadius: 4,
} as const;

const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.surface },
  body: { flexGrow: 1 },
  hero: { borderBottomLeftRadius: 24, borderBottomRightRadius: 24 },
  heroInner: { paddingHorizontal: space[6], paddingBottom: space[5], gap: 14 },
  logo: { height: 64, width: 94 },
  eyebrow: {
    color: color.textOnPrimary,
    fontSize: fontSize.small,
    fontFamily: fonts.bold,
    letterSpacing: 1.7,
    ...shadow,
  },
  title: {
    color: color.textOnPrimary,
    fontSize: 32,
    lineHeight: 37,
    fontFamily: fonts.heavy,
    letterSpacing: -0.9,
    textShadowColor: color.textShadow,
    textShadowOffset: { width: 0, height: 2 },
    textShadowRadius: 8,
  },
  lead: {
    color: color.textOnPrimary,
    fontSize: fontSize.body,
    lineHeight: 25,
    fontFamily: fonts.regular,
    ...shadow,
  },
  partner: {
    marginTop: 6,
    color: color.textOnPrimary,
    fontSize: fontSize.caption,
    fontFamily: fonts.bold,
    ...shadow,
  },
  card: { flex: 1, padding: space[6], gap: space[4] },
  show: { minHeight: size.touchTarget, justifyContent: 'center', paddingHorizontal: space[2] },
  showText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
});
