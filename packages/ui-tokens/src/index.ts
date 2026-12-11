/**
 * Token giao diện dùng chung cho mobile và web.
 *
 * Nguồn: design App HTX (màn 390px và Admin) + bộ nhận diện Mekong Green
 * (design/mekonggreen.tokens.json). App chỉ được lấy màu, cỡ chữ, bo góc từ đây;
 * ESLint chặn viết mã màu hex trong apps/.
 */

export const color = {
  /** Nút chính, tab đang chọn, chữ nhấn (brand-deep, đạt AA với chữ trắng). */
  primary: '#178011',
  primaryPressed: '#0E5C0A',
  primarySoft: '#EAF6EE',
  primaryBorder: '#9BCDA6',
  /** Màu nhận diện, chỉ dùng cho mảng màu lớn, không dùng làm nền chữ nhỏ. */
  brand: '#22B81A',
  secondary: '#0B82AD',
  secondarySoft: '#E7F4F9',

  text: '#111827',
  textSecondary: '#3F4E55',
  textMuted: '#5B6B72',
  textDisabled: '#8A979D',
  textOnPrimary: '#FFFFFF',

  background: '#F3F5F4',
  surface: '#FFFFFF',
  surfaceAlt: '#F8FAF9',
  border: '#DCE3E0',
  divider: '#E3E8E6',

  danger: '#B42318',
  dangerStrong: '#7A1A12',
  dangerSoft: '#FDF2F2',
  dangerBorder: '#F3C9C9',
  success: '#178011',
  successSoft: '#E3F4E1',
  warning: '#B54708',
  warningSoft: '#FFFAEB',

  /** Thanh bên Admin (forest-b trong bộ nhận diện) và chữ trên nền đó. */
  sidebar: '#0A3324',
  sidebarText: '#CFE8D8',
  sidebarMuted: '#7FA894',
  /** Lớp phủ tối trên ảnh nền (đầu trang Main, Trang chủ) để chữ trắng đọc được. */
  scrim: '#06140C',
  scrimForest: '#07281C',
  textShadow: 'rgba(0, 0, 0, 0.5)',
  /** Nền nhãn trung tính (Ẩn, Nháp) và dòng đang chọn trong bảng Admin. */
  neutralSoft: '#EEF1F3',
  rowHighlight: '#F4FBF6',
} as const;

export const font = {
  family: 'Be Vietnam Pro',
  familyStack: '"Be Vietnam Pro", -apple-system, "Segoe UI", Roboto, Arial, sans-serif',
  weight: { regular: '400', medium: '500', bold: '700', heavy: '800' },
} as const;

/** Cỡ chữ (px). Chữ nội dung không nhỏ hơn 14px. */
export const fontSize = {
  /**
   * Chỉ dùng cho nhãn trục và nhãn trong lòng biểu đồ (cột SVG, thanh Gantt), nơi 14px
   * không đủ chỗ. Không dùng cho chữ nội dung, nút, nhãn ô nhập.
   */
  chartLabel: 11,
  /** Chữ phụ dưới dòng chính; bằng `small` vì chữ nội dung tối thiểu 14px. */
  caption: 14,
  small: 14,
  body: 16,
  title: 19,
  heading: 24,
  display: 34,
} as const;

export const radius = { sm: 6, md: 8, lg: 12, pill: 999 } as const;

export const space = { 1: 4, 2: 8, 3: 12, 4: 16, 5: 20, 6: 24, 8: 32 } as const;

export const size = {
  /** Vùng chạm tối thiểu (px). */
  touchTarget: 44,
  inputHeight: 52,
  buttonHeight: 52,
  appBarHeight: 64,
} as const;

export const tokens = { color, font, fontSize, radius, space, size } as const;
export type ColorToken = keyof typeof color;
