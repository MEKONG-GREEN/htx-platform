import { router, useLocalSearchParams } from 'expo-router';
import { Linking, StyleSheet, Text, View } from 'react-native';
import type { ModuleKey } from '@htx/api-client';
import { MODULES, vi } from '@htx/shared';
import { color, fontSize, radius, space } from '@htx/ui-tokens';
import { Button } from '@/components/Button';
import { Icon } from '@/components/icons';
import { AppBar, fonts, GhostButton, KV, LoadError, Loading, Screen, Steps } from '@/components/ui';
import { useHome } from '@/hooks/usePlatform';

/** Artboard KhongCoQuyen (FN-28 AC-02): báo khóa, không hiện dữ liệu module. */
export default function KhongCoQuyen() {
  const { module } = useLocalSearchParams<{ module: string }>();
  const home = useHome();
  if (home.isPending) return <Loading />;
  if (home.isLoadingError)
    return <LoadError error={home.error} onRetry={() => void home.refetch()} />;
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
          <Icon name="lock" size={34} strokeWidth={2} color={color.warning} />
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
        <Icon name="mail" size={20} strokeWidth={2} color={color.secondary} />
        <Text style={styles.contactText}>{vi.contact.adminByEmail}</Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  head: {
    alignItems: 'center',
    gap: 10,
    paddingTop: 18,
    paddingBottom: 6,
    paddingHorizontal: space[2],
  },
  lock: {
    width: 72,
    height: 72,
    borderRadius: radius.pill,
    backgroundColor: color.warningSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  title: {
    fontSize: 20,
    lineHeight: 26,
    letterSpacing: -0.2,
    color: color.text,
    fontFamily: fonts.bold,
    textAlign: 'center',
  },
  text: {
    fontSize: 15,
    lineHeight: 22,
    color: color.textSecondary,
    fontFamily: fonts.regular,
    textAlign: 'center',
  },
  state: { fontSize: 15, fontFamily: fonts.bold },
  contact: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: color.secondarySoft,
    borderRadius: 10,
    paddingVertical: 10,
    paddingHorizontal: space[3],
  },
  contactText: {
    flex: 1,
    fontSize: fontSize.small,
    lineHeight: 20,
    color: color.secondary,
    fontFamily: fonts.bold,
  },
});
