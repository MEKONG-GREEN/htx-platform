import { useState } from 'react';
import { Modal, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import type { Crop } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Icon } from './icons';
import { DashedButton, FieldError, ListCard, ListRow } from './listParts';
import { AppBar, Card, Empty, fonts, Screen } from './ui';
import { sumAreas, type FieldErrors, type LandUseRow } from '@/logic/area';

/**
 * Khối "Diện tích sản xuất" của KhaiBaoHTX: mỗi dòng một cây trồng trong danh mục (tên, ô ha, nút bỏ), nút
 * "+ Thêm loại cây trồng" mở danh sách cây chưa chọn, dòng tổng cộng tự động.
 */
export function LandUseEditor({
  rows,
  crops,
  cropsFailed,
  errors,
  onChange,
}: {
  rows: readonly LandUseRow[];
  crops: readonly Pick<Crop, 'id' | 'name' | 'cropGroupName' | 'hidden'>[];
  cropsFailed: boolean;
  errors: FieldErrors;
  onChange: (rows: LandUseRow[]) => void;
}) {
  const [picking, setPicking] = useState(false);
  const names = new Map(crops.map((c) => [c.id, c.name]));
  const left = crops.filter((c) => !c.hidden && !rows.some((r) => r.cropId === c.id));
  const setArea = (i: number, areaHa: string) =>
    onChange(rows.map((r, j) => (j === i ? { ...r, areaHa } : r)));

  return (
    <Card>
      <Text style={st.sec}>{vi.declare.areaTitle}</Text>
      {rows.map((r, i) => {
        const name = names.get(r.cropId) ?? '';
        const err = errors[`areas.${i}.areaHa`] ?? errors[`areas.${i}.cropId`];
        return (
          <View key={r.cropId} style={[st.rowWrap, i > 0 && st.line]}>
            <View style={st.row}>
              <Text style={st.name} numberOfLines={2}>
                {name}
              </Text>
              <View style={[st.input, err ? st.inputBad : null]}>
                <TextInput
                  accessibilityLabel={vi.declare.areaOf(name)}
                  value={r.areaHa}
                  onChangeText={(v) => setArea(i, v)}
                  placeholder={vi.declare.areaPlaceholder}
                  placeholderTextColor={color.textDisabled}
                  keyboardType="decimal-pad"
                  style={st.inputText}
                />
                <Text style={st.unit}>{vi.declare.ha}</Text>
              </View>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={vi.declare.removeCrop(name)}
                onPress={() => onChange(rows.filter((_, j) => j !== i))}
                style={({ pressed }) => [st.remove, pressed && st.pressed]}
              >
                <Icon name="close" size={18} strokeWidth={2.2} color={color.textMuted} />
              </Pressable>
            </View>
            <FieldError text={err} />
          </View>
        );
      })}
      <DashedButton title={vi.declare.addCrop} onPress={() => setPicking(true)} />
      <FieldError text={errors.areas ?? (cropsFailed ? vi.declare.cropsError : undefined)} />
      <View style={st.total}>
        <Text style={st.totalLabel}>{vi.declare.total}</Text>
        <Text style={st.totalValue}>{formatArea(sumAreas(rows))}</Text>
      </View>
      <Modal visible={picking} animationType="slide" onRequestClose={() => setPicking(false)}>
        <Screen bar={<AppBar title={vi.declare.pickCrop} onBack={() => setPicking(false)} />}>
          {left.length === 0 ? (
            <Empty text={vi.declare.pickCropEmpty} />
          ) : (
            <ListCard>
              {left.map((c, i) => (
                <ListRow
                  key={c.id}
                  first={i === 0}
                  title={c.name}
                  sub={c.cropGroupName}
                  onPress={() => {
                    onChange([...rows, { cropId: c.id, areaHa: '' }]);
                    setPicking(false);
                  }}
                />
              ))}
            </ListCard>
          )}
        </Screen>
      </Modal>
    </Card>
  );
}

const st = StyleSheet.create({
  sec: {
    fontSize: fontSize.caption,
    letterSpacing: 0.8,
    textTransform: 'uppercase',
    color: color.textSecondary,
    fontFamily: fonts.heavy,
  },
  rowWrap: { gap: 6, paddingTop: space[2] },
  line: { borderTopWidth: 1, borderTopColor: color.divider },
  row: { flexDirection: 'row', alignItems: 'center', gap: space[3] },
  name: { flex: 1, fontSize: fontSize.body, color: color.text, fontFamily: fonts.bold },
  input: {
    width: 150,
    minHeight: size.inputHeight,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 14,
    borderWidth: 1.5,
    borderColor: color.border,
    borderRadius: radius.md,
    backgroundColor: color.surface,
  },
  inputBad: { borderColor: color.danger, backgroundColor: color.dangerSoft },
  inputText: {
    flex: 1,
    minHeight: size.inputHeight - 4,
    fontSize: fontSize.body,
    color: color.text,
    fontFamily: fonts.regular,
  },
  unit: { fontSize: fontSize.body, color: color.textMuted, fontFamily: fonts.regular },
  remove: {
    width: size.touchTarget,
    height: size.touchTarget,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: { backgroundColor: color.surfaceAlt },
  total: {
    flexDirection: 'row',
    alignItems: 'baseline',
    paddingTop: space[3],
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  totalLabel: {
    flex: 1,
    fontSize: fontSize.body,
    color: color.textMuted,
    fontFamily: fonts.regular,
  },
  totalValue: { fontSize: fontSize.body, color: color.text, fontFamily: fonts.heavy },
});
