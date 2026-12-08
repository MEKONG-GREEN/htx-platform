import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  reportDiary,
  reportLedger,
  reportMechanization,
  reportSales,
  reportSeasonStats,
  reportSeasons,
  reportSowing,
  reportStraw,
  reportYield,
  type Contract,
  type PaymentInput,
  type SowingRemindInput,
  type SowingRemindResult,
} from '@htx/api-client';
import { submit } from '@/lib/outbox';
import { htx } from './useProduction';

/** Bộ lọc chung của báo cáo (FN-30): vụ, giống, Cán bộ HTX phụ trách; null là mặc định. */
export interface ReportFilter {
  seasonId: string | null;
  varietyId?: string | null;
  staffId?: string | null;
}

const params = (f: ReportFilter) => ({
  ...(f.seasonId ? { seasonId: f.seasonId } : {}),
  ...(f.varietyId ? { varietyId: f.varietyId } : {}),
  ...(f.staffId ? { staffId: f.staffId } : {}),
});

const key = (name: string, f: ReportFilter) => ['report', name, f.seasonId, f.varietyId, f.staffId];

export const useReportSeasons = () =>
  useQuery({ queryKey: ['report', 'seasons'], queryFn: async () => (await reportSeasons()).data });

export const useSowingReport = (f: ReportFilter) =>
  useQuery({
    queryKey: key('sowing', f),
    queryFn: async () => (await reportSowing(params(f))).data,
  });

export const useDiaryReport = (f: ReportFilter) =>
  useQuery({ queryKey: key('diary', f), queryFn: async () => (await reportDiary(params(f))).data });

export const useYieldReport = (f: ReportFilter) =>
  useQuery({ queryKey: key('yield', f), queryFn: async () => (await reportYield(params(f))).data });

export const useStrawReport = (f: ReportFilter) =>
  useQuery({ queryKey: key('straw', f), queryFn: async () => (await reportStraw(params(f))).data });

export const useLedgerReport = (f: ReportFilter) =>
  useQuery({
    queryKey: key('ledger', f),
    queryFn: async () => (await reportLedger(params(f))).data,
  });

export const useStatsReport = (f: ReportFilter) =>
  useQuery({
    queryKey: key('stats', f),
    queryFn: async () => (await reportSeasonStats(params(f))).data,
  });

export const useMechReport = (f: ReportFilter) =>
  useQuery({
    queryKey: key('mech', f),
    queryFn: async () => (await reportMechanization(params(f))).data,
  });

/** Bán hàng theo năm hoặc theo vụ (BCBanHang). */
export const useSalesReport = (by: { year: number | null; seasonId: string | null }) =>
  useQuery({
    queryKey: ['report', 'sales', by.year, by.seasonId],
    queryFn: async () =>
      (
        await reportSales({
          ...(by.year ? { year: by.year } : {}),
          ...(by.seasonId ? { seasonId: by.seasonId } : {}),
        })
      ).data,
  });

/** "Gửi nhắc lại" (G8-09): thao tác ghi đi qua outbox với Idempotency-Key. */
export const useSowingRemind = () => {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: SowingRemindInput) =>
      submit<SowingRemindResult>({
        htxId: htx(),
        method: 'POST',
        path: '/v1/reports/sowing/remind',
        body: input,
      }),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
};

/** "Ghi đã thu" hợp đồng bán (G8-15), qua outbox. */
export const useContractPayment = () => {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: { id: string; body: PaymentInput }) =>
      submit<Contract>({
        htxId: htx(),
        method: 'POST',
        path: `/v1/sales/contracts/${input.id}/payments`,
        body: input.body,
      }),
    onSuccess: async () => {
      await Promise.all([['sales'], ['report']].map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
};
