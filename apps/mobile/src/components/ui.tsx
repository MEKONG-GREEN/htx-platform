import { router } from 'expo-router';
import type { ReactNode } from 'react';
import {
  ActivityIndicator,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  View,
  type StyleProp,
  type ViewStyle,
} from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { vi } from '@htx/shared';
import { color, fontSize, radius, size, space } from '@htx/ui-tokens';
import { Button } from './Button';

export const fonts = {
  regular: 'BeVietnamPro_400Regular',
  bold: 'BeVietnamPro_700Bold',
  heavy: 'BeVietnamPro_800ExtraBold',
} as const;

/** Thanh trên của màn form: nút quay lại, tiêu đề, dòng phụ, thao tác bên phải. */
export function AppBar({
  title,
  sub,
  right,
  onBack,
}: {
  title: string;
  sub?: string | undefined;
  right?: ReactNode;
  onBack?: (() => void) | null;
}) {
  const back = onBack === undefined ? () => router.back() : onBack;
  return (
    <View style={styles.bar}>
      {back ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={vi.form.back}
          onPress={back}
          style={styles.back}
        >
          <Text style={styles.backText}>‹</Text>
        </Pressable>
      ) : null}
      <View style={{ flex: 1 }}>
        <Text style={styles.barTitle} numberOfLines={1}>
          {title}
        </Text>
        {sub ? (
          <Text style={styles.barSub} numberOfLines={1}>
            {sub}
          </Text>
        ) : null}
      </View>
      {right}
    </View>
  );
}

/** Khung màn: thanh trên, nội dung cuộn, chân cố định. */
export function Screen({
  bar,
  children,
  footer,
  scroll = true,
}: {
  bar?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  scroll?: boolean;
}) {
  return (
    <SafeAreaView style={styles.safe} edges={['top', 'bottom']}>
      {bar}
      {scroll ? (
        <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
          {children}
        </ScrollView>
      ) : (
        <View style={[styles.body, { flex: 1 }]}>{children}</View>
      )}
      {footer ? <View style={styles.footer}>{footer}</View> : null}
    </SafeAreaView>
  );
}

/** Banner lỗi đầu form: "Chưa lưu được" + "Còn N chỗ cần sửa…" (trạng thái lỗi của form). */
export function ErrorBanner({
  title = vi.form.errorTitle,
  text,
}: {
  title?: string;
  text: string;
}) {
  return (
    <View accessibilityRole="alert" style={styles.errorBanner}>
      <Text style={styles.errorTitle}>{title}</Text>
      <Text style={styles.errorText}>{text}</Text>
    </View>
  );
}

/** Dải gợi ý xanh. */
export function Strip({ text }: { text: string }) {
  return (
    <View style={styles.strip}>
      <Text style={styles.stripText}>{text}</Text>
    </View>
  );
}

export function Card({ children, style }: { children: ReactNode; style?: StyleProp<ViewStyle> }) {
  return <View style={[styles.card, style]}>{children}</View>;
}

export function SectionLabel({ text }: { text: string }) {
  return <Text style={styles.section}>{text}</Text>;
}

/** Nút viền (thao tác phụ). */
export function GhostButton({
  title,
  onPress,
  small = false,
}: {
  title: string;
  onPress: () => void;
  small?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [
        styles.ghost,
        small && styles.ghostSmall,
        pressed && { backgroundColor: color.primarySoft },
      ]}
    >
      <Text style={styles.ghostText}>{title}</Text>
    </Pressable>
  );
}

export function LinkButton({
  title,
  onPress,
  danger = false,
}: {
  title: string;
  onPress: () => void;
  danger?: boolean;
}) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={styles.link}>
      <Text style={[styles.linkText, danger && { color: color.danger }]}>{title}</Text>
    </Pressable>
  );
}

/** Dòng khóa - giá trị. */
export function KV({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <Card style={{ gap: 0, paddingVertical: space[1] }}>
      {rows.map(([k, v], i) => (
        <View key={k} style={[styles.kv, i > 0 && styles.kvLine]}>
          <Text style={styles.kvKey}>{k}</Text>
          {typeof v === 'string' ? <Text style={styles.kvValue}>{v}</Text> : v}
        </View>
      ))}
    </Card>
  );
}

/** Danh sách bước có số tròn ("Tiếp theo hệ thống sẽ", "Muốn dùng thì cần"). */
export function Steps({ title, items }: { title: string; items: string[] }) {
  return (
    <View style={{ gap: space[2] }}>
      <SectionLabel text={title} />
      {items.map((t, i) => (
        <View key={t} style={styles.step}>
          <View style={styles.stepNo}>
            <Text style={styles.stepNoText}>{i + 1}</Text>
          </View>
          <Text style={styles.stepText}>{t}</Text>
        </View>
      ))}
    </View>
  );
}

/** Màn xong (…Xong): vòng ✓, tiêu đề, dòng phụ, thẻ kv, bước tiếp theo, 2 nút dọc. */
export function DoneView({
  bar,
  title,
  sub,
  rows,
  next,
  primary,
  secondary,
}: {
  bar: string;
  title: string;
  sub?: string | undefined;
  rows?: [string, ReactNode][];
  next?: string[];
  primary: { title: string; onPress: () => void };
  secondary?: { title: string; onPress: () => void };
}) {
  return (
    <Screen
      bar={<AppBar title={bar} onBack={null} />}
      footer={
        <View style={{ gap: space[2] }}>
          <Button title={primary.title} onPress={primary.onPress} />
          {secondary ? <GhostButton title={secondary.title} onPress={secondary.onPress} /> : null}
        </View>
      }
    >
      <View style={styles.doneHead}>
        <View style={styles.doneCircle}>
          <Text style={styles.doneTick}>✓</Text>
        </View>
        <Text style={styles.doneTitle}>{title}</Text>
        {sub ? <Text style={styles.muted}>{sub}</Text> : null}
      </View>
      {rows && rows.length > 0 ? <KV rows={rows} /> : null}
      {next && next.length > 0 ? <Steps title={vi.form.nextSteps} items={next} /> : null}
    </Screen>
  );
}

/** Trạng thái đang tải. */
export function Loading() {
  return (
    <View style={styles.center}>
      <ActivityIndicator color={color.primary} />
    </View>
  );
}

/** Trạng thái tải lỗi kèm "Thử lại". */
export function LoadError({
  text = vi.form.loadFailed,
  onRetry,
}: {
  text?: string;
  onRetry: () => void;
}) {
  return (
    <View style={[styles.center, { gap: space[3] }]}>
      <Text style={styles.muted}>{text}</Text>
      <GhostButton small title={vi.common.retry} onPress={onRetry} />
    </View>
  );
}

/** Trạng thái rỗng. */
export function Empty({ text = vi.common.empty }: { text?: string }) {
  return (
    <View style={styles.center}>
      <Text style={styles.muted}>{text}</Text>
    </View>
  );
}

export const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  body: { padding: space[4], gap: space[4] },
  footer: {
    padding: space[4],
    backgroundColor: color.surface,
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  bar: {
    minHeight: size.appBarHeight,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[2],
    paddingHorizontal: space[2],
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  back: {
    width: size.touchTarget,
    height: size.touchTarget,
    alignItems: 'center',
    justifyContent: 'center',
  },
  backText: { fontSize: fontSize.heading, color: color.text, fontFamily: fonts.bold },
  barTitle: { fontSize: fontSize.title, color: color.text, fontFamily: fonts.heavy },
  barSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  errorBanner: {
    backgroundColor: color.dangerSoft,
    borderColor: color.dangerBorder,
    borderWidth: 1,
    borderRadius: radius.md,
    padding: space[3],
    gap: 2,
  },
  errorTitle: { color: color.danger, fontSize: fontSize.small, fontFamily: fonts.bold },
  errorText: { color: color.dangerStrong, fontSize: fontSize.small, fontFamily: fonts.regular },
  strip: { backgroundColor: color.primarySoft, borderRadius: radius.md, padding: space[3] },
  stripText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.regular },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: space[4],
    gap: space[4],
  },
  section: {
    fontSize: fontSize.caption,
    color: color.textMuted,
    fontFamily: fonts.bold,
    letterSpacing: 0.5,
  },
  ghost: {
    minHeight: size.buttonHeight,
    borderRadius: radius.md,
    borderWidth: 1,
    borderColor: color.border,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[4],
  },
  ghostSmall: { minHeight: size.touchTarget },
  ghostText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.bold },
  link: { minHeight: size.touchTarget, justifyContent: 'center' },
  linkText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
  kv: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: space[3],
    paddingVertical: space[3],
  },
  kvLine: { borderTopWidth: 1, borderTopColor: color.divider },
  kvKey: { fontSize: fontSize.small, color: color.textMuted, fontFamily: fonts.regular },
  kvValue: {
    flexShrink: 1,
    textAlign: 'right',
    fontSize: fontSize.small,
    color: color.text,
    fontFamily: fonts.bold,
  },
  step: { flexDirection: 'row', gap: space[3], alignItems: 'center' },
  stepNo: {
    width: 28,
    height: 28,
    borderRadius: radius.pill,
    backgroundColor: color.secondarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepNoText: { color: color.secondary, fontSize: fontSize.caption, fontFamily: fonts.bold },
  stepText: { flex: 1, fontSize: fontSize.small, color: color.text, fontFamily: fonts.regular },
  doneHead: { alignItems: 'center', gap: space[2], paddingVertical: space[4] },
  doneCircle: {
    width: 72,
    height: 72,
    borderRadius: radius.pill,
    backgroundColor: color.successSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  doneTick: { fontSize: fontSize.display, color: color.success, fontFamily: fonts.heavy },
  doneTitle: { fontSize: 22, color: color.text, fontFamily: fonts.heavy, textAlign: 'center' },
  muted: {
    fontSize: fontSize.small,
    color: color.textMuted,
    fontFamily: fonts.regular,
    textAlign: 'center',
  },
  center: {
    flex: 1,
    minHeight: 160,
    alignItems: 'center',
    justifyContent: 'center',
    padding: space[4],
  },
});
