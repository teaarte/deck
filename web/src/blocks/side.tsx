import { useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Button, Drawer, Stack } from '@mantine/core';
import { IconLayoutSidebarLeftExpand } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { usePhone } from '../hooks/usePhone';
import { Small } from './around';
import s from './blocks.module.css';
import { glyph } from '../theme/scales';
import { useSheet } from '../theme/look';

// Side is the side panel of a screen: beside its blocks on a computer, in a sheet a button in the row of the tabs
// opens on a phone, the button in the head of the screen when the frame has no row.
export function Side({ blocks, slot, children }: { blocks: ReactNode; slot?: HTMLElement | null; children: ReactNode }) {
  const { t } = useTranslation();
  const phone = usePhone();
  const sheet = useSheet('bottom');
  const [open, setOpen] = useState(false);
  const panel = <Small.Provider value><Stack gap="md">{blocks}</Stack></Small.Provider>;
  if (!phone) {
    return (
      <div className={s.withSide} data-with-side>
        <aside className={s.side} data-side aria-label={t('The panel of the screen')}>{panel}</aside>
        <div className={s.sideMain}>{children}</div>
      </div>
    );
  }
  const button = (
    <Button size="compact-sm" variant="default" leftSection={<IconLayoutSidebarLeftExpand {...glyph('sm')} />} onClick={() => setOpen(true)} data-side-open
      aria-label={t('The panel of the screen')}>
      {t('Panel')}
    </Button>
  );
  return (
    <>
      {slot ? createPortal(button, slot) : <div className={s.sideButton}>{button}</div>}
      {children}
      <Drawer opened={open} onClose={() => setOpen(false)} position="bottom" size="auto" title={t('The panel of the screen')} keepMounted data-side-sheet
        transitionProps={sheet}
        classNames={{ content: s.sideSheet }}>
        <div data-side>{panel}</div>
      </Drawer>
    </>
  );
}
