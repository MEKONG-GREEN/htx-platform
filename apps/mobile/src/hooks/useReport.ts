import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  reportConsumption,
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
    placeholderData: keepPreviousData,
    queryKey: key('sowing', f),
    queryFn: async () => (await reportSowing(params(f))).data,
  });

// Báo cáo đổi bộ lọc (mùa, cán bộ, năm): giữ số liệu cũ trong lúc tải để chip lọc không biến mất (placeholderData).
export const useDiaryReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('diary', f),
    queryFn: async () => (await reportDiary(params(f))).data,
  });

export const useYieldReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('yield', f),
    queryFn: async () => (await reportYield(params(f))).data,
  });

export const useStrawReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('straw', f),
    queryFn: async () => (await reportStraw(params(f))).data,
  });

export const useLedgerReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('ledger', f),
    queryFn: async () => (await reportLedger(params(f))).data,
  });

export const useStatsReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('stats', f),
    queryFn: async () => (await reportSeasonStats(params(f))).data,
  });

export const useMechReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('mech', f),
    queryFn: async () => (await reportMechanization(params(f))).data,
  });

export const useConsumptionReport = (f: ReportFilter) =>
  useQuery({
    placeholderData: keepPreviousData,
    queryKey: key('consumption', f),
    queryFn: async () => (await reportConsumption(params(f))).data,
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
