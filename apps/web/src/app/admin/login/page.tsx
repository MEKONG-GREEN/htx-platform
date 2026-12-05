import { vi } from '@htx/shared';
import { LoginForm } from './login-form';

export default function LoginPage() {
  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <div className="w-full max-w-sm rounded-lg bg-surface p-8 shadow-sm">
        <p className="text-sm font-bold text-primary">{vi.app.name}</p>
        <h1 className="mb-6 text-2xl font-extrabold tracking-tight">{vi.auth.title}</h1>
        <LoginForm />
      </div>
    </main>
  );
}
