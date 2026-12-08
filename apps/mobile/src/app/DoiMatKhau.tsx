import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { vi } from '@htx/shared';
import { Button } from '@/components/Button';
import { TextField } from '@/components/TextField';
import { AppBar, DoneView, ErrorBanner, Screen, Strip } from '@/components/ui';
import { useSetPassword } from '@/hooks/useAuth';
import { checkNewPassword, loginErrorText } from '@/logic/auth';
import { clearSession, loadSession } from '@/lib/session';
import { useQuery } from '@tanstack/react-query';

/**
 * Artboard DoiMatKhau, DoiMatKhauLoi, DoiMatKhauXong (FN-10 B3–B4): sau quên mật khẩu (có resetToken) hoặc lần đầu
 * đăng nhập bằng mật khẩu tạm (FN-09 B3).
 */
export default function DoiMatKhau() {
  const { resetToken } = useLocalSearchParams<{ resetToken?: string }>();
  const session = useQuery({ queryKey: ['session'], queryFn: loadSession });
  const [current, setCurrent] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [errors, setErrors] = useState<{ current?: string; password?: string; confirm?: string }>(
    {},
  );
  const [done, setDone] = useState(false);
  const save = useSetPassword();
  const user = session.data?.user;

  const submit = () => {
    const errs: typeof errors = { ...checkNewPassword(password, confirm) };
    if (!resetToken && !current) errs.current = vi.newPassword.requiredCurrent;
    setErrors(errs);
    if (Object.keys(errs).length > 0) return;
    save.mutate(
      { resetToken, currentPassword: current, newPassword: password },
      { onSuccess: () => setDone(true) },
    );
  };

  if (done) {
    const signedIn = !resetToken;
    return (
      <DoneView
        bar={vi.newPassword.doneTitle}
        title={vi.newPassword.doneTitle}
        rows={user ? [[vi.newPassword.loginWith, user.phone]] : []}
        next={[vi.newPassword.doneNext1, vi.newPassword.doneNext2]}
        primary={
          signedIn
            ? { title: vi.newPassword.toRoles, onPress: () => router.replace('/ChonVaiTro') }
            : { title: vi.newPassword.toLogin, onPress: () => router.replace('/Main') }
        }
        secondary={
          signedIn
            ? {
                title: vi.newPassword.toLogin,
                onPress: () => void clearSession().then(() => router.replace('/Main')),
              }
            : undefined
        }
      />
    );
  }

  const n = Object.keys(errors).length + (save.isError ? 1 : 0);
  return (
    <Screen
      bar={
        <AppBar
          title={vi.newPassword.title}
          sub={user ? `${user.fullName} · ${user.phone}` : undefined}
          onBack={resetToken ? undefined : null}
        />
      }
      footer={<Button title={vi.newPassword.save} onPress={submit} loading={save.isPending} />}
    >
      {n > 0 ? (
        <ErrorBanner text={vi.form.errorCountSave(n)} />
      ) : (
        <Strip text={vi.newPassword.strip} />
      )}
      {save.isError ? (
        <ErrorBanner title={vi.form.errorTitle} text={loginErrorText(save.error)} />
      ) : null}
      {!resetToken ? (
        <TextField
          label={vi.newPassword.current}
          required
          secureTextEntry
          value={current}
          onChangeText={setCurrent}
          error={errors.current}
        />
      ) : null}
      <TextField
        label={vi.newPassword.password}
        required
        secureTextEntry
        autoComplete="new-password"
        value={password}
        onChangeText={setPassword}
        error={errors.password}
        hint={vi.newPassword.hint}
      />
      <TextField
        label={vi.newPassword.confirm}
        required
        secureTextEntry
        value={confirm}
        onChangeText={setConfirm}
        error={errors.confirm}
      />
    </Screen>
  );
}
