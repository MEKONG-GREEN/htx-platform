import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { ApiClientError } from '@htx/api-client';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { AppBar, Card, DoneView, ErrorBanner, Screen, Strip, styles as ui } from '@/components/ui';
import { useForgotPassword, useVerifyOtp } from '@/hooks/useAuth';
import { isOtp, loginErrorText, resendLeft } from '@/logic/auth';

/** Artboard QuenMatKhau, QuenMatKhauLoi và màn "Đã xác nhận" (FN-10 B1–B2). OTP gửi qua email (BRD), không SMS. */
export default function QuenMatKhau() {
  const [login, setLogin] = useState('');
  const [otp, setOtp] = useState('');
  const [sentAt, setSentAt] = useState<number | null>(null);
  const [now, setNow] = useState(0);
  const [otpError, setOtpError] = useState<string | undefined>();
  const [resetToken, setResetToken] = useState<string | null>(null);
  const send = useForgotPassword();
  const verify = useVerifyOtp();

  useEffect(() => {
    if (sentAt === null) return undefined;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [sentAt]);

  const sendCode = () =>
    send.mutate(login.trim(), {
      onSuccess: () => {
        setSentAt(Date.now());
        setNow(Date.now());
      },
    });

  const next = () => {
    if (!isOtp(otp)) {
      setOtpError(vi.forgot.otpFormat);
      return;
    }
    setOtpError(undefined);
    verify.mutate(
      { login: login.trim(), otp },
      {
        onSuccess: (r) => setResetToken(r.resetToken),
        onError: (e) =>
          setOtpError(
            e instanceof ApiClientError && e.code === 'OTP_INVALID'
              ? vi.forgot.otpWrong
              : loginErrorText(e),
          ),
      },
    );
  };

  if (resetToken) {
    return (
      <DoneView
        bar={vi.forgot.doneBar}
        title={vi.forgot.doneTitle}
        rows={[[vi.forgot.account, login.trim()]]}
        next={[vi.forgot.doneNext]}
        primary={{
          title: vi.forgot.setNew,
          onPress: () => router.replace({ pathname: '/DoiMatKhau', params: { resetToken } }),
        }}
        secondary={{ title: vi.forgot.toLogin, onPress: () => router.replace('/Main') }}
      />
    );
  }

  const left = sentAt === null ? 0 : resendLeft(sentAt, now);
  const sendError = send.isError ? loginErrorText(send.error) : undefined;
  return (
    <Screen
      bar={<AppBar title={vi.forgot.title} sub={vi.forgot.sub} />}
      footer={
        sentAt === null ? (
          <Button
            title={vi.forgot.sendCode}
            onPress={sendCode}
            loading={send.isPending}
            disabled={!login.trim()}
          />
        ) : (
          <Button title={vi.forgot.next} onPress={next} loading={verify.isPending} />
        )
      }
    >
      {otpError || sendError ? (
        <ErrorBanner text={vi.form.errorCount(1)} />
      ) : sentAt === null ? (
        <Strip text={vi.forgot.hint} />
      ) : null}
      <Card>
        <TextField
          label={vi.forgot.login}
          required
          autoCapitalize="none"
          value={login}
          onChangeText={setLogin}
          editable={sentAt === null}
          error={sendError}
        />
        {sentAt !== null ? (
          <View style={{ gap: 6 }}>
            <TextField
              label={vi.forgot.otp}
              required
              placeholder={vi.forgot.otpPlaceholder}
              keyboardType="number-pad"
              maxLength={6}
              value={otp}
              onChangeText={setOtp}
              error={otpError}
              hint={vi.forgot.sent}
            />
            {left > 0 ? (
              <Text style={ui.muted}>{vi.forgot.resendIn(left)}</Text>
            ) : (
              <Pressable accessibilityRole="button" onPress={sendCode} style={ui.link}>
                <Text style={ui.linkText}>{vi.forgot.resend}</Text>
              </Pressable>
            )}
          </View>
        ) : null}
      </Card>
    </Screen>
  );
}
