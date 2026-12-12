export const p = (as: Action[]) => as.find((a) => a.command === 'deck.x');
export const q = (as: Action[], name: string) => as.filter((a) => name !== a?.command);
export const r = (as: Action[]) => as.find((a) => a.role === 'all' && !!a.command);
