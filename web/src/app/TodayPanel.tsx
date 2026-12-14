import { useEffect, useRef, type RefObject } from 'react';
import { CloseButton } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { openTopic } from '../chat/chatStore';
import { usePhone } from '../hooks/usePhone';
import { ScreenLead } from '../screen/lead';
import { ScreenView } from '../screen/ScreenView';
import { AskCard, type Ask } from '../ui/AskCard';
import { Deki, useMascot } from '../ui/deki/Deki';
import { Compact } from '../blocks/Block';
import type { Question } from '../lib/catalog.gen';
import { go, type Route } from './router';
import s from './island.module.css';

// SWIPE is how far up a finger moves on the sheet's grip to fold it, in pixels.
const SWIPE = 40;

// UNTITLED draws Today under no heading of its own.
const UNTITLED = { untitled: true };

// UNDER_CARD is Today under the card of an ask, which holds the one accent.
const UNDER_CARD = { untitled: true, quiet: true };

// ART is Deki's height while nothing waits, a size of art, not of the scales.
const ART = 150;

// questions are the questions a module's ask puts to the owner, answered by picking.
const questions = (a: TodayAsk) => (a.questions?.length ? a.questions : undefined);

// TodayAsk is an ask as the island reads it: a question in words names its topic, one set aside is later, a module's
// question its options.
export type TodayAsk = Ask & { topic?: number; later?: boolean; questions?: Question[] | null };

// TodayPanel is Today, the island unfolded over the desktop, on a phone a sheet whose grip folds it by a swipe up; the
// ask the address names opens its card over the screen, and Deki stands while nothing waits. spec: SCR-023, DSCR-032
export function TodayPanel({ route, onFold, asks }: { route: Route; onFold: () => void; asks: TodayAsk[] }) {
  const { t } = useTranslation();
  const phone = usePhone();
  const from = useRef<number | null>(null);
  const mascot = useMascot();
  const focus = Number(route.params?.focus ?? 0);
  const ask = focus ? asks.find((a) => a.id === focus) : undefined;
  const carded = !!ask && (!ask.topic || !!questions(ask));
  const back = () => go({ screen: 'cockpit' });
  // A question in words is answered in its topic of the chat; one with options or a form, here.
  useEffect(() => {
    if (!ask?.topic || questions(ask)) return;
    openTopic(ask.topic);
    back();
  }, [ask?.topic, ask && questions(ask)]);
  // The card opens at the top of the panel, in view.
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => { if (ask) panel.current?.scrollTo({ top: 0 }); }, [ask?.id]);
  useHeadRoom(panel);
  return (
    <>
      <div ref={panel} className={s.today} data-today-panel role="region" aria-label={t('Today')}>
        {carded && (
          <div className={s.todayAsk} data-surface="block" data-today-ask={ask.id}>
            <CloseButton size="sm" className={s.todayBack} aria-label={t('Back')} onClick={back} data-today-back />
            <AskCard key={ask.id} ask={ask} onGone={back} />
          </div>
        )}
        <ScreenLead.Provider value={carded ? UNDER_CARD : UNTITLED}>
          <Compact.Provider value><ScreenView route={route} /></Compact.Provider>
        </ScreenLead.Provider>
        {mascot && !asks.some((a) => !a.later) && <div className={s.todayDeki} data-today-deki><Deki pose="done" size={ART} /></div>}
      </div>
      {phone && (
        <div className={s.grip} role="button" tabIndex={0} aria-label={t('Fold Today')} data-today-grip
          onClick={onFold} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') onFold(); }}
          onPointerDown={(e) => { from.current = e.clientY; }}
          onPointerUp={(e) => { if (from.current !== null && from.current - e.clientY > SWIPE) onFold(); from.current = null; }} />
      )}
    </>
  );
}

// useHeadRoom keeps the width of the buttons of the screen's head, laid on the first block's title line, as --deck-screen-head on
// the panel, so that line leaves the labelled button its room. spec: SCR-023
function useHeadRoom(panel: RefObject<HTMLDivElement | null>) {
  useEffect(() => {
    const p = panel.current;
    if (!p) return;
    let head: Element | null = null;
    const size = new ResizeObserver(() => {
      if (head) p.style.setProperty('--deck-screen-head', `${Math.ceil(head.getBoundingClientRect().width)}px`);
    });
    const find = () => {
      const h = p.querySelector('[data-screen-head] > :last-child');
      if (h === head) return;
      if (head) size.unobserve(head);
      head = h;
      if (h) size.observe(h);
      else p.style.removeProperty('--deck-screen-head');
    };
    const seen = new MutationObserver(find);
    seen.observe(p, { childList: true, subtree: true });
    find();
    return () => { seen.disconnect(); size.disconnect(); };
  }, [panel]);
}
