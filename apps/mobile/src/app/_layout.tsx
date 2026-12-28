import {
  BeVietnamPro_400Regular,
  BeVietnamPro_700Bold,
  BeVietnamPro_800ExtraBold,
  useFonts,
} from '@expo-google-fonts/be-vietnam-pro';
import { focusManager, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { router, Stack } from 'expo-router';
import { AppState } from 'react-native';
import { StatusBar } from 'expo-status-bar';
import { configureApiClient } from '@htx/api-client';
import { color } from '@htx/ui-tokens';
import { useOutboxSync } from '@/hooks/useOutboxSync';
import { usePrefetchLoop } from '@/hooks/usePrefetch';
import { API_URL } from '@/lib/config';
import { setScreenData } from '@/lib/readCache';
import {
  getAccessToken,
  getHtxId,
  refreshSession,
  sessionGeneration,
  setSessionExpiredHandler,
} from '@/lib/session';
import { shouldRetryRead } from '@/logic/offlineRead';

configureApiClient({
  baseUrl: API_URL,
  getAccessToken,
  getHtxId,
  refreshSession,
  sessionId: sessionGeneration,
});

// Quay lại app thì làm mới dữ liệu đang xem (G7-09: việc mới giao, thông báo).
focusManager.setEventListener((onFocus) => {
  const sub = AppState.addEventListener('change', (state) => onFocus(state === 'active'));
  return () => sub.remove();
});

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: shouldRetryRead, staleTime: 30_000 } },
});

// Bản mới của máy chủ về sau (sóng yếu, tải trước) thay vào màn đang mở; màn chưa mở thì chỉ lưu trên máy.
setScreenData({
  has: (key) => queryClient.getQueryData(key) !== undefined,
  update: (key, data) => {
    if (queryClient.getQueryState(key)) queryClient.setQueryData(key, data);
  },
});

// Phiên hết hạn hẳn: bỏ dữ liệu của người cũ đang hiện và về màn đăng nhập.
setSessionExpiredHandler(() => {
  queryClient.clear();
  router.replace('/Main');
});

export default function RootLayout() {
  const [fontsLoaded] = useFonts({
    BeVietnamPro_400Regular,
    BeVietnamPro_700Bold,
    BeVietnamPro_800ExtraBold,
  });
  if (!fontsLoaded) return null;

  return (
    <QueryClientProvider client={queryClient}>
      <OutboxSync />
      <StatusBar style="dark" />
      <Stack
        screenOptions={{
          headerShown: false,
          contentStyle: { backgroundColor: color.background },
        }}
      />
    </QueryClientProvider>
  );
}

/** Gửi lại các thao tác ghi đang chờ trong hàng đợi (mất mạng, lỗi máy chủ); tải trước dữ liệu để dùng khi mất mạng. */
function OutboxSync() {
  useOutboxSync();
  usePrefetchLoop();
  return null;
}
