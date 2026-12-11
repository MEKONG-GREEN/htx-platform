import { useState, type ReactNode } from 'react';
import { vi } from '@htx/shared';
import { BarAction, TabStrip } from '@/components/charts';
import { AppBar, ErrorBanner, Screen } from '@/components/ui';
import { printReport, type PdfSection } from '@/lib/printReport';

/**
 * Khung chung của một báo cáo FN-30: thanh trên, dải tab trắng (.tabs) gồm bộ lọc (vụ, năm) và "Xuất PDF", nội dung
 * cuộn, chân tùy chọn.
 */
export function ReportScreen({
  title,
  sub,
  pdf,
  tabs,
  footer,
  children,
}: {
  title: string;
  sub: string;
  pdf?: () => readonly PdfSection[];
  /** Bộ lọc hiện trên dải tab dưới thanh trên (SeasonChips, TabButton). */
  tabs?: ReactNode;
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
  const strip =
    tabs || pdf ? (
      <TabStrip>
        {tabs}
        {pdf ? <BarAction title={vi.report.pdf} onPress={() => void run()} busy={busy} /> : null}
      </TabStrip>
    ) : null;
  return (
    <Screen
      bar={
        <>
          <AppBar title={title} sub={sub} />
          {strip}
        </>
      }
      footer={footer}
    >
      {error ? <ErrorBanner text={vi.report.pdfFailed} /> : null}
      {children}
    </Screen>
  );
}
