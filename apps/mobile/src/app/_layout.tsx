import {
  BeVietnamPro_400Regular,
  BeVietnamPro_700Bold,
  BeVietnamPro_800ExtraBold,
  useFonts,
} from '@expo-google-fonts/be-vietnam-pro';
import { focusManager, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Stack } from 'expo-router';
import { AppState } from 'react-native';
import { StatusBar } from 'expo-status-bar';
import { configureApiClient } from '@htx/api-client';
import { color } from '@htx/ui-tokens';
import { API_URL } from '@/lib/config';
import { getAccessToken, getHtxId, refreshSession } from '@/lib/session';

configureApiClient({ baseUrl: API_URL, getAccessToken, getHtxId, refreshSession });

// Quay lại app thì làm mới dữ liệu đang xem (G7-09: việc mới giao, thông báo).
focusManager.setEventListener((onFocus) => {
  const sub = AppState.addEventListener('change', (state) => onFocus(state === 'active'));
  return () => sub.remove();
});

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: 1, staleTime: 30_000 } },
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
