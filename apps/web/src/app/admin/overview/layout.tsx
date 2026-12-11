import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin Bảng điều khiển (FN-32). */
export default function OverviewLayout({ children }: LayoutProps<'/admin/overview'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
