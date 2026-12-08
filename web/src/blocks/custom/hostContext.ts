import type { McpUiHostContext, McpUiStyles } from '@modelcontextprotocol/ext-apps/app-bridge';
import i18n, { locale } from '../../lib/i18n';
import themeSchema from '../../../../schemas/theme.json';

// STANDARD are the MCP Apps style variables of the theme's catalog; the worn theme puts each on the page as --deck-host-*.
const STANDARD = Object.keys(themeSchema.catalog.standard) as (keyof McpUiStyles)[];

// hostContext is the theme of deck as MCP Apps passes it: resolved values, since the frame has none of deck's CSS.
export function hostContext(theme: 'light' | 'dark'): McpUiHostContext {
  const css = getComputedStyle(document.documentElement);
  const variables = Object.fromEntries(STANDARD
    .map((k) => [k, css.getPropertyValue(`--deck-host-${k.slice(2)}`).trim()]).filter(([, v]) => v)) as McpUiStyles;
  return { theme, styles: { variables }, displayMode: 'inline', availableDisplayModes: ['inline', 'fullscreen'], platform: 'web',
    locale: locale(), timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone };
}
