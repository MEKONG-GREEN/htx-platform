import { AppState } from 'react-native';
import { prefetchDue, runPrefetch, waitAfter, type PrefetchNext } from '@/logic/prefetch';
import { download } from './readCache';
import { getHtxId, getUserId, loadSession, sessionGeneration } from './session';

/**
 * Tải trước dữ liệu để dùng khi mất mạng (nội dung và giới hạn ở src/logic/prefetch.ts). Gọi lúc vào trang chủ, khi quay
 * lại app và theo nhịp (src/hooks/usePrefetch.ts); mỗi lúc chỉ chạy một lượt.
 */
export type PrefetchState =
  { status: 'idle' } | { status: 'running' } | { status: 'ready'; at: Date };

const IDLE: PrefetchState = { status: 'idle' };

let state: PrefetchState = IDLE;
let next: PrefetchNext | null = null;
/** Người và HTX của dòng "Đã có dữ liệu" đang hiện. */
let readyOwner: string | null = null;
let running = false;
const listeners = new Set<() => void>();

function setState(next: PrefetchState): void {
  state = next;
  listeners.forEach((l) => l());
}

export const prefetchState = (): PrefetchState => state;

export function subscribePrefetch(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** Người đăng nhập, HTX và lần đăng nhập hiện tại; null khi chưa vào được trang chủ. */
async function currentOwner(): Promise<string | null> {
  const s = await loadSession();
  if (!s?.roleChosen || !s.htxId || s.user.mustChangePassword) return null;
  return ownerKey();
}

const ownerKey = () => [getUserId(), getHtxId(), sessionGeneration()].join('|');

/** Tải trước nếu đã đến hạn; đang tải, chưa đăng nhập hoặc app đang ở nền thì thôi. */
export async function prefetchIfDue(): Promise<void> {
  if (running || AppState.currentState !== 'active') return;
  running = true;
  let owner: string | null;
  try {
    owner = await currentOwner();
    if (!owner || !prefetchDue(next, owner, Date.now())) return;
    // Lượt tải lại định kỳ của cùng người: giữ dòng "Đã có dữ liệu", không nhấp nháy.
    const started = owner;
    if (readyOwner !== owner) setState({ status: 'running' });
    const result = await runPrefetch({
      get: download,
      keepGoing: () => ownerKey() === started && AppState.currentState === 'active',
    });
    const at = new Date();
    next = { owner, at: at.getTime() + waitAfter(result) };
    if (result === 'done') {
      readyOwner = owner;
      setState({ status: 'ready', at });
    } else if (readyOwner !== owner) setState(IDLE);
  } finally {
    running = false;
  }
  // Đổi tài khoản, HTX giữa lượt: lời gọi từ trang chủ mới đã bị bỏ qua vì đang chạy, nên tải tiếp cho phiên mới.
  if (ownerKey() !== owner) await prefetchIfDue();
}
