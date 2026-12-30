import { StyleSheet, Text, View } from 'react-native';
import type { LinkDataType } from '@htx/api-client';
import { vi } from '@htx/shared';
import { color, fontSize, space } from '@htx/ui-tokens';
import { Chips } from '@/components/production';
import { fonts } from '@/components/ui';

type Choice = 'allow' | 'refuse';

const CHOICES: readonly { value: Choice; label: string }[] = [
  { value: 'allow', label: vi.link.allow },
  { value: 'refuse', label: vi.link.refuse },
];

/** Mỗi loại dữ liệu một dòng "Cho xem | Không cho" (DuyetLienKet): từ chối vài loại không làm mất các loại còn lại. */
export function LinkTypeChoices({
  options,
  allowed,
  onChange,
}: {
  options: readonly LinkDataType[];
  allowed: readonly LinkDataType[];
  onChange: (allowed: LinkDataType[]) => void;
}) {
  const choose = (type: LinkDataType, choice: Choice) =>
    onChange(options.filter((o) => (o === type ? choice === 'allow' : allowed.includes(o))));
  return (
    <View>
      {options.map((type, i) => (
        <View key={type} style={[s.row, i > 0 && s.line]}>
          <Text style={s.label}>{vi.link.dataType[type]}</Text>
          <Chips<Choice>
            options={CHOICES.map((c) => ({
              ...c,
              a11yLabel: `${vi.link.dataType[type]}: ${c.label}`,
            }))}
            value={allowed.includes(type) ? 'allow' : 'refuse'}
            onChange={(c) => choose(type, c)}
          />
        </View>
      ))}
    </View>
  );
}

const s = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: space[2], paddingVertical: space[2] },
  line: { borderTopWidth: 1, borderTopColor: color.divider },
  label: { flex: 1, fontSize: fontSize.caption, color: color.text, fontFamily: fonts.regular },
});
