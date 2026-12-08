import QRCode from 'qrcode';
import { useMemo } from 'react';
import Svg, { Path, Rect } from 'react-native-svg';
import { color } from '@htx/ui-tokens';

/** Ma trận mã QR (thư viện qrcode, G6-21) thành một path SVG: mỗi ô đen là một hình vuông 1×1. */
export function qrPath(text: string): { size: number; d: string } {
  const qr = QRCode.create(text, { errorCorrectionLevel: 'M' });
  const n = qr.modules.size;
  let d = '';
  for (let y = 0; y < n; y++) {
    for (let x = 0; x < n; x++) {
      if (qr.modules.get(x, y)) d += `M${x} ${y}h1v1h-1z`;
    }
  }
  return { size: n, d };
}

/** Mã QR vẽ bằng react-native-svg; viền trắng 4 ô theo chuẩn. */
export function QrCode({ value, size }: { value: string; size: number }) {
  const { size: n, d } = useMemo(() => qrPath(value), [value]);
  const quiet = 4;
  const box = n + quiet * 2;
  return (
    <Svg width={size} height={size} viewBox={`${-quiet} ${-quiet} ${box} ${box}`}>
      <Rect x={-quiet} y={-quiet} width={box} height={box} fill={color.surface} />
      <Path d={d} fill={color.text} />
    </Svg>
  );
}
