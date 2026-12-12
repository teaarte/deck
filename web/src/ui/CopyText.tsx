import { ActionIcon, CopyButton, Tooltip } from '@mantine/core';
import { IconCheck, IconCopy } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { glyph } from '../theme/scales';

type Marks = { [k: `data-${string}`]: string | boolean | undefined };

// CopyText is the button that copies a text, its data marks on the button.
export function CopyText({ text, ...marks }: { text: string } & Marks) {
  const { t } = useTranslation();
  return (
    <CopyButton value={text}>{({ copied, copy }) => (
      <Tooltip label={copied ? t('Copied') : t('Copy')}>
        <ActionIcon variant="subtle" color="gray" size="sm" onClick={copy} aria-label={t('Copy')} {...marks}>
          {copied ? <IconCheck {...glyph('sm')} /> : <IconCopy {...glyph('sm')} />}
        </ActionIcon>
      </Tooltip>
    )}</CopyButton>
  );
}
