export const inventoryPath = '/finance/inventory';
export const inventoryCategories = ['Elektronik', 'Alat Ukur', 'ATK', 'APD', 'Alat Dapur', 'Lainnya', 'Peralatan Kantor', 'Kendaraan'] as const;
export const categoryRail = ['Alat Dapur', 'Alat Ukur', 'APD', 'ATK', 'Elektronik', 'Kendaraan', 'Lainnya', 'Peralatan Kantor'] as const;
export type InventoryCategory = typeof inventoryCategories[number];

export interface InventoryItem {
  id: number;
  revision: number;
  projectId: number;
  projectName: string;
  picId: string;
  name: string;
  category: InventoryCategory;
  quantity: number;
  serialNumber?: string | null;
  description?: string | null;
}

export interface InventoryFilter {
  picId?: string;
  projectId?: string;
  name?: string;
  category?: string;
  quantity?: string;
  photo?: 'with' | 'without' | '';
  description?: string;
}

const fold = (value: string) => value.trim().toLocaleLowerCase('id');
const digits = /^[0-9]+$/;
const maxQuantity = 2_147_483_647;
export function matchInventory(item: InventoryItem, search: string, filter: InventoryFilter) {
  const query = fold(search);
  const quantity = filter.quantity?.trim();
  const contains = (text: string | null | undefined, value = '') => fold(text ?? '').includes(fold(value));
  return (!query || [item.picId, item.projectName, item.name, item.category, item.quantity?.toString(), item.serialNumber,
    item.description].some(value => contains(value, query)))
    && contains(item.picId, filter.picId)
    && (!filter.projectId || String(item.projectId) === filter.projectId)
    && contains(item.name, filter.name)
    && (!filter.category || item.category === filter.category)
    && (!quantity || (digits.test(quantity) && Number(quantity) > 0 && item.quantity === Number(quantity)))
    // The inventory contract requires a photo for every item; display failures are not missing metadata.
    && filter.photo !== 'without'
    && contains(item.description, filter.description);
}

export function categoryCounts(items: InventoryItem[]) {
  const counts = Object.fromEntries(categoryRail.map(category => [category, 0])) as Record<InventoryCategory, number>;
  for (const item of items) counts[item.category]++;
  return counts;
}

export function groupInventory(items: InventoryItem[]) {
  const groups = new Map<number, { id: number; name: string; items: InventoryItem[] }>();
  for (const item of items) {
    if (!groups.has(item.projectId)) groups.set(item.projectId, { id: item.projectId, name: item.projectName, items: [] });
    groups.get(item.projectId)!.items.push(item);
  }
  return [...groups.values()].sort((a, b) => a.name.localeCompare(b.name, 'id') || a.id - b.id);
}

export interface InventoryDraft {
  projectId?: number;
  picId: string;
  name: string;
  category: InventoryCategory | '';
  quantity: string;
  serialNumber: string;
  description: string;
}

const photoTypes = ['image/jpeg', 'image/png', 'image/webp'];
export const inventoryPhotoAccept = photoTypes.join(',');
export const inventoryRevision = (item: InventoryItem) => ({ 'If-Match': `"${item.revision}"` });

export function photoError(photo: Pick<File, 'size' | 'type'>) {
  if (!photoTypes.includes(photo.type)) return 'Foto harus berformat JPEG, PNG, atau WebP.';
  return photo.size > 0 && photo.size <= 1024 * 1024 ? '' : 'File Foto tidak boleh kosong atau melebihi 1 MiB.';
}

export function inventoryError(draft: InventoryDraft, photo?: Pick<File, 'size' | 'type'>, editing = false) {
  if (!editing && (!Number.isSafeInteger(draft.projectId) || !draft.projectId || draft.projectId < 1)) return 'Pilih Nama Project.';
  if (!draft.picId.trim()) return 'PIC ID wajib diisi.';
  if (!draft.name.trim()) return 'Nama Barang wajib diisi.';
  if (!draft.category || !inventoryCategories.includes(draft.category)) return 'Pilih Kategori.';
  const quantity = draft.quantity.trim();
  if (!digits.test(quantity) || Number(quantity) < 1 || Number(quantity) > maxQuantity) return 'Jumlah harus bilangan bulat positif, maksimal 2.147.483.647.';
  if (draft.serialNumber.trim() && !digits.test(draft.serialNumber.trim())) return 'Serial Number hanya boleh berisi digit.';
  return photo ? photoError(photo) : editing ? '' : 'Foto wajib dipilih.';
}

export function inventoryBody(draft: InventoryDraft, photo?: File, editing = false) {
  const body = new FormData();
  if (!editing) body.set('projectId', String(draft.projectId));
  for (const key of ['picId', 'name', 'category', 'serialNumber', 'description'] as const) body.set(key, draft[key].trim());
  body.set('quantity', String(Number(draft.quantity)));
  if (photo) body.set('photo', photo);
  return body;
}
