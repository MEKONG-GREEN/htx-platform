import { useQuery, useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { View } from 'react-native';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { PasswordField } from '@/components/PasswordField';
import { AppBar, Card, DoneView, ErrorBanner, GhostButton, Screen, Strip } from '@/components/ui';
import { useSetPassword } from '@/hooks/useAuth';
import { fieldErrors, firstError } from '@/logic/area';
import { checkNewPassword, loginErrorText } from '@/logic/auth';
import { clearSession, loadSession } from '@/lib/session';

type Errors = { password?: string; confirm?: string };

/**
 * Artboard DoiMatKhau, DoiMatKhauLoi, DoiMatKhauXong (FN-10 B3–B4): sau quên mật khẩu (có resetToken) hoặc lần đầu
 * đăng nhập bằng mật khẩu tạm (FN-09 B3). Theo thiết kế chỉ có Mật khẩu mới và Nhập lại: người dùng vừa đăng nhập
 * bằng mật khẩu tạm nên không phải nhập lại mật khẩu tạm.
 */
export default function DoiMatKhau() {
  const { resetToken } = useLocalSearchParams<{ resetToken?: string }>();
  const session = useQuery({ queryKey: ['session'], queryFn: loadSession });
  const qc = useQueryClient();
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [errors, setErrors] = useState<Errors>({});
  const [done, setDone] = useState(false);
  const save = useSetPassword();
  const user = session.data?.user;

  const submit = () => {
    const errs = checkNewPassword(password, confirm);
    setErrors(errs);
    if (Object.keys(errs).length > 0) return;
    save.mutate({ resetToken, newPassword: password }, { onSuccess: () => setDone(true) });
  };
  const cancel = () =>
    void clearSession().then(() => {
      qc.clear();
      router.replace('/Main');
    });

  if (done) {
    const signedIn = !resetToken;
    return (
      <DoneView
        bar={vi.newPassword.doneTitle}
        title={vi.newPassword.doneTitle}
        sub={user?.fullName}
        rows={user ? [[vi.newPassword.loginWith, user.phone]] : []}
        next={[vi.newPassword.doneNext1, vi.newPassword.doneNext2]}
        primary={
          signedIn
            ? { title: vi.newPassword.toRoles, onPress: () => router.replace('/ChonVaiTro') }
            : { title: vi.newPassword.toLogin, onPress: () => router.replace('/Main') }
        }
        secondary={signedIn ? { title: vi.newPassword.toLogin, onPress: cancel } : undefined}
      />
    );
  }

  // Lỗi trường từ API (mật khẩu mới trùng mật khẩu tạm, yếu…) tô đỏ đúng ô như lỗi kiểm trên máy.
  const server = save.isError ? fieldErrors(save.error) : {};
  const shown: Errors = {
    password: errors.password ?? server.newPassword,
    confirm: errors.confirm,
  };
  const n = Object.values(shown).filter(Boolean).length;
  // Lỗi máy chủ ở trường không có ô trên màn vẫn phải hiện câu lỗi.
  const otherError = save.isError && n === 0;
  return (
    <Screen
      bar={
        <AppBar
          title={vi.newPassword.title}
          sub={user ? `${user.fullName} · ${user.phone}` : undefined}
          onBack={resetToken ? undefined : null}
        />
      }
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ width: 96 }}>
            <GhostButton title={vi.common.cancel} onPress={cancel} />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.newPassword.save} onPress={submit} loading={save.isPending} />
          </View>
        </View>
      }
    >
      {n > 0 ? (
        <ErrorBanner text={vi.form.errorCountSave(n)} />
      ) : otherError ? (
        <ErrorBanner text={firstError(server) ?? loginErrorText(save.error)} />
      ) : (
        <Strip text={vi.newPassword.strip} />
      )}
      <Card>
        <PasswordField
          label={vi.newPassword.password}
          required
          autoComplete="new-password"
          value={password}
          onChangeText={(v) => {
            setPassword(v);
            if (save.isError) save.reset();
            if (shown.password) setErrors((e) => ({ ...e, password: undefined }));
          }}
          error={shown.password}
          hint={vi.newPassword.hint}
        />
        <PasswordField
          label={vi.newPassword.confirm}
          required
          autoComplete="new-password"
          value={confirm}
          onChangeText={(v) => {
            setConfirm(v);
            if (save.isError) save.reset();
            if (shown.confirm) setErrors((e) => ({ ...e, confirm: undefined }));
          }}
          onSubmitEditing={submit}
          error={shown.confirm}
        />
      </Card>
    </Screen>
  );
}
