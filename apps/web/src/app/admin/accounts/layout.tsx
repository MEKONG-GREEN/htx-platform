import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin tài khoản (FN-08). */
export default function AccountsLayout({ children }: LayoutProps<'/admin/accounts'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
