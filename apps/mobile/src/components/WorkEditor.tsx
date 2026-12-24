import { Modal, StyleSheet, Text, View } from 'react-native';
import type {
  MachineSource,
  MachineUseInput,
  MaterialUse,
  SuggestedMaterial,
} from '@htx/api-client';
import { isMaterialGroupAllowed, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { Chips, RangeCalendar } from './production';
import { AppBar, Card, GhostButton, LinkButton, Screen, fonts } from './ui';
import { useMachineTypes, useMaterials } from '@/hooks/useProduction';
import { useRowKeys } from '@/hooks/useRowKeys';
import { suggestedQty } from '@/logic/production';
import type { MachineScope } from '@/logic/reads';

/** Nội dung một việc đã làm (FN-15 B4 a–c, So với quy trình, ghi chú): dùng ở xác nhận (NKVu) và SuaNhatKy. */
export interface WorkValue {
  areaHa: string;
  materials: MaterialUse[];
  machines: MachineUseInput[];
  deviation: boolean;
  note: string;
}

/** Giá trị mặc định: diện tích kế hoạch, vật tư gợi ý theo định mức, loại máy gợi ý của bước. */
export function defaultWork(
  area: string,
  suggested: readonly SuggestedMaterial[],
  machineTypeId: string | null | undefined,
): WorkValue {
  return {
    areaHa: area,
    materials: suggested.map((m) => ({ materialId: m.materialId, qty: suggestedQty(m, area) })),
    machines: machineTypeId
      ? [{ machineTypeId, machineCount: 1, source: 'own', workload: '' }]
      : [],
    deviation: false,
    note: '',
  };
}

export function WorkEditor({
  value,
  onChange,
  errors,
  plan,
}: {
  value: WorkValue;
  onChange: (v: WorkValue) => void;
  errors: Record<string, string>;
  plan: MachineScope;
}) {
  const materials = useMaterials();
  const rows = useRowKeys(value.materials.length);
  const set = (p: Partial<WorkValue>) => onChange({ ...value, ...p });
  // Vật tư theo loại kế hoạch: Thức ăn, Vắc-xin/Thuốc chỉ cho vật nuôi; vật nuôi chỉ thêm Nhiên liệu.
  const matOptions = (materials.data ?? [])
    .filter((m) => isMaterialGroupAllowed(plan.kind, m.group))
    .map((m) => ({ value: m.id, label: `${m.name} (${m.unit})` }));
  return (
    <View style={w.wrap}>
      {plan.kind === 'livestock' ? null : (
        <TextField
          label={vi.diary.areaDone}
          required
          keyboardType="decimal-pad"
          value={value.areaHa}
          onChangeText={(t) => set({ areaHa: t })}
          error={errors.areaHa}
          right={<Text style={w.unit}>{vi.catalog.workUnit.ha}</Text>}
        />
      )}
      <View style={w.head}>
        <Text style={w.label}>{vi.diary.materials}</Text>
        <Text style={w.hint}>{vi.diary.materialsNote}</Text>
      </View>
      {materials.isError ? <Text style={w.hint}>{vi.offline.listMissing}</Text> : null}
      {value.materials.map((m, i) => (
        <View key={rows.key(i)} style={w.block}>
          <SelectField
            label={vi.diary.materials}
            value={m.materialId || null}
            options={matOptions}
            onChange={(v) =>
              set({
                materials: value.materials.map((x, j) => (j === i ? { ...x, materialId: v } : x)),
              })
            }
            error={errors[`materials[${i}].materialId`]}
          />
          <TextField
            label={vi.diary.qty}
            keyboardType="decimal-pad"
            value={m.qty}
            onChangeText={(t) =>
              set({ materials: value.materials.map((x, j) => (j === i ? { ...x, qty: t } : x)) })
            }
            error={errors[`materials[${i}].qty`]}
          />
          <LinkButton
            danger
            title={vi.diary.remove}
            onPress={() => {
              rows.remove(i);
              set({ materials: value.materials.filter((_, j) => j !== i) });
            }}
          />
        </View>
      ))}
      <GhostButton
        small
        title={vi.diary.addMaterial}
        onPress={() => set({ materials: [...value.materials, { materialId: '', qty: '' }] })}
      />
      <Text style={w.label}>{vi.diary.machines}</Text>
      <MachinesEditor
        value={value.machines}
        onChange={(machines) => set({ machines })}
        errors={errors}
        plan={plan}
      />
      <Text style={w.label}>
        {vi.diary.compare}
        <Text style={w.star}> *</Text>
      </Text>
      <Chips<'same' | 'changed'>
        options={[
          { value: 'same', label: vi.diary.sameProcess },
          { value: 'changed', label: vi.diary.changed },
        ]}
        value={value.deviation ? 'changed' : 'same'}
        onChange={(v) => set({ deviation: v === 'changed' })}
      />
      <TextField
        label={vi.diary.note}
        required={value.deviation}
        placeholder={vi.diary.notePlaceholder}
        multiline
        value={value.note}
        onChangeText={(t) => set({ note: t })}
        error={errors.note}
      />
    </View>
  );
}

/**
 * Máy móc sử dụng (G4-05): loại máy theo lĩnh vực của kế hoạch (Chăn nuôi với vật nuôi, Trồng trọt theo nhóm cây),
 * số máy, nguồn máy, khối lượng công việc. Dùng ở nhật ký và sản lượng.
 */
export function MachinesEditor({
  value,
  onChange,
  errors,
  plan,
}: {
  value: MachineUseInput[];
  onChange: (v: MachineUseInput[]) => void;
  errors: Record<string, string>;
  plan: MachineScope;
}) {
  const machines = useMachineTypes(plan);
  const rows = useRowKeys(value.length);
  const machineOptions = (machines.data ?? []).map((m) => ({ value: m.id, label: m.name }));
  const unitOf = (id: string) => {
    const t = machines.data?.find((m) => m.id === id);
    return t ? vi.catalog.workUnit[t.workUnit] : '';
  };
  return (
    <View style={w.wrap}>
      {machines.isError ? <Text style={w.hint}>{vi.offline.listMissing}</Text> : null}
      {value.map((m, i) => {
        const upd = (p: Partial<MachineUseInput>) =>
          onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x)));
        return (
          <View key={rows.key(i)} style={w.block}>
            <SelectField
              label={vi.diary.machineType}
              value={m.machineTypeId || null}
              options={machineOptions}
              onChange={(v) => upd({ machineTypeId: v })}
              error={errors[`machines[${i}].machineTypeId`]}
            />
            <TextField
              label={vi.diary.machineCount}
              keyboardType="number-pad"
              value={m.machineCount ? String(m.machineCount) : ''}
              onChangeText={(t) => upd({ machineCount: Number(t.replace(/\D/g, '')) || 0 })}
              error={errors[`machines[${i}].machineCount`]}
            />
            <Text style={w.label}>{vi.diary.machineSource}</Text>
            <Chips<MachineSource>
              options={(['own', 'rented', 'staff'] as const).map((s) => ({
                value: s,
                label: vi.diary.source[s],
              }))}
              value={m.source}
              onChange={(v) => upd({ source: v })}
            />
            <TextField
              label={vi.diary.workload(unitOf(m.machineTypeId))}
              required
              keyboardType="decimal-pad"
              value={m.workload}
              onChangeText={(t) => upd({ workload: t })}
              error={errors[`machines[${i}].workload`]}
            />
            <LinkButton
              danger
              title={vi.diary.remove}
              onPress={() => {
                rows.remove(i);
                onChange(value.filter((_, j) => j !== i));
              }}
            />
          </View>
        );
      })}
      <GhostButton
        small
        title={vi.diary.addMachine}
        onPress={() =>
          onChange([...value, { machineTypeId: '', machineCount: 1, source: 'own', workload: '' }])
        }
      />
    </View>
  );
}

/**
 * Dòng vật tư, máy đã thêm mà chưa chọn loại: báo lỗi ngay ô chọn (khóa theo dòng như lỗi máy chủ), không lặng lẽ bỏ
 * dòng khi gửi. Rỗng là hợp lệ.
 */
export function workErrors(v: WorkValue): Record<string, string> {
  const out: Record<string, string> = {};
  v.materials.forEach((m, i) => {
    if (!m.materialId) out[`materials[${i}].materialId`] = vi.diary.pickMaterial;
  });
  v.machines.forEach((m, i) => {
    if (!m.machineTypeId) out[`machines[${i}].machineTypeId`] = vi.diary.pickMachine;
  });
  return out;
}

/** Chuẩn hóa nội dung trước khi gửi (dấu phẩy thập phân → dấu chấm, bỏ dòng trống). */
export function workBody(v: WorkValue) {
  const n = (s: string) => s.trim().replace(',', '.');
  return {
    areaHa: n(v.areaHa),
    deviation: v.deviation,
    note: v.note.trim() ? v.note.trim() : undefined,
    materials: v.materials
      .filter((m) => m.materialId)
      .map((m) => ({ materialId: m.materialId, qty: n(m.qty) })),
    machines: v.machines
      .filter((m) => m.machineTypeId)
      .map((m) => ({ ...m, workload: n(m.workload) })),
  };
}

/** Chọn một ngày (Ngày làm, Ngày thu hoạch). */
export function DateModal({
  visible,
  title,
  value,
  onClose,
  onPick,
}: {
  visible: boolean;
  title: string;
  value: string;
  onClose: () => void;
  onPick: (iso: string) => void;
}) {
  return (
    <Modal visible={visible} animationType="slide" onRequestClose={onClose}>
      <Screen bar={<AppBar title={title} onBack={onClose} />}>
        <Card style={w.cal}>
          <RangeCalendar
            from={value}
            to=""
            // Lịch chọn khoảng: chạm ngày sau ngày đang chọn thì ngày đó về `to`. Ô chọn một ngày nhận đúng ngày vừa chạm.
            onChange={(from, to) => {
              onPick(to || from);
              onClose();
            }}
          />
        </Card>
      </Screen>
    </Modal>
  );
}

const w = StyleSheet.create({
  wrap: { gap: space[3] },
  head: { gap: 2 },
  label: { fontSize: fontSize.small, color: color.text, fontFamily: fonts.bold },
  star: { color: color.danger },
  hint: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  unit: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    paddingHorizontal: space[2],
  },
  block: {
    gap: space[2],
    padding: space[3],
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.border,
    backgroundColor: color.surfaceAlt,
  },
  cal: { padding: space[2] },
});
