import { useState } from 'react';
import { StyleSheet, Text, View } from 'react-native';
import Svg, { Polyline } from 'react-native-svg';
import { vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { normPoint } from '@/logic/sales';
import { fonts } from './ui';

export type Strokes = number[][][];

/** Giới hạn theo API (Signature): tối đa 200 nét, mỗi nét 2000 điểm. */
const MAX_STROKES = 200;
const MAX_POINTS = 2000;

/**
 * Khung ký bằng ngón tay (KyHopDong). Lưu nét theo tọa độ chuẩn hóa 0..1 để máy chủ vẽ lại vào bản PDF.
 * Vẽ bằng react-native-svg (G6-21).
 */
export function SignaturePad({
  strokes,
  onChange,
  disabled = false,
  invalid = false,
}: {
  strokes: Strokes;
  onChange: (next: Strokes) => void;
  disabled?: boolean;
  invalid?: boolean;
}) {
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [live, setLive] = useState<number[][] | null>(null);
  const at = (x: number, y: number) => normPoint(x, y, size.w, size.h);
  const all = live ? [...strokes, live] : strokes;
  const toPoints = (s: number[][]) =>
    s.map(([x = 0, y = 0]) => `${x * size.w},${y * size.h}`).join(' ');
  return (
    <View
      accessibilityLabel={vi.sign.signBox}
      onLayout={(e) => setSize({ w: e.nativeEvent.layout.width, h: e.nativeEvent.layout.height })}
      style={[styles.box, invalid && { borderColor: color.danger }, disabled && { opacity: 0.6 }]}
      onStartShouldSetResponder={() => !disabled && strokes.length < MAX_STROKES}
      onMoveShouldSetResponder={() => !disabled}
      onResponderGrant={(e) => setLive([at(e.nativeEvent.locationX, e.nativeEvent.locationY)])}
      onResponderMove={(e) => {
        const p = at(e.nativeEvent.locationX, e.nativeEvent.locationY);
        setLive((cur) => (cur && cur.length < MAX_POINTS ? [...cur, p] : cur));
      }}
      onResponderRelease={() => {
        if (live) onChange([...strokes, live]);
        setLive(null);
      }}
      onResponderTerminate={() => setLive(null)}
    >
      {all.length === 0 ? <Text style={styles.hint}>{vi.sign.signBox}</Text> : null}
      <Svg width={size.w} height={size.h} style={StyleSheet.absoluteFill}>
        {all.map((s, i) => (
          <Polyline
            key={i}
            points={s.length === 1 ? `${toPoints(s)} ${toPoints(s)}` : toPoints(s)}
            fill="none"
            stroke={color.text}
            strokeWidth={2.5}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        ))}
      </Svg>
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    height: 160,
    borderWidth: 2,
    borderStyle: 'dashed',
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surfaceAlt,
    alignItems: 'center',
    justifyContent: 'center',
    marginVertical: space[1],
  },
  hint: { color: color.textMuted, fontSize: fontSize.small, fontFamily: fonts.regular },
});
