import { error } from '@sveltejs/kit';
import { financeMenu } from '$lib/finance-menu';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params }) => {
  if (!financeMenu.some(item => item.slug === params.feature)) error(404, 'Fitur tidak ditemukan.');
  return { feature: params.feature };
};
