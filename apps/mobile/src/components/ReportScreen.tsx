import { useState, type ReactNode } from 'react';
import { vi } from '@htx/shared';
import { BarAction } from '@/components/charts';
import { AppBar, ErrorBanner, Screen } from '@/components/ui';
import { printReport, type PdfSection } from '@/lib/printReport';

/** Khung chung của một báo cáo FN-30: thanh trên có "Xuất PDF", nội dung cuộn, chân tùy chọn. */
export function ReportScreen({
  title,
  sub,
  pdf,
  footer,
  children,
}: {
  title: string;
  sub: string;
  pdf?: () => readonly PdfSection[];
  footer?: ReactNode;
  children: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(false);
  const run = async () => {
    if (!pdf) return;
    setBusy(true);
    setError(false);
    try {
      await printReport(title, sub, pdf());
    } catch {
      setError(true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Screen
      bar={
        <AppBar
          title={title}
          sub={sub}
          right={
            pdf ? <BarAction title={vi.report.pdf} onPress={() => void run()} busy={busy} /> : null
          }
        />
      }
      footer={footer}
    >
      {error ? <ErrorBanner text={vi.report.pdfFailed} /> : null}
      {children}
    </Screen>
  );
}
