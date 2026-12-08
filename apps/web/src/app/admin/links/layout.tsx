import { AdminFrame } from '@/components/admin/frame';

/** Khung Admin duyệt liên kết HTX (FN-27). */
export default function LinksLayout({ children }: LayoutProps<'/admin/links'>) {
  return <AdminFrame>{children}</AdminFrame>;
}
