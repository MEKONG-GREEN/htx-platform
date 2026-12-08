import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin cấu hình hệ thống. */
export default function SettingsLayout({ children }: LayoutProps<'/admin/settings'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
