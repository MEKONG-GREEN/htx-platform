import { router, useLocalSearchParams } from 'expo-router';
import { Linking, StyleSheet, Text, View } from 'react-native';
import type { ModuleKey } from '@htx/api-client';
import { MODULES, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { AppBar, fonts, GhostButton, KV, LoadError, Loading, Screen, Steps } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';

/** Artboard KhongCoQuyen (FN-28 AC-02): báo khóa, không hiện dữ liệu module. */
export default function KhongCoQuyen() {
  const { module } = useLocalSearchParams<{ module: string }>();
  const home = useHome();
  if (home.isPending) return <Loading />;
  if (home.isError) return <LoadError onRetry={() => void home.refetch()} />;
  const key = (MODULES as readonly string[]).includes(module) ? (module as ModuleKey) : null;
  const name = key ? vi.home.tile[key] : module;
  const m = home.data.modules.find((x) => x.module === key);
  const enabled = m?.enabled === true;
  const htx = home.data.htxName;
  return (
    <Screen
      bar={<AppBar title={name} sub={vi.noAccess.sub} />}
      footer={
        <View style={{ flexDirection: 'row', gap: space[2] }}>
          <View style={{ flex: 1 }}>
            <GhostButton
              title={vi.noAccess.sendEmail}
              onPress={() => void Linking.openURL(`mailto:${vi.contact.email}`)}
            />
          </View>
          <View style={{ flex: 1 }}>
            <Button title={vi.noAccess.toHome} onPress={() => router.replace('/TrangChu')} />
          </View>
        </View>
      }
    >
      <View style={styles.head}>
        <View style={styles.lock}>
          <Text style={styles.lockText}>🔒</Text>
        </View>
        <Text style={styles.title}>{vi.noAccess.title}</Text>
        <Text style={styles.text}>
          {enabled ? vi.noAccess.noPermText(name) : vi.noAccess.disabledText(htx, name)}
        </Text>
      </View>
      <KV
        rows={[
          [vi.noAccess.module, name],
          [
            htx,
            <Text
              key="s"
              style={[styles.state, { color: enabled ? color.success : color.warning }]}
            >
              {enabled ? vi.noAccess.on : vi.noAccess.off}
            </Text>,
          ],
          [vi.noAccess.yourPermission, vi.noAccess.none],
        ]}
      />
      <Steps
        title={vi.noAccess.need}
        items={[vi.noAccess.step1(htx), vi.noAccess.step2, vi.noAccess.step3]}
      />
      <View style={styles.contact}>
        <Text style={styles.contactText}>{vi.contact.adminByEmail}</Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  head: { alignItems: 'center', gap: space[2], paddingVertical: space[2] },
  lock: {
    width: 72,
    height: 72,
    borderRadius: radius.pill,
    backgroundColor: color.warningSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  lockText: { fontSize: fontSize.heading },
  title: { fontSize: 22, color: color.text, fontFamily: fonts.heavy, textAlign: 'center' },
  text: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    textAlign: 'center',
  },
  state: { fontSize: fontSize.small, fontFamily: fonts.bold },
  contact: { backgroundColor: color.primarySoft, borderRadius: radius.md, padding: space[3] },
  contactText: { fontSize: fontSize.small, color: color.primary, fontFamily: fonts.bold },
});
