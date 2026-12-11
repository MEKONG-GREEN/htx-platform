import type { ProcessStatus } from '@htx/shared';
import type { Tone } from '@/components/admin/ui';

export const STATUS_TONE: Record<ProcessStatus, Tone> = {
  active: 'ok',
  draft: 'neu',
  closed: 'err',
};
