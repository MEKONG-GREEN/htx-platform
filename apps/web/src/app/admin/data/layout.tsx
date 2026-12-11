import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin Dữ liệu theo module (FN-31). */
export default function DataLayout({ children }: LayoutProps<'/admin/data'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
