import * as Print from 'expo-print';
import QRCode from 'qrcode';
import type { QrLabel } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color } from '@htx/ui-tokens';

const esc = (s: string) =>
  s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

/**
 * In tem QR (TemQR, G6-13): một tem trên một trang A6 (105 × 148 mm), mở hộp in của điện thoại bằng expo-print.
 * Mã QR sinh bằng thư viện qrcode dạng SVG.
 */
export async function printLabel(l: QrLabel): Promise<void> {
  const svg = await QRCode.toString(l.url, { type: 'svg', errorCorrectionLevel: 'M', margin: 2 });
  const html = `<!DOCTYPE html><html><head><meta charset="utf-8"/>
<style>
@page { size: 105mm 148mm; margin: 8mm; }
body { font-family: sans-serif; color: ${color.text}; text-align: center; margin: 0; }
.qr svg { width: 70mm; height: 70mm; }
h1 { font-size: 14pt; margin: 4mm 0 1mm; }
p { font-size: 10pt; margin: 1mm 0; }
.code { font-weight: bold; font-size: 12pt; }
</style></head><body>
<div class="qr">${svg}</div>
<h1>${esc(vi.qr.labelProduct(l.productName, l.htxName))}</h1>
<p class="code">${esc(vi.qr.labelCode(l.code))}</p>
<p>${esc(vi.qr.labelScan)}</p>
</body></html>`;
  await Print.printAsync({ html });
}
