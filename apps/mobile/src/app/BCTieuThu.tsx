import { router } from 'expo-router';
import { useState } from 'react';
import { Text, View } from 'react-native';
import { formatArea, vi } from '@htx/shared';
import { space } from '@htx/ui-tokens';
import { SelectField } from '@/components/SelectField';
import { Check, s } from '@/components/production';
import {
  AppBar,
  Card,
  Empty,
  GhostButton,
  LoadError,
  Loading,
  Screen,
  Strip,
} from '@/components/ui';
import { useConsumption, usePlanOptions } from '@/hooks/useInventory';
import { qty } from '@/logic/inventory';
import { seasonName } from '@/logic/production';

/**
 * Vật tư tiêu thụ (FN-17 B5, BR-04, AC-03): theo kế hoạch, mỗi vật tư 3 số tách riêng Định mức / Đã xuất / Ghi trong
 * nhật ký; không tính tiền, không tự cảnh báo chênh lệch (G5-08). Xuất Excel dời G8.
 */
export default function BCTieuThu() {
  const [closed, setClosed] = useState(false);
  const plans = usePlanOptions(closed);
  const [planId, setPlanId] = useState<string | null>(null);
  const current = planId ?? plans.data?.[0]?.id ?? null;
  const c = useConsumption(current);
  if (plans.isPending) return <Loading />;
  if (plans.isError) return <LoadError onRetry={() => void plans.refetch()} />;
  return (
    <Screen
      bar={<AppBar title={vi.consumption.title} sub={vi.consumption.sub} />}
      footer={
        <GhostButton title={vi.consumption.toIssues} onPress={() => router.push('/DSPhieuXuat')} />
      }
    >
      <Strip text={vi.consumption.note} />
      <Check
        label={vi.consumption.showClosed}
        checked={closed}
        onPress={() => setClosed((v) => !v)}
      />
      {plans.data.length === 0 ? <Empty text={vi.consumption.empty} /> : null}
      {plans.data.length > 0 ? (
        <SelectField
          label={vi.consumption.plan}
          value={current}
          options={plans.data.map((p) => ({
            value: p.id,
            label: `${p.cropName} ${p.varietyName} · ${seasonName(p.seasonKind, p.seasonYear)} · ${formatArea(p.areaHa)}`,
          }))}
          onChange={setPlanId}
        />
      ) : null}
      {current && c.isPending ? <Loading /> : null}
      {c.isError ? <LoadError onRetry={() => void c.refetch()} /> : null}
      {c.data && c.data.items.length === 0 ? <Empty text={vi.consumption.noMaterials} /> : null}
      {c.data?.items.map((m) => (
        <Card key={m.materialId} style={{ gap: space[2] }}>
          <Text style={s.checkLabel}>{m.materialName}</Text>
          <View style={[s.row, { justifyContent: 'space-between' }]}>
            {(
              [
                [vi.consumption.norm, m.norm],
                [vi.consumption.issued, m.issued],
                [vi.consumption.diary, m.diary],
              ] as const
            ).map(([k, v]) => (
              <View key={k} style={{ flex: 1 }}>
                <Text style={s.muted}>{k}</Text>
                <Text style={s.strong}>{`${qty(v)} ${m.unit}`}</Text>
              </View>
            ))}
          </View>
        </Card>
      ))}
    </Screen>
  );
}
