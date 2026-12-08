import { Modal, View } from 'react-native';
import type {
  MachineSource,
  MachineUseInput,
  MaterialUse,
  SuggestedMaterial,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { SelectField } from './SelectField';
import { TextField } from './TextField';
import { Chips, RangeCalendar } from './production';
import { AppBar, Card, GhostButton, LinkButton, SectionLabel } from './ui';
import { useMachineTypes, useMaterials } from '@/hooks/useProduction';
import { suggestedQty } from '@/logic/production';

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
  cropGroup,
}: {
  value: WorkValue;
  onChange: (v: WorkValue) => void;
  errors: Record<string, string>;
  cropGroup: string;
}) {
  const materials = useMaterials();
  const set = (p: Partial<WorkValue>) => onChange({ ...value, ...p });
  const matOptions = (materials.data ?? []).map((m) => ({
    value: m.id,
    label: `${m.name} (${m.unit})`,
  }));
  return (
    <View style={{ gap: space[3] }}>
      <TextField
        label={vi.diary.areaDone}
        required
        keyboardType="decimal-pad"
        value={value.areaHa}
        onChangeText={(t) => set({ areaHa: t })}
        error={errors.areaHa}
        right={<SectionLabel text={vi.catalog.workUnit.ha} />}
      />
      <SectionLabel text={`${vi.diary.materials} · ${vi.diary.materialsNote}`} />
      {value.materials.map((m, i) => (
        <Card key={i} style={{ gap: space[2] }}>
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
            onPress={() => set({ materials: value.materials.filter((_, j) => j !== i) })}
          />
        </Card>
      ))}
      <GhostButton
        small
        title={vi.diary.addMaterial}
        onPress={() => set({ materials: [...value.materials, { materialId: '', qty: '' }] })}
      />
      <SectionLabel text={vi.diary.machines} />
      <MachinesEditor
        value={value.machines}
        onChange={(machines) => set({ machines })}
        errors={errors}
        cropGroup={cropGroup}
      />
      <SectionLabel text={vi.diary.compare} />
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

/** Máy móc sử dụng (G4-05): loại máy theo nhóm cây, số máy, nguồn máy, khối lượng công việc. Dùng ở nhật ký và sản lượng. */
export function MachinesEditor({
  value,
  onChange,
  errors,
  cropGroup,
}: {
  value: MachineUseInput[];
  onChange: (v: MachineUseInput[]) => void;
  errors: Record<string, string>;
  cropGroup: string;
}) {
  const machines = useMachineTypes(cropGroup);
  const machineOptions = (machines.data ?? []).map((m) => ({ value: m.id, label: m.name }));
  const unitOf = (id: string) => {
    const t = machines.data?.find((m) => m.id === id);
    return t ? vi.catalog.workUnit[t.workUnit] : '';
  };
  return (
    <View style={{ gap: space[3] }}>
      {value.map((m, i) => {
        const upd = (p: Partial<MachineUseInput>) =>
          onChange(value.map((x, j) => (j === i ? { ...x, ...p } : x)));
        return (
          <Card key={i} style={{ gap: space[2] }}>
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
            <SectionLabel text={vi.diary.machineSource} />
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
              onPress={() => onChange(value.filter((_, j) => j !== i))}
            />
          </Card>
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
      <View style={{ flex: 1, padding: space[4], gap: space[3] }}>
        <AppBar title={title} onBack={onClose} />
        <RangeCalendar
          from={value}
          to=""
          onChange={(from) => {
            onPick(from);
            onClose();
          }}
        />
      </View>
    </Modal>
  );
}
