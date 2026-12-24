import Svg, { Circle, Path, Rect } from 'react-native-svg';
import type { ModuleKey } from '@htx/api-client';
import { color as palette } from '@htx/ui-tokens';

/**
 * Bộ icon nét theo thiết kế App HTX (viewBox 24, nét 1.8, đầu tròn). Mỗi icon là danh sách hình; `Icon` vẽ chúng
 * cùng một kiểu nét để mọi màn đồng nhất.
 */
type Shape =
  { p: string } | { c: [number, number, number] } | { r: [number, number, number, number, number] };

const ICONS = {
  calendar: [{ r: [3, 5, 18, 16, 2] }, { p: 'M3 10h18M8 3v4M16 3v4' }],
  people: [
    { c: [9, 8, 3.5] },
    { p: 'M2.5 20c.8-3.5 3.3-5.5 6.5-5.5s5.7 2 6.5 5.5' },
    { p: 'M16 4.5a3.5 3.5 0 0 1 0 7M18 14.8c1.8.8 3 2.5 3.5 5.2' },
  ],
  person: [{ c: [12, 8, 4] }, { p: 'M4 21c1-4 4-6 8-6s7 2 8 6' }],
  box: [{ p: 'M3 7l9-4 9 4v10l-9 4-9-4z' }, { p: 'M3 7l9 4 9-4M12 11v10' }],
  wrench: [
    { p: 'M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2.4-.6-.6-2.4z' },
  ],
  cart: [{ p: 'M3 4h2l2.4 11h10.2L20 8H6.2' }, { c: [9, 19, 1.6] }, { c: [17, 19, 1.6] }],
  qr: [
    { r: [3, 3, 7, 7, 1] },
    { r: [14, 3, 7, 7, 1] },
    { r: [3, 14, 7, 7, 1] },
    { p: 'M14 14h3v3h-3zM20 14v.01M14 20h.01M17 20h4v-3' },
  ],
  book: [
    { p: 'M5 4a1 1 0 0 1 1-1h13v15H6a1 1 0 0 0-1 1z' },
    { p: 'M5 19a2 2 0 0 0 2 2h12v-3' },
    { p: 'M9 7h6M9 11h6' },
  ],
  clipboard: [{ r: [4, 4, 16, 17, 2] }, { p: 'M9 3h6v3H9zM8.5 12.5l2 2 4.5-4.5M8.5 18h7' }],
  link: [
    { p: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1' },
    { p: 'M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1' },
  ],
  chart: [{ p: 'M4 20V10M10 20V4M16 20v-7M22 20H2' }],
  building: [{ p: 'M3 21h18M5 21V9l7-5 7 5v12M9 21v-6h6v6' }],
  home: [{ p: 'M12 3 3 10.5V20a1 1 0 0 0 1 1h5v-6h6v6h5a1 1 0 0 0 1-1v-9.5z' }],
  chevron: [{ p: 'M9 5l7 7-7 7' }],
  back: [{ p: 'M15 5l-7 7 7 7' }],
  alert: [{ c: [12, 12, 9] }, { p: 'M12 7.5v5.5M12 16.5v.01' }],
  check: [{ p: 'M5 12.5l4.5 4.5L19 7.5' }],
  search: [{ c: [11, 11, 7] }, { p: 'M20 20l-3.5-3.5' }],
  filter: [{ p: 'M4 6h16M7 12h10M10 18h4' }],
  plus: [{ p: 'M12 5v14M5 12h14' }],
  phone: [
    {
      p: 'M5 4h4l2 5-2.5 1.5a11 11 0 0 0 5 5L15 13l5 2v4a2 2 0 0 1-2 2A16 16 0 0 1 3 6a2 2 0 0 1 2-2',
    },
  ],
  message: [{ p: 'M4 5h16v11H8l-4 4z' }],
  edit: [{ p: 'M4 20h4l10-10-4-4L4 16z' }],
  checkCircle: [{ c: [12, 12, 9] }, { p: 'M8 12.5l3 3 5-6' }],
  mic: [{ r: [9, 3, 6, 11, 3] }, { p: 'M5 11a7 7 0 0 0 14 0M12 18v3' }],
  stop: [{ r: [6, 6, 12, 12, 2] }],
  close: [{ p: 'M6 6l12 12M18 6 6 18' }],
  pin: [{ p: 'M12 21s7-6 7-11a7 7 0 0 0-14 0c0 5 7 11 7 11z' }, { c: [12, 10, 2.5] }],
  lock: [{ r: [5, 11, 14, 10, 2] }, { p: 'M8 11V8a4 4 0 0 1 8 0v3' }],
  camera: [{ p: 'M4 8h3l2-3h6l2 3h3v11H4z' }, { c: [12, 13, 3.5] }],
  download: [{ p: 'M12 4v12M7 11l5 5 5-5M4 20h16' }],
  upload: [{ p: 'M12 16V4M7 9l5-5 5 5M4 20h16' }],
  clock: [{ c: [12, 13, 8] }, { p: 'M12 9v4l2.5 2M9 2h6' }],
  warning: [{ p: 'M12 3l10 18H2z' }, { p: 'M12 10v5M12 18v.5' }],
  bell: [{ p: 'M6 16v-5a6 6 0 0 1 12 0v5l2 2H4z' }, { p: 'M10 21h4' }],
  doc: [{ p: 'M4 4h16v16H4z' }, { p: 'M8 9h8M8 13h8M8 17h5' }],
  mail: [{ r: [3, 5, 18, 14, 2] }, { p: 'M3 7l9 6 9-6' }],
  info: [{ c: [12, 12, 9] }, { p: 'M12 11v5M12 8v.01' }],
  sun: [
    { c: [12, 12, 4] },
    { p: 'M12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6 7 7M17 17l1.4 1.4M5.6 18.4 7 17M17 7l1.4-1.4' },
  ],
  cloud: [{ p: 'M7 18h10a4 4 0 0 0 0-8 5 5 0 0 0-9.6 1.8A3.1 3.1 0 0 0 7 18z' }],
  fog: [{ p: 'M5 8h14M3 12h18M5 16h14' }],
  storm: [
    { p: 'M7 16h10a4 4 0 0 0 0-8 5 5 0 0 0-9.6 1.8A3.1 3.1 0 0 0 7 16z' },
    { p: 'M12.5 17.5l-2 2.5h3l-2 2.5' },
  ],
  rain: [
    { p: 'M7 16h10a4 4 0 0 0 0-8 5 5 0 0 0-9.6 1.8A3.1 3.1 0 0 0 7 16z' },
    { p: 'M9 19l-1 2M13 19l-1 2M17 19l-1 2' },
  ],
} as const satisfies Record<string, readonly Shape[]>;

export type IconName = keyof typeof ICONS;

/** Icon theo module, đúng icon trong lưới Trang chủ và thanh tab của thiết kế. */
export const MODULE_ICON: Record<ModuleKey, IconName> = {
  plan: 'calendar',
  diary: 'book',
  staff: 'people',
  inventory: 'box',
  service: 'wrench',
  sales: 'cart',
  qr: 'qr',
  task: 'clipboard',
  linking: 'link',
  report: 'chart',
};

interface IconProps {
  name: IconName;
  size?: number;
  color?: string;
  /** Icon đặc (như "Trang chủ" đang chọn ở thanh tab) thay vì nét. */
  filled?: boolean;
  /** Độ dày nét; thiết kế dùng 1.8 cho icon thường, 2 cho nút quay lại, 2.6 cho dấu ✓ màn Xong. */
  strokeWidth?: number;
}

export function Icon({
  name,
  size = 24,
  color = palette.primary,
  filled = false,
  strokeWidth = 1.8,
}: IconProps) {
  const stroke = filled
    ? { fill: color }
    : {
        fill: 'none',
        stroke: color,
        strokeWidth,
        strokeLinecap: 'round' as const,
        strokeLinejoin: 'round' as const,
      };
  const shapes: readonly Shape[] = ICONS[name];
  return (
    <Svg width={size} height={size} viewBox="0 0 24 24" accessibilityElementsHidden>
      {shapes.map((s, i) =>
        'p' in s ? (
          <Path key={i} d={s.p} {...stroke} />
        ) : 'c' in s ? (
          <Circle key={i} cx={s.c[0]} cy={s.c[1]} r={s.c[2]} {...stroke} />
        ) : (
          <Rect
            key={i}
            x={s.r[0]}
            y={s.r[1]}
            width={s.r[2]}
            height={s.r[3]}
            rx={s.r[4]}
            {...stroke}
          />
        ),
      )}
    </Svg>
  );
}
