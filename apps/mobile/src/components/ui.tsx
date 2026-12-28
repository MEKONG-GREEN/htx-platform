import { router } from 'expo-router';
import type { ReactNode } from 'react';
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  RefreshControl,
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
import { Icon } from './icons';
import { useScreenRefresh } from '@/hooks/useScreenRefresh';
import { loadErrorText } from '@/logic/offlineRead';

const IOS = Platform.OS === 'ios';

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
  close = false,
}: {
  title: string;
  sub?: string | undefined;
  right?: ReactNode;
  onBack?: (() => void) | null;
  /** Nút X "Đóng" thay mũi tên quay lại (màn nhập liệu như KiemKe). */
  close?: boolean;
}) {
  const back = onBack === undefined ? () => router.back() : onBack;
  return (
    <View style={styles.bar}>
      {back ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={close ? vi.admin.close : vi.form.back}
          onPress={back}
          style={styles.back}
        >
          {close ? (
            <Icon name="close" size={24} strokeWidth={1.8} color={color.text} />
          ) : (
            <Icon name="back" size={26} strokeWidth={2} color={color.text} />
          )}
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
      {/* Bọc phần bên phải để luôn canh giữa theo chiều dọc (Badge tự canh đầu dòng bằng alignSelf). */}
      {right ? <View style={styles.barRight}>{right}</View> : null}
    </View>
  );
}

/**
 * Khung màn: thanh trên, nội dung cuộn, chân cố định. Khi bàn phím mở, ô đang nhập được cuộn lên cho khỏi bị che:
 * iOS để ScrollView tự thêm khoảng đệm bằng chiều cao bàn phím và cuộn tới ô đang nhập; Android co chiều cao màn.
 * Vuốt xuống trên nội dung để ẩn bàn phím; kéo xuống ở đầu trang để tải lại dữ liệu của màn.
 */
export function Screen({
  bar,
  children,
  footer,
  scroll = true,
  scrollEnabled = true,
}: {
  bar?: ReactNode;
  children: ReactNode;
  footer?: ReactNode;
  scroll?: boolean;
  /** Tạm khóa cuộn (ví dụ lúc đang ký trong SignaturePad) để cử chỉ dọc không bị trang cuộn cướp. */
  scrollEnabled?: boolean;
}) {
  const { refreshing, refresh } = useScreenRefresh();
  return (
    <SafeAreaView style={styles.safe} edges={['top', 'bottom']}>
      {bar}
      <KeyboardAvoidingView style={{ flex: 1 }} behavior={IOS ? undefined : 'height'}>
        {scroll ? (
          <ScrollView
            contentContainerStyle={styles.body}
            scrollEnabled={scrollEnabled}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="interactive"
            automaticallyAdjustKeyboardInsets={IOS}
            refreshControl={
              <RefreshControl
                refreshing={refreshing}
                onRefresh={refresh}
                enabled={scrollEnabled}
                colors={[color.primary]}
                tintColor={color.primary}
              />
            }
          >
            {children}
          </ScrollView>
        ) : (
          <View style={[styles.body, { flex: 1 }]}>{children}</View>
        )}
        {footer ? <View style={styles.footer}>{footer}</View> : null}
      </KeyboardAvoidingView>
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
      <Icon name="alert" size={24} strokeWidth={2} color={color.danger} />
      <View style={{ flex: 1, gap: 2 }}>
        <Text style={styles.errorTitle}>{title}</Text>
        <Text style={styles.errorText}>{text}</Text>
      </View>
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
    <Card style={styles.kvCard}>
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
      <Card style={styles.kvCard}>
        {items.map((t, i) => (
          <View key={t} style={[styles.step, i > 0 && styles.kvLine]}>
            <View style={styles.stepNo}>
              <Text style={styles.stepNoText}>{i + 1}</Text>
            </View>
            <Text style={styles.stepText}>{t}</Text>
          </View>
        ))}
      </Card>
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
  onBack = null,
}: {
  bar: string;
  title: string;
  sub?: string | undefined;
  rows?: [string, ReactNode][];
  next?: string[];
  primary: { title: string; onPress: () => void };
  secondary?: { title: string; onPress: () => void };
  /** Nút "<" trên thanh đầu; mặc định không có (màn xong không quay lại form vừa lưu). */
  onBack?: (() => void) | null;
}) {
  return (
    <Screen
      bar={<AppBar title={bar} onBack={onBack} />}
      footer={
        <View style={{ gap: space[3] }}>
          <Button title={primary.title} onPress={primary.onPress} />
          {secondary ? <GhostButton title={secondary.title} onPress={secondary.onPress} /> : null}
        </View>
      }
    >
      <View style={styles.doneHead}>
        <View style={styles.doneCircle}>
          <Icon name="check" size={36} strokeWidth={2.6} color={color.success} />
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

/** Trạng thái tải lỗi kèm "Thử lại". Truyền `error` để báo rõ khi mất mạng mà máy chưa có bản lưu;
 * `action` là lối ra khác ngoài thử lại. */
export function LoadError({
  error,
  text = loadErrorText(error),
  onRetry,
  action,
}: {
  error?: unknown;
  text?: string;
  onRetry: () => void;
  action?: { title: string; onPress: () => void };
}) {
  return (
    <View style={[styles.center, { gap: space[3] }]}>
      <Text style={styles.muted}>{text}</Text>
      <GhostButton small title={vi.common.retry} onPress={onRetry} />
      {action ? <GhostButton small title={action.title} onPress={action.onPress} /> : null}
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

/** Bóng thẻ theo thiết kế (0 1px 3px, xanh rừng 10%). */
export const cardShadow = {
  shadowColor: color.scrimForest,
  shadowOpacity: 0.1,
  shadowRadius: 3,
  shadowOffset: { width: 0, height: 1 },
  elevation: 1,
} as const;

export const styles = StyleSheet.create({
  safe: { flex: 1, backgroundColor: color.background },
  body: { paddingHorizontal: space[4], paddingVertical: 14, gap: space[3] },
  footer: {
    paddingHorizontal: space[4],
    paddingTop: space[3],
    paddingBottom: space[3],
    backgroundColor: color.surface,
    borderTopWidth: 1,
    borderTopColor: color.divider,
  },
  bar: {
    minHeight: size.appBarHeight,
    flexDirection: 'row',
    alignItems: 'center',
    gap: space[1],
    paddingHorizontal: space[2],
    backgroundColor: color.surface,
    borderBottomWidth: 1,
    borderBottomColor: color.divider,
  },
  barRight: { alignSelf: 'center', justifyContent: 'center' },
  back: {
    width: 48,
    height: 48,
    borderRadius: radius.md,
    alignItems: 'center',
    justifyContent: 'center',
  },
  barTitle: {
    fontSize: fontSize.title,
    color: color.text,
    fontFamily: fonts.heavy,
    letterSpacing: -0.4,
  },
  barSub: { fontSize: fontSize.caption, color: color.textMuted, fontFamily: fonts.regular },
  errorBanner: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: space[3],
    backgroundColor: color.dangerSoft,
    borderColor: color.dangerBorder,
    borderWidth: 1,
    borderRadius: radius.md,
    paddingHorizontal: space[4],
    paddingVertical: space[3],
  },
  errorTitle: { color: color.danger, fontSize: 15, fontFamily: fonts.bold },
  errorText: { color: color.dangerStrong, fontSize: fontSize.small, fontFamily: fonts.regular },
  strip: {
    backgroundColor: color.primarySoft,
    borderRadius: radius.md,
    paddingHorizontal: space[4],
    paddingVertical: 10,
  },
  stripText: {
    color: color.primaryPressed,
    fontSize: fontSize.small,
    lineHeight: 20,
    fontFamily: fonts.regular,
  },
  card: {
    backgroundColor: color.surface,
    borderRadius: radius.lg,
    padding: 14,
    gap: space[3],
    ...cardShadow,
  },
  kvCard: { gap: 0, paddingVertical: space[1] },
  section: { fontSize: fontSize.small, color: color.textSecondary, fontFamily: fonts.heavy },
  ghost: {
    minHeight: size.buttonHeight,
    borderRadius: radius.md,
    borderWidth: 1.5,
    borderColor: color.primary,
    backgroundColor: color.surface,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: space[4],
  },
  ghostSmall: { minHeight: size.touchTarget, borderColor: color.border },
  ghostText: { color: color.primary, fontSize: fontSize.body, fontFamily: fonts.bold },
  link: { minHeight: size.touchTarget, justifyContent: 'center' },
  linkText: { color: color.primary, fontSize: fontSize.small, fontFamily: fonts.bold },
  kv: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    gap: space[3],
    paddingVertical: 9,
  },
  kvLine: { borderTopWidth: 1, borderTopColor: color.divider },
  kvKey: { fontSize: 15, color: color.textMuted, fontFamily: fonts.regular },
  kvValue: {
    flexShrink: 1,
    textAlign: 'right',
    fontSize: 15,
    color: color.text,
    fontFamily: fonts.bold,
  },
  step: { flexDirection: 'row', gap: space[3], alignItems: 'flex-start', paddingVertical: 10 },
  stepNo: {
    width: 24,
    height: 24,
    borderRadius: radius.pill,
    backgroundColor: color.secondarySoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  stepNoText: { color: color.secondary, fontSize: fontSize.small, fontFamily: fonts.heavy },
  stepText: {
    flex: 1,
    fontSize: 15,
    lineHeight: 21,
    color: color.text,
    fontFamily: fonts.regular,
  },
  doneHead: { alignItems: 'center', gap: space[1], paddingTop: 6, paddingHorizontal: space[2] },
  doneCircle: {
    width: 72,
    height: 72,
    borderRadius: radius.pill,
    backgroundColor: color.successSoft,
    alignItems: 'center',
    justifyContent: 'center',
    marginBottom: space[2],
  },
  doneTitle: {
    fontSize: 22,
    lineHeight: 29,
    letterSpacing: -0.4,
    color: color.text,
    fontFamily: fonts.heavy,
    textAlign: 'center',
  },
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
