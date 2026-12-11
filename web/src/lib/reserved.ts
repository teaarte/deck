// reserved are deck's own fields of a press, which the relay sets and a frame never gives.
const reserved = ['allows', 'retry_key', 'drawn', 'from_frame'];

// own is a press's input without deck's own fields.
export const own = (args: Record<string, unknown>) => Object.fromEntries(Object.entries(args).filter(([k]) => !reserved.includes(k)));
