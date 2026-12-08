import * as Print from 'expo-print';
import { vi } from '@htx/shared';
import { color } from '@htx/ui-tokens';

const esc = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

export interface PdfSection {
  title: string;
  rows: readonly (readonly string[])[];
}

/**
 * "Xuất PDF" của từng báo cáo (FN-30): dựng trang HTML gồm các bảng số liệu đang xem rồi mở hộp in / lưu PDF của
 * điện thoại bằng expo-print (đã có từ G6), không cần API.
 */
export async function printReport(
  title: string,
  sub: string,
  sections: readonly PdfSection[],
): Promise<void> {
  const body = sections
    .map(
      (sec) =>
        `<h2>${esc(sec.title)}</h2><table>${sec.rows
          .map((r) => `<tr>${r.map((c) => `<td>${esc(c)}</td>`).join('')}</tr>`)
          .join('')}</table>`,
    )
    .join('');
  const html = `<!DOCTYPE html><html><head><meta charset="utf-8"/>
<style>
@page { size: A4; margin: 14mm; }
body { font-family: sans-serif; color: ${color.text}; font-size: 11pt; }
h1 { font-size: 16pt; margin: 0 0 2mm; }
.sub { color: ${color.textMuted}; margin: 0 0 6mm; }
h2 { font-size: 12pt; margin: 6mm 0 2mm; }
table { width: 100%; border-collapse: collapse; }
td { border-bottom: 1px solid ${color.divider}; padding: 1.5mm 2mm; }
td:not(:first-child) { text-align: right; }
</style></head><body>
<h1>${esc(title)}</h1><p class="sub">${esc(sub)}</p>${body || `<p>${esc(vi.report.empty)}</p>`}
</body></html>`;
  await Print.printAsync({ html });
}
