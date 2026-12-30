import { useQueryClient } from '@tanstack/react-query';
import { useFocusEffect } from 'expo-router';
import { useCallback, useState } from 'react';

/**
 * Làm mới dữ liệu của màn: kéo xuống thì tải lại ngay; quay lại màn (đóng màn phía trên, chuyển màn) thì tải lại phần đã
 * cũ hơn staleTime, để việc người khác vừa làm hiện lên. Form giữ nội dung đang nhập vì chỉ lấy dữ liệu lúc mở, và màn chỉ đổi sang báo lỗi khi
 * chưa từng có dữ liệu (isLoadingError), không phải khi tải lại hỏng.
 */
export function useScreenRefresh(): { refreshing: boolean; refresh: () => void } {
  const qc = useQueryClient();
  const [refreshing, setRefreshing] = useState(false);
  useFocusEffect(
    useCallback(() => {
      // cancelRefetch: false: lần đầu mở màn đang tải thì không tải lại lần nữa.
      void qc.refetchQueries({ type: 'active', stale: true }, { cancelRefetch: false });
    }, [qc]),
  );
  const refresh = useCallback(() => {
    setRefreshing(true);
    // refetchQueries không ném lỗi của từng truy vấn: màn tự hiện lỗi tải.
    void qc.refetchQueries({ type: 'active' }).finally(() => setRefreshing(false));
  }, [qc]);
  return { refreshing, refresh };
}
