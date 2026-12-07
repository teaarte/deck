import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Title } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { tally } from '../lib/tally';
import { openTopic, setChatScreen } from '../chat/chatStore';
import { useFocusHandoff } from '../hooks/useFocusHandoff';
import { entryOf, MenuContext, useMenu } from '../hooks/useMenu';
import { usePhone } from '../hooks/usePhone';
import { setLanguage } from '../lib/i18n';
import { Apps } from '../apps/Apps';
import { preload } from '../lib/covers';
import { ScreenLead } from '../screen/lead';
import { ScreenView } from '../screen/ScreenView';
import { PressAsks } from '../ui/actions/PressAsks';
import s from './shell.module.css';
import { ModuleMark } from './ModuleHead';
import { Backdrop } from './Backdrop';
import { ChatPanel } from './ChatPanel';
import { Island } from './Island';
import { ModuleLead } from './ModuleLead';
import { PhoneTabs } from './PhoneTabs';
import { TodayDate } from './TodayLead';
import { Places } from './Places';
import { Strip } from './Strip';
import { BackButton, Toolbar } from './Toolbar';
import { dropParam, followShows, onMove, still, useMoving, useRoute } from './router';
import { titleCount, titlePlace } from './title';
import { useChatLayout } from './useChatLayout';

// A screen change fades the new screen in over CHANGE ms; under reduced motion or with the motion off it is a cut.
const CHANGE = 260;

// Shell is the frame of deck: the tiles or a screen under the tabs of its screens, the island
// at the top, the strip at the foot, and the chat with the master beside it; on a phone the tabs of deck at its foot.
export function Shell() {
  useEffect(followShows, []);
  const { t } = useTranslation();
  const route = useRoute();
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
  const moving = useMoving();
  const layout = useChatLayout();
  const { chat, setChat, full } = layout;
  const phone = usePhone();
  const [dragging, setDragging] = useState(false);
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const apps = !route.project && route.screen === 'apps';
  const moveFocus = useFocusHandoff([chat]);
  const main = useRef<HTMLElement>(null);
  const at = `${route.project ?? ''}/${route.screen}/${route.record ?? ''}`;
  const was = useRef(at);
  useLayoutEffect(() => {
    if (was.current === at || !main.current) return;
    was.current = at;
    const cut = still() || !!moving;
    main.current.dataset.screenChange = String(cut ? 0 : CHANGE);
    const view = main.current.querySelector(':scope > [data-module-view], :scope > [data-apps]');
    if (!cut) view?.animate([{ opacity: 0 }, { opacity: 1 }], { duration: CHANGE, easing: 'ease-out' });
  }, [at]);
  useEffect(() => setChatScreen(route), [route.project, route.screen, route.record, route.params?.tab]);
  useEffect(() => {
    if (route.params?.chat !== 'new') return;
    dropParam('chat');
    openTopic('new');
  }, [route.params?.chat]);
  // A screen the owner picks shows: the chat over it, the phone's sheet or the full width, steps aside.
  useEffect(() => onMove(() => {
    if (chat && phone) setChat(false);
    else if (chat && full) layout.setFull(false);
  }), [chat, phone, full]);
  const entry = entryOf(menu, route.project);
  const screen = apps ? t('Modules') : route.screen === 'cockpit' && !route.project ? t('Today') : [...(entry?.screens ?? []), ...(entry?.extra ?? [])].find((x) => x.name === route.screen)?.title;
  useEffect(() => titlePlace([screen, route.project && entry?.title].filter(Boolean).join(' · ')), [screen, route.project, entry?.title]);
  const toggle = () => { moveFocus(chat ? '[data-chat-toggle]' : '[data-chat-close]'); setChat(!chat); };
  const side = !phone && chat;
  const heading = apps ? t('deck') : route.project ? entry?.title : undefined;
  const place = route.record ? undefined : screen;
  const lead = { slot, ...(route.project && entry && !route.record ? { under: <ModuleLead entry={entry} />, place }
    : !route.project && route.screen === 'cockpit' ? { beside: <TodayDate />, place } : { place }) };
  return (
    <MenuContext.Provider value={menu}>
      <Backdrop />
      <div className={s.shell} data-full={(side && full) || undefined} data-phone={phone || undefined} data-dragging={dragging || undefined}
        style={!phone ? { gridTemplateColumns: [!(side && full) && 'minmax(0, 1fr)', side && (full ? 'minmax(0, 1fr)' : 'auto')].filter(Boolean).join(' ') } : undefined}>
        <main ref={main} className={s.main} data-main data-main-apps={apps || undefined}>
          {phone && <Island phone />}
          {phone ? (
            (heading || route.record) && (
              <header className={s.phoneHead} data-phone-head>
                <BackButton />
                {heading && route.project && entry && <ModuleMark entry={entry} />}
                {heading && <Title order={1} className={s.phoneTitle} data-phone-title>{heading}</Title>}
              </header>
            )
          ) : <Toolbar master={<Island />} />}
          {!apps && <Places slot={setSlot} />}
          {apps ? <Apps /> : (
            <ScreenLead.Provider value={lead}>
              <div style={route.project && route.project === moving ? { viewTransitionName: 'module' } : undefined} data-module-view>
                <ScreenView route={route} />
              </div>
            </ScreenLead.Provider>
          )}
          <Strip phone={phone} open={chat} onChat={toggle} />
        </main>
        <ChatPanel phone={phone} layout={layout} onDragging={setDragging}
          onClose={() => { moveFocus('[data-chat-toggle]'); setChat(false); }} />
      </div>
      {phone && <PhoneTabs />}
      <PressAsks />
    </MenuContext.Provider>
  );
}
