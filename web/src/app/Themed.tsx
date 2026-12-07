import { useMemo } from 'react';
import { MantineProvider } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { useSignedOut } from '../lib/signin';
import { theme, useLook } from '../theme/look';
import '../theme/base.css';
import '../theme/surfaces.css';
import { resolver } from '../theme/palette';
import { PreviewBar } from '../theme/PreviewBar';
import { forced, usePreview, useWear, useWorn } from '../theme/worn';
import { UndoToast } from '../ui/actions/undo';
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
  const worn = useWorn();
  const preview = usePreview();
  const themed = useMemo(() => theme(look, worn), [look.accent, look.density, look.font, worn]);
  return (
    <MantineProvider theme={themed} defaultColorScheme="auto" cssVariablesResolver={resolver} forceColorScheme={forced(worn, preview)}>
      <Notifications position="top-center" />
      {signed && <PreviewBar />}
      <UndoToast />
      {signed ? <Shell /> : <SignIn why={why} />}
      {signed && <TouchKey />}
    </MantineProvider>
  );
}
