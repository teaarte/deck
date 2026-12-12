export const a = (d: Date) => d.toLocaleTimeString('en', { hour: '2-digit' });
export const b = (n: number) => new Intl.NumberFormat('en').format(n);
export const c = (d: Date) => Intl.DateTimeFormat('en').format(d);
export const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
