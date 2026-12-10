export function canUseFinance(role: unknown): boolean {
  if (typeof role !== 'string') return false;
  const normalized = role.trim().toLowerCase();
  return normalized === 'finance' || normalized === 'keuangan' || normalized === 'admin';
}
