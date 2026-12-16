import {
  adminCatalogListCropGroups,
  adminCatalogListCrops,
  adminCatalogListLivestock,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { Content, TabLink, Toast, Toolbar } from '@/components/admin/ui';
import { PageTop } from '@/components/admin/page-top';
import { href, load } from '@/lib/admin';
import { CropsTab, GroupsTab } from './crop-tabs';
import { AnimalsTab, BreedsTab } from './livestock-tabs';
import { Intro, LIST, type Search, SectionSwitch, one } from './parts';
import { VarietiesTab } from './variety-tab';

const t = vi.catalog.variety;
const l = vi.catalog.livestock;

type Done = { title: string; next?: string[]; error?: boolean };

const TOASTS: Record<string, (n: string) => Done> = {
  created: (n) => ({ title: t.doneCreated(n), next: [t.doneNext] }),
  saved: (n) => ({ title: t.doneSaved(n) }),
  hidden: (n) => ({ title: t.doneHidden(n) }),
  shown: (n) => ({ title: t.doneShown(n) }),
  crop: (n) => ({ title: t.cropDone(n) }),
  cropSaved: (n) => ({ title: t.cropSaved(n) }),
  cropDeleted: (n) => ({ title: t.cropDeleted(n) }),
  cropHidden: (n) => ({ title: t.cropHidden(n) }),
  cropShown: (n) => ({ title: t.cropShown(n) }),
  group: (n) => ({ title: t.groupDone(n) }),
  groupSaved: (n) => ({ title: t.groupSaved(n) }),
  groupDeleted: (n) => ({ title: t.groupDeleted(n) }),
  livestock: (n) => ({ title: l.done(n) }),
  livestockSaved: (n) => ({ title: l.saved(n) }),
  livestockDeleted: (n) => ({ title: l.deleted(n) }),
  livestockHidden: (n) => ({ title: l.hidden(n) }),
  livestockShown: (n) => ({ title: l.shown(n) }),
  breed: (n) => ({ title: l.breedDone(n) }),
  breedSaved: (n) => ({ title: l.breedSaved(n) }),
  breedDeleted: (n) => ({ title: l.breedDeleted(n) }),
  breedHidden: (n) => ({ title: l.breedHidden(n) }),
  breedShown: (n) => ({ title: l.breedShown(n) }),
  blocked: () => ({ title: t.blocked, error: true }),
};

/** Phần Cây trồng: tab Nhóm cây (mặc định) | Cây trồng | Giống, mỗi tab một dòng giải thích (Diệu chốt 10/12). */
async function CropSection({ sp }: { sp: Search }) {
  const tabParam = one(sp.tab);
  // Mở trang là tab đầu tiên (Nhóm cây), theo thứ bậc danh mục (Diệu chốt 10/12).
  const tab = tabParam === 'varieties' || tabParam === 'crops' ? tabParam : 'groups';
  const [groups, crops] = await Promise.all([
    load((o) => adminCatalogListCropGroups(o)),
    load((o) => adminCatalogListCrops(o)),
  ]);
  const varietyTotal = crops.items.reduce((n, c) => n + c.varietyCount, 0);
  return (
    <>
      <Toolbar>
        <TabLink href={href(LIST, { tab: 'groups' })} on={tab === 'groups'}>
          {t.tabGroups} {groups.items.length}
        </TabLink>
        <TabLink href={href(LIST, { tab: 'crops' })} on={tab === 'crops'}>
          {t.tabCrops} {crops.items.length}
        </TabLink>
        <TabLink href={href(LIST, { tab: 'varieties' })} on={tab === 'varieties'}>
          {t.tabVarieties} {varietyTotal}
        </TabLink>
      </Toolbar>
      <Intro
        text={tab === 'groups' ? t.introGroups : tab === 'crops' ? t.introCrops : t.introVarieties}
      />
      {tab === 'groups' ? (
        <GroupsTab sp={sp} groups={groups.items} />
      ) : tab === 'crops' ? (
        <CropsTab sp={sp} groups={groups.items} crops={crops.items} />
      ) : (
        <VarietiesTab sp={sp} groups={groups.items} crops={crops.items} />
      )}
    </>
  );
}

/** Phần Vật nuôi: tab Vật nuôi (mặc định) | Giống (chỉ 2 cấp, không có nhóm). */
async function LivestockSection({ sp }: { sp: Search }) {
  // Mở phần Vật nuôi là tab đầu tiên (Vật nuôi).
  const animals = one(sp.tab) !== 'breeds';
  const livestock = await load((o) => adminCatalogListLivestock(o));
  const breedTotal = livestock.items.reduce((n, a) => n + a.breedCount, 0);
  return (
    <>
      <Toolbar>
        <TabLink href={href(LIST, { section: 'livestock', tab: 'animals' })} on={animals}>
          {l.tabAnimals} {livestock.items.length}
        </TabLink>
        <TabLink href={href(LIST, { section: 'livestock', tab: 'breeds' })} on={!animals}>
          {l.tabBreeds} {breedTotal}
        </TabLink>
      </Toolbar>
      <Intro text={animals ? l.introAnimals : l.introBreeds} />
      {animals ? (
        <AnimalsTab sp={sp} livestock={livestock.items} />
      ) : (
        <BreedsTab sp={sp} livestock={livestock.items} />
      )}
    </>
  );
}

/**
 * Cây trồng, giống, vật nuôi: thanh chọn phần Cây trồng | Vật nuôi (tham số section), rồi các tab theo thứ bậc danh
 * mục. Tab Giống lọc theo cropGroup, cropId (vật nuôi: livestockId) và q; tab Cây trồng lọc theo group. Bấm Sửa ở dòng
 * (edit) hoặc nút thêm (new=1) mở drawer; lưu xong quay về đúng tab và bộ lọc.
 */
export default async function VarietiesPage({
  searchParams,
}: PageProps<'/admin/catalog/varieties'>) {
  const sp = await searchParams;
  const livestock = one(sp.section) === 'livestock';
  const self = href(LIST, {
    section: livestock ? 'livestock' : undefined,
    tab: one(sp.tab),
    cropGroup: one(sp.cropGroup),
    cropId: one(sp.cropId),
    group: one(sp.group),
    livestockId: one(sp.livestockId),
    q: one(sp.q),
    page: one(sp.page),
  });
  const done = one(sp.done);
  const make = done ? TOASTS[done] : undefined;
  const toast = make ? make(one(sp.n) ?? '') : undefined;

  return (
    <>
      <PageTop title={t.title} />
      <Content>
        <SectionSwitch livestock={livestock} />
        {livestock ? <LivestockSection sp={sp} /> : <CropSection sp={sp} />}
      </Content>
      {toast ? <Toast {...toast} closeHref={self} /> : null}
    </>
  );
}
