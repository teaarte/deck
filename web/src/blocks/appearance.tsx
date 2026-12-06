import { Appearance } from '../settings/Appearance';
import { plain } from '../protocol/plain';

// appearance is how deck looks on this device, or with part pushes the pushes of the device.
export const appearancePlain = plain<{ part?: string }>('appearance', (p, d) => <Appearance part={p.part} actions={d.actions ?? []} />);
