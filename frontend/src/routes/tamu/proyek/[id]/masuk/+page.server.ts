import { error } from '@sveltejs/kit';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = ({ params, setHeaders }) => {
  if (!/^[1-9]\d*$/.test(params.id)) error(404, 'Proyek tidak ditemukan.');
  setHeaders({ 'cache-control': 'private, no-store' });
};
