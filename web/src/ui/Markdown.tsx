import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import markdownit from 'markdown-it';
import { ActionIcon, CopyButton, Tooltip, Typography } from '@mantine/core';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import s from './markdown.module.css';
import { glyph } from '../theme/scales';

// CopyCode copies the code of the block it sits in.
function CopyCode({ host }: { host: HTMLElement }) {
  const { t } = useTranslation();
  const code = host.parentElement?.querySelector('code')?.textContent ?? host.parentElement?.textContent ?? '';
  return (
    <CopyButton value={code}>{({ copied, copy }) => (
      <Tooltip label={copied ? t('Copied') : t('Copy')}>
        <ActionIcon variant="default" size="sm" onClick={copy} aria-label={t('Copy')} data-copy-code>
          {copied ? <IconCheck {...glyph('sm')} /> : <IconCopy {...glyph('sm')} />}
        </ActionIcon>
      </Tooltip>
    )}</CopyButton>
  );
}

// md renders markdown with HTML in the text escaped and links of unsafe schemes left as text.
const md = markdownit({ html: false });

// Markdown draws markdown text as HTML in which the text's own HTML is escaped; a block of code has a copy button,
// shown on hover or on a tap.
export function Markdown({ text }: { text: string }) {
  const html = useMemo(() => md.render(text), [text]);
  const [hosts, setHosts] = useState<HTMLElement[]>([]);
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const made = [...(box.current?.querySelectorAll('pre') ?? [])].map((pre) => {
      pre.tabIndex = -1;
      const host = document.createElement('span');
      host.className = s.codeTools;
      pre.appendChild(host);
      return host;
    });
    setHosts(made);
    return () => made.forEach((h) => h.remove());
  }, [html]);
  return (
    <Typography data-markdown className={s.text}>
      <div ref={box} dangerouslySetInnerHTML={{ __html: html }} />
      {hosts.map((h, i) => createPortal(<CopyCode host={h} />, h, i))}
    </Typography>
  );
}
