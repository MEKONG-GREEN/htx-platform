import { adminDataDashboard } from '@htx/api-client';
import { formatArea, vi } from '@htx/shared';
import { Activities, Bars, Kpis, Panel } from '@/components/admin/dash';
import { Content } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { load } from '@/lib/admin';

const t = vi.adminData;

/** Artboard WebTongQuan: Bảng điều khiển của Admin (FN-32). */
export default async function WebTongQuan() {
  const d = await load((o) => adminDataDashboard(o));
  const season = d.season
    ? vi.catalog.season.name(vi.catalog.seasonKind[d.season.kind], d.season.year)
    : t.noSeason;
  return (
    <>
      <PageTop title={t.navDashboard} crumb={t.navOverview} />
      <Content>
        <Kpis
          items={[
            { title: t.kpiHtx, value: String(d.htxTotal), sub: t.kpiHtxSub(d.htxNewThisMonth) },
            {
              title: t.kpiAccounts,
              value: String(d.accounts),
              sub: t.kpiAccountsSub(d.htxAccounts, d.adminAccounts),
            },
            {
              title: t.kpiArea,
              value: formatArea(d.planAreaHa),
              sub:
                d.livestockPlans > 0
                  ? `${season} · ${t.kpiLivestock(d.livestockPlans, d.livestockHeads)}`
                  : season,
            },
            {
              title: t.kpiLinks,
              value: String(d.pendingLinks),
              sub: t.kpiLinksSub,
              href: '/admin/links',
            },
          ]}
        />
        <div className="grid min-h-0 flex-1 grid-cols-[1.4fr_1fr] gap-3.5 max-md:grid-cols-1">
          <Panel title={t.sowingTitle(season)}>
            <Bars rows={d.sowing.map((s) => ({ key: s.htxId, name: s.htxName, pct: s.pct }))} />
          </Panel>
          <Panel title={t.activities}>
            <Activities items={d.activities} />
          </Panel>
        </div>
      </Content>
    </>
  );
}
