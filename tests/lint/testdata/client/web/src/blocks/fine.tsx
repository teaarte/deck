import {
  upload,
  Kept,
} from '../../lib/api';
import type { Effect } from '../lib/api';
export interface Button { command: string; label: string }
export const o = (c: Choice) => ({ ...c, label: String(c.value) });
export const k = new Kept(), u = upload;
