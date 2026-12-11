'use server';

import {
  adminCatalogCloseSeason,
  adminCatalogCreateSeasonYear,
  adminCatalogUpdateSeason,
} from '@htx/api-client';
import { ENUMS } from '@htx/shared';
import { type FormState, field, href, intField, mutate } from '@/lib/admin';

const LIST = '/admin/catalog/seasons';

export async function createSeasonYear(_prev: FormState, form: FormData): Promise<FormState> {
  const year = intField(form, 'year') ?? 0;
  const seasons = ENUMS.seasonKind.map((kind) => ({
    kind,
    startsOn: field(form, `${kind}.startsOn`) ?? '',
    endsOn: field(form, `${kind}.endsOn`) ?? '',
  }));
  return mutate(
    (o) => adminCatalogCreateSeasonYear({ year, seasons }, o),
    href(LIST, { year, done: 'created' }),
  );
}

export async function updateSeason(_prev: FormState, form: FormData): Promise<FormState> {
  const id = field(form, 'id') ?? '';
  const body = { startsOn: field(form, 'startsOn') ?? '', endsOn: field(form, 'endsOn') ?? '' };
  return mutate(
    (o) => adminCatalogUpdateSeason(id, body, o),
    href(LIST, { year: field(form, 'year'), done: 'saved' }),
  );
}

export async function closeSeason(form: FormData): Promise<void> {
  const id = field(form, 'id') ?? '';
  await mutate(
    (o) => adminCatalogCloseSeason(id, o),
    href(LIST, { year: field(form, 'year'), done: 'closed' }),
  );
}
