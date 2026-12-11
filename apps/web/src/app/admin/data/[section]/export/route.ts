import type { NextRequest } from 'next/server';
import { type AdminDataExportParams, adminDataExport } from '@htx/api-client';
import { isAdminDataSection } from '@htx/shared';
import { load } from '@/lib/admin';

const KEYS = [
  'tab',
  'htxId',
  'seasonId',
  'cropId',
  'livestockId',
  'planId',
  'group',
  'flag',
  'from',
  'to',
  'q',
] as const;

/**
 * Xuất Excel (theo bộ lọc, tab) hoặc CSV (toàn bộ tab theo mùa vụ) của một mục (FN-31 luồng phụ). Token Admin nằm
 * trong cookie nên tải qua web; API ghi nhật ký truy cập access.export.
 */
export async function GET(
  req: NextRequest,
  ctx: RouteContext<'/admin/data/[section]/export'>,
): Promise<Response> {
  const { section } = await ctx.params;
  if (!isAdminDataSection(section)) return new Response(null, { status: 404 });
  const sp = req.nextUrl.searchParams;
  const params: AdminDataExportParams = { format: sp.get('format') === 'csv' ? 'csv' : 'xlsx' };
  for (const k of KEYS) {
    const v = sp.get(k);
    if (v) params[k] = v;
  }
  const res = await load(async (o) => {
    const r = await adminDataExport(section, params, o);
    return { data: r };
  });
  return new Response(res.data, {
    headers: {
      'Content-Type':
        res.headers.get('Content-Type') ??
        (params.format === 'csv'
          ? 'text/csv; charset=utf-8'
          : 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'),
      'Content-Disposition':
        res.headers.get('Content-Disposition') ??
        `attachment; filename="du-lieu-${section}.${params.format}"`,
      'Cache-Control': 'no-store',
    },
  });
}
