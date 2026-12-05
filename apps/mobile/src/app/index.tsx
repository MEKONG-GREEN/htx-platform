import { Redirect } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, View } from 'react-native';
import { color } from '@htx/ui-tokens';
import { loadSession } from '@/lib/session';

export default function Index() {
  const [target, setTarget] = useState<'/login' | '/home' | null>(null);

  useEffect(() => {
    void loadSession().then((s) => setTarget(s ? '/home' : '/login'));
  }, []);

  if (!target) {
    return (
      <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center' }}>
        <ActivityIndicator color={color.primary} />
      </View>
    );
  }
  return <Redirect href={target} />;
}
