export interface FinanceProject { id: number; name: string; code?: string | null; image: string }
export function projectLabel(project: Pick<FinanceProject, 'name' | 'code'>) {
  const code = project.code?.trim();
  return code ? `${code} / ${project.name}` : project.name;
}
export function validProjectCode(code: string) {
  return !/[^0-9]/.test(code);
}
export function projectPayload(name: string, code: string, image?: string) {
  return {name: name.trim(), code, image};
}
export type ImageFilter = 'all' | 'with' | 'without';
export function filterProjects(rows: FinanceProject[], search: string, image: ImageFilter) {
  const query = search.trim().toLowerCase();
  return rows.filter(p => p.name.toLowerCase().includes(query) && (image === 'all' || Boolean(p.image) === (image === 'with')));
}
export function imageError(file?: Pick<File, 'type' | 'size'>) {
  if (!file) return '';
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) return 'Pilih gambar PNG, JPEG, atau WebP.';
  if (!file.size || file.size > 256 * 1024) return 'Gambar harus berisi data dan tidak melebihi 256 KiB.';
  return '';
}
export function readImage(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error('Gambar tidak dapat dibaca.'));
    reader.readAsDataURL(file);
  });
}
