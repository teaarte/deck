import { IconActivity, IconSparkles } from '@tabler/icons-react';
import { glyph } from '../theme/scales';

// Glyph is the mark of the master: sparkles when it rests, the sign of work while it works; it does not move.
export function Glyph({ busy }: { busy: boolean }) {
  return busy ? <IconActivity {...glyph('sm')} data-glyph-busy /> : <IconSparkles {...glyph('sm')} />;
}
