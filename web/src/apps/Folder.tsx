import { useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { ActionIcon, Text, Title } from '@mantine/core';
import { IconFolder, IconFolderUp } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { MenuEntry } from '../hooks/useMenu';
import { NamedIcon } from '../ui/NamedIcon';
import { Window } from '../ui/Window';
import s from './apps.module.css';
import { CardMenu } from './CardMenu';
import { FOLDER } from './layout';
import { entryHref, hue } from './Tile';
import { glyph } from '../theme/scales';

// FolderTile is a folder of modules on the home: its name over the modules it holds; a press opens it.
export function FolderTile({ name, title, modules, onOpen, extra }: { name: string; title: string; modules: MenuEntry[]; onOpen: () => void; extra?: ReactNode }) {
  return (
    <div className={s.card} data-card data-surface="card" data-app-tile data-folder={name} style={{ '--hue': hue(FOLDER + name) } as CSSProperties}>
      <button type="button" className={s.open} aria-label={title} onClick={onOpen} data-folder-opens={name} />
      <div className={s.folder}>
        <span className={s.folderHead}><IconFolder {...glyph('sm')} /><Text size="sm" fw="var(--mantine-font-weight-bold)" truncate>{title}</Text></span>
        <div className={s.folderList}>
          {modules.map((m) => (
            <span key={m.project} className={s.folderRow} data-folder-module={m.project}>
              <NamedIcon name={m.icon ?? 'box'} fallback={m.title} size="sm" /><Text size="sm" truncate>{m.title}</Text>
            </span>
          ))}
        </div>
      </div>
      {extra}
    </div>
  );
}

// FolderOpen is a folder opened over the home, its modules each a link; while the owner arranges the cards each has
// the menu that pins it to the dock and comes out to the cell it is dragged to past the folder's edge, or by its button.
export function FolderOpen({ name, title, modules, placing, onOut, onClose }: {
  name?: string; title: string; modules: MenuEntry[]; placing: boolean; onOut: (id: string, at?: { x: number; y: number }) => void; onClose: () => void;
}) {
  const { t } = useTranslation();
  const panel = useRef<HTMLDivElement>(null);
  const [menuOf, setMenuOf] = useState<string>();
  const [drag, setDrag] = useState<{ id: string; x: number; y: number; dx: number; dy: number }>();
  const up = (e: React.PointerEvent) => {
    if (!drag) return;
    setDrag(undefined);
    const r = panel.current?.getBoundingClientRect();
    if (r && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)) {
      onClose();
      onOut(drag.id, { x: e.clientX, y: e.clientY });
    }
  };
  return (
    <Window opened={!!name && modules.length > 0} onClose={onClose} title={<Title order={3} size="h4">{title}</Title>}>
      <div ref={panel} className={s.opened} data-folder-open={name} data-placing={placing || undefined} data-dragging={drag ? true : undefined}>
        {placing && <Text size="sm" c="dimmed">{t('Drag a card out of the folder to put it on the home')}</Text>}
        <div className={s.openedItems}>
          {modules.map((m) => {
            const id = m.project ?? '';
            const moving = drag?.id === id;
            const body = <><span className={s.openedIcon}><NamedIcon name={m.icon ?? 'box'} fallback={m.title} size="lg" /></span><Text size="sm" fw="var(--mantine-font-weight-medium)" lineClamp={2} ta="center">{m.title}</Text></>;
            const pin = m.pin && <CardMenu id={id} of={m.title} pin={m.pin} opened={menuOf === id} onOpened={setMenuOf} />;
            if (!placing) return <a key={id} href={entryHref(m)} className={s.openedItem} onClick={onClose} data-folder-item={id}>{body}</a>;
            return (
              <div key={id} className={s.openedItem} data-folder-item={id} data-moving={moving || undefined}
                style={moving ? { translate: `${drag.dx}px ${drag.dy}px` } : undefined}
                onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); setDrag({ id, x: e.clientX, y: e.clientY, dx: 0, dy: 0 }); }}
                onPointerMove={(e) => { if (moving) setDrag({ ...drag, dx: e.clientX - drag.x, dy: e.clientY - drag.y }); }}
                onPointerUp={up} onPointerCancel={() => setDrag(undefined)}>
                {body}
                <ActionIcon size="sm" variant="default" className={s.openedOut} onClick={() => onOut(id)} aria-label={t('Out of the folder')} title={t('Out of the folder')}
                  onPointerDown={(e) => e.stopPropagation()} data-out={id}><IconFolderUp {...glyph('sm')} /></ActionIcon>
                {pin}
              </div>
            );
          })}
        </div>
      </div>
    </Window>
  );
}
