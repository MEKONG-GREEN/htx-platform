import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin quản lý HTX (FN-06, FN-07). */
export default function HtxLayout({ children }: LayoutProps<'/admin/htx'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
