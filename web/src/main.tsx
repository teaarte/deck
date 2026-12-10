import '@mantine/core/styles.css';
import './theme/touch.css';
import './lib/signin';
import './lib/i18n';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { Themed } from './app/Themed';

// How this page came: a load, a reload, or a tab the browser discarded and loads again, for a look at a slow return.
const came = { navigation: (performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined)?.type ?? '',
  discarded: (document as Document & { wasDiscarded?: boolean }).wasDiscarded === true };
(window as unknown as { deckCame?: typeof came }).deckCame = came;
console.info('deck: page', came);

if ('serviceWorker' in navigator) void navigator.serviceWorker.register('/sw.js').catch(() => undefined);

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <Themed />
  </StrictMode>,
);
