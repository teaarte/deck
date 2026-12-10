import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { tally } from '../lib/tally';
import { openTopic, setChatScreen } from '../chat/chatStore';
import { useFocusHandoff } from '../hooks/useFocusHandoff';
import { entryOf, type Menu, MenuContext, screenOf, useMenu } from '../hooks/useMenu';
import { usePhone } from '../hooks/usePhone';
import { setLanguage } from '../lib/i18n';
import { Apps } from '../apps/Apps';
import { preload } from '../lib/covers';
import { ScreenLead, sideSlot } from '../screen/lead';
import { ScreenView } from '../screen/ScreenView';
import s from './shell.module.css';
import { ModuleMark } from './ModuleHead';
import { Backdrop } from './Backdrop';
import { ChatPanel } from './ChatPanel';
import { Dock } from './Dock';
import { Island } from './Island';
import { ModuleLead } from './ModuleLead';
import { Places } from './Places';
import { BackButton, Toolbar } from './Toolbar';
import { dropParam, follow, followPlace, followShows, isMoving, onDesktop, onMove, usePlace, useRoute } from './router';
import { enter } from '../motion/animate';
import { still } from '../motion/still';
import { motion } from '../motion/tokens';
import { titleCount, titlePlace } from './title';
import { useChatLayout } from './useChatLayout';

// Shell is the frame of deck: the tiles or a screen under the tabs of its screens, the dock at the foot, the chat with
// the master beside it, on a phone a sheet over it, and the island over them all. It draws by no part of the address.
export function Shell() {
  useEffect(followShows, []);
  const menu = useMenu();
  tally('shell');
  const asks = menu.pulse.asks;
  useEffect(() => {
    if (!('setAppBadge' in navigator)) return;
    (asks > 0 ? navigator.setAppBadge(asks) : navigator.clearAppBadge()).catch(() => undefined);
  }, [asks]);
  useEffect(() => titleCount(menu.pulse.notes ?? 0), [menu.pulse.notes]);
  useEffect(() => { if (menu.language) setLanguage(menu.language); }, [menu.language]);
  useEffect(() => preload(menu), [menu]);
  const layout = useChatLayout();
  const { chat, setChat, full } = layout;
  const phone = usePhone();
  const [dragging, setDragging] = useState(false);
  const moveFocus = useFocusHandoff([chat]);
  useEffect(() => followPlace(setChatScreen), []);
  // ?chat=new opens a new topic, ?chat=<id> that topic: the address of a topic. spec: SCR-007, DSCR-033
  useEffect(() => follow((r) => r.params?.chat, (r) => {
    const want = r.params?.chat;
    const id = Number(want);
    if (want !== 'new' && !(Number.isInteger(id) && id > 0)) return;
    dropParam('chat');
    openTopic(want === 'new' ? 'new' : id);
  }), []);
  // A screen the owner picks shows: the chat over it, the phone's sheet or the full width, steps aside.
  useEffect(() => onMove(() => {
    if (chat && phone) setChat(false);
    else if (chat && full) layout.setFull(false);
  }), [chat, phone, full]);
  const toggle = () => { moveFocus(chat ? '[data-chat-toggle]' : '[data-chat-close]'); setChat(!chat); };
  const side = !phone && (chat || layout.leaving);
  return (
    <MenuContext.Provider value={menu}>
      <Backdrop />
      <div className={s.shell} data-full={(side && full) || undefined} data-phone={phone || undefined} data-dragging={dragging || undefined}
        style={!phone ? { gridTemplateColumns: [!(side && full) && 'minmax(0, 1fr)', side && (full ? 'minmax(0, 1fr)' : 'auto')].filter(Boolean).join(' ') } : undefined}>
        <Main menu={menu} phone={phone} />
        <Dock phone={phone} open={chat} hidden={(phone && chat) || (side && full)} onChat={toggle} />
        <ChatPanel phone={phone} layout={layout} onDragging={setDragging}
          onClose={() => { moveFocus('[data-chat-toggle]'); setChat(false); }} />
        <Island />
      </div>
    </MenuContext.Provider>
  );
}

// Main is the column of the screen: its head, the tabs of a module and the screen, or the desktop. It draws by the
// screen of the address; a dialog's or a tab's parameter draws only the screen.
function Main({ menu, phone }: { menu: Menu; phone: boolean }) {
  const { t } = useTranslation();
  const place = usePlace();
  tally('main');
  const apps = onDesktop(place);
  // The desktop, once shown, stays drawn and live under a module, hidden, so a way back to it draws and reads nothing.
  const [desk, setDesk] = useState(apps);
  if (apps && !desk) setDesk(true);
  const main = useRef<HTMLElement>(null);
  const at = `${place.project ?? ''}/${place.screen}/${place.record ?? ''}`;
  const was = useRef(at);
  useLayoutEffect(() => {
    if (was.current === at || !main.current) return;
    was.current = at;
    const cut = still() || isMoving();
    main.current.dataset.screenChange = String(cut ? 0 : motion('base'));
    const view = main.current.querySelector(apps ? ':scope > [data-apps]' : ':scope > [data-module-view]');
    if (!cut && view) enter(view);
  }, [at]);
  const entry = entryOf(menu, place.project);
  const screen = apps ? t('Desktop') : screenOf(menu, place.project, place.screen)?.title;
  useEffect(() => titlePlace([screen, place.project && entry?.title].filter(Boolean).join(' · ')), [screen, place.project, entry?.title]);
  const heading = apps ? t('deck') : place.project ? entry?.title : undefined;
  const lead = { place: place.record ? undefined : screen, ...(place.project && entry && !place.record ? { under: <ModuleLead entry={entry} /> } : {}) };
  return (
    <main ref={main} className={s.main} data-main data-main-apps={apps || undefined}>
      {phone ? (
        (heading || place.record) && (
          <header className={s.phoneHead} data-phone-head>
            <BackButton />
            {heading && place.project && entry && <ModuleMark entry={entry} />}
            {heading && <Title order={1} className={s.phoneTitle} data-phone-title>{heading}</Title>}
          </header>
        )
      ) : <Toolbar />}
      {!apps && <Places slot={sideSlot.set} />}
      {!apps && (
        <ScreenLead.Provider value={lead}>
          <div data-module-view>
            <RouteView />
          </div>
        </ScreenLead.Provider>
      )}
      {desk && <Apps hidden={!apps} />}
    </main>
  );
}

// RouteView is the screen of the address with its parameters, the one part that draws by them.
function RouteView() {
  return <ScreenView route={useRoute()} />;
}
