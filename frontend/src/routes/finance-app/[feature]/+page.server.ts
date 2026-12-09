import { error } from '@sveltejs/kit';
import { financeMenu } from '$lib/finance-menu';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, parent }) => {
  await parent();
  const item = financeMenu.find(item => item.slug === params.feature);
  if (!item) error(404, 'Menu Finance App tidak ditemukan.');
  return { label: item.label };
};
