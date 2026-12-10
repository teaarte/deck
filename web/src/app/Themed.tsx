import { useEffect, useMemo } from 'react';
import { MantineProvider } from '@mantine/core';
import { useSignedOut } from '../lib/signin';
import { theme, useLook } from '../theme/look';
import { useStill } from '../motion/still';
import '../theme/base.css';
import '../theme/surfaces.css';
import '../motion/motion.css';
import { resolver } from '../theme/palette';
import { PreviewBar } from '../theme/PreviewBar';
import { forgetDevice } from '../screen/cache';
import { forced, usePreview, useWear, useWorn } from '../theme/worn';
import { Shell } from './Shell';
import { SignIn } from './SignIn';
import { TouchKey } from './TouchKey';

// Themed wears the theme of the whole deck with what this device keeps, and follows the system color scheme unless
// the device or the theme picked one.
export function Themed() {
  const look = useLook();
  const why = useSignedOut();
  const signed = !why;
  useWear(signed);
  useEffect(() => { if (!signed) forgetDevice(); }, [signed]);
  const worn = useWorn();
  const preview = usePreview();
  const still = useStill();
  const themed = useMemo(() => theme(look, worn, still), [look.accent, look.density, look.font, worn, still]);
  return (
    <MantineProvider theme={themed} defaultColorScheme="auto" cssVariablesResolver={resolver} forceColorScheme={forced(worn, preview)}>
      {signed && <PreviewBar />}
      {signed ? <Shell /> : <SignIn why={why} />}
      {signed && <TouchKey />}
    </MantineProvider>
  );
}
