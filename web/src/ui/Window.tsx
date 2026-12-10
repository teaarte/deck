import { createContext, type ReactNode } from 'react';
import { Modal } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { usePhone } from '../hooks/usePhone';
import s from './Window.module.css';

// Width is how wide a window is: narrow for a question, wide for a screen's dialog, full for a table or a picture.
export type Width = 'narrow' | 'wide' | 'full';

// InWindow is true inside a window, whose one scroller a table inside it takes.
export const InWindow = createContext(false);

// Window is every dialog of the client, full screen on a phone: its body never scrolls; its one region does, or the
// table in it, and its foot stays in sight; the page scrolls again as it starts to close. spec: SCR-044, DSCR-039
export function Window({ opened, onClose, title, width = 'wide', foot, zIndex, children, ...data }: {
  opened: boolean; onClose: () => void; title?: ReactNode; width?: Width; foot?: ReactNode; zIndex?: number; children?: ReactNode;
} & { [k: `data-${string}`]: unknown }) {
  const { t } = useTranslation();
  const phone = usePhone();
  return (
    <Modal opened={opened} onClose={onClose} title={title} size={width} fullScreen={phone} zIndex={zIndex} data-window={width} {...data}
      lockScroll={opened}
      classNames={{ root: s.root, content: s.content, header: s.header, body: s.body }} closeButtonProps={{ 'aria-label': t('Close') }}>
      <InWindow.Provider value>
        <div className={s.scroll} data-window-scroll>{children}</div>
        {foot && <div className={s.foot} data-window-foot>{foot}</div>}
      </InWindow.Provider>
    </Modal>
  );
}
