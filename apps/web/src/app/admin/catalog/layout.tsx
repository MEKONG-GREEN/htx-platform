import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin danh mục dùng chung. */
export default function CatalogLayout({ children }: LayoutProps<'/admin/catalog'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
