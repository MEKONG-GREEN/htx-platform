import type { ReactNode } from 'react';
import {
  ImageBackground,
  StyleSheet,
  View,
  type ImageSourcePropType,
  type StyleProp,
  type ViewStyle,
} from 'react-native';
import Svg, { Defs, LinearGradient, Rect, Stop } from 'react-native-svg';
import { color } from '@htx/ui-tokens';

export interface ShadeStop {
  at: number;
  color: string;
  opacity: number;
}

/** Lớp phủ màn đăng nhập (thiết kế Main): tối dần xuống dưới. */
export const SHADE_LOGIN: ShadeStop[] = [
  { at: 0, color: color.scrim, opacity: 0.55 },
  { at: 1, color: color.scrimForest, opacity: 0.86 },
];

/** Lớp phủ đầu Trang chủ (thiết kế TrangChuDaiDien): tối trên, sáng giữa, tối dưới. */
export const SHADE_HOME: ShadeStop[] = [
  { at: 0, color: color.scrim, opacity: 0.55 },
  { at: 0.5, color: color.scrim, opacity: 0.25 },
  { at: 1, color: color.scrim, opacity: 0.7 },
];

interface Props {
  source: ImageSourcePropType;
  shade: ShadeStop[];
  style?: StyleProp<ViewStyle>;
  children: ReactNode;
}

/** Ảnh nền phủ kín, có lớp phủ chuyển màu để chữ trắng đọc được trên ảnh. */
export function PhotoHero({ source, shade, style, children }: Props) {
  return (
    <ImageBackground
      source={source}
      resizeMode="cover"
      style={[styles.bg, style]}
      imageStyle={StyleSheet.flatten(style)?.borderRadius ? styles.round : undefined}
      accessibilityIgnoresInvertColors
    >
      <Svg style={StyleSheet.absoluteFill} width="100%" height="100%" pointerEvents="none">
        <Defs>
          <LinearGradient id="shade" x1="0" y1="0" x2="0" y2="1">
            {shade.map((s) => (
              <Stop key={s.at} offset={s.at} stopColor={s.color} stopOpacity={s.opacity} />
            ))}
          </LinearGradient>
        </Defs>
        <Rect width="100%" height="100%" fill="url(#shade)" />
      </Svg>
      <View>{children}</View>
    </ImageBackground>
  );
}

const styles = StyleSheet.create({
  bg: { backgroundColor: color.sidebar, overflow: 'hidden' },
  round: { borderBottomLeftRadius: 24, borderBottomRightRadius: 24 },
});
