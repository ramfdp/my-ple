export interface FinanceGuest {
  email: string;
  accepted: boolean;
  guest_name?: string | null;
}

export function guestLabel(guest: Pick<FinanceGuest, 'email' | 'guest_name'>) {
  return guest.guest_name?.trim() || guest.email;
}

export function invitation(email: string, code: string) {
  if (!code || /[^0-9]/.test(code)) throw new Error('Kode PIC harus berupa angka.');
  return { email, pic_code: code };
}
