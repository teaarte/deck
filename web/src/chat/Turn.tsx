import { createContext, useContext, useState } from 'react';
import { Button, Text, Tooltip, UnstyledButton } from '@mantine/core';
import { IconArrowUpRight, IconChevronDown, IconChevronUp, IconCurrencyDollar } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import type { ChatData } from './chatData';
import { useClock } from '../hooks/useClock';
import { clock, toneColor } from '../lib/format';
import { ActionIconButton } from '../ui/actions/ActionIconButton';
import { actPose, Deki, DekiHead, useMascot } from '../ui/deki/Deki';
import { Glyph } from '../ui/Glyph';
import { Logo } from '../ui/logo/Logo';
import { usePress } from '../ui/actions/usePress';
import s from './chat.module.css';
import { control, glyph, type Step } from '../theme/scales';

type TurnValue = NonNullable<ChatData['turn']>;

// PaidModels are the models priced in deck's settings, by name, for the marks of the chat.
export const PaidModels = createContext<Record<string, boolean>>({});

// PaidSign is the sign of a model that costs money a call.
export function PaidSign({ size = 'xs' }: { size?: Step }) {
  const { t } = useTranslation();
  return <span className={s.paid} role="img" aria-label={t('Paid model')} title={t('Paid model')} data-paid><IconCurrencyDollar {...glyph(size)} /></span>;
}

// ModelMark is a model as its mark, its full name on hover, with the sign of a paid one.
export function ModelMark({ name, logo, size = 'sm' }: { name: string; logo?: string; size?: Step }) {
  const paid = useContext(PaidModels);
  return (
    <Tooltip label={name} withinPortal>
      <span className={s.modelMark} role="img" aria-label={name} data-model-mark={name}>
        <Logo names={logo || name} size={size} />
        {paid[name] && <PaidSign />}
      </span>
    </Tooltip>
  );
}

type Call = { key: string; mark: string; doing?: string; title: string; failed?: boolean };

// calls are the calls of the log, one line each: what it does and how it ended.
function calls(lines: TurnValue['lines']): Call[] {
  const ended = new Map(lines.filter((l) => l.kind === 'tool_update' && l.id).map((l) => [l.id!, l.status]));
  return lines.map((l, i) => ({ l, i })).filter(({ l }) => l.kind === 'tool' && (l.title || l.doing)).map(({ l, i }) => {
    const status = l.id ? ended.get(l.id) : undefined;
    return { key: String(i), mark: status === 'failed' ? '✗' : status ? '✓' : '›', doing: l.doing, title: l.title ?? '', failed: status === 'failed' };
  });
}

// Stop is the red word that stops the reply.
function Stop({ act }: { act: Action }) {
  const { busy, label, send } = usePress(act);
  return <Button size="xs" color="red" variant="light" loading={busy} onClick={() => void send()} data-verb={act.verb}>{label}</Button>;
}

// Turn is the reply going on in one line: what it does now with a timer, the mark of its model and Stop; a press on
// the line opens its calls, one line each.
export function Turn({ turn }: { turn: TurnValue }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const log = usePress(turn.open ?? {});
  const running = turn.state === 'running';
  const mascot = useMascot();
  const lines = calls(turn.lines);
  const tick = useClock(1000, running);
  const started = turn.started_at ? Date.parse(turn.started_at) : NaN;
  const more = lines.length > 0;
  return (
    <div className={s.turn} data-turn={turn.state}>
      <div className={s.turnHead} data-turn-head data-live={running || undefined} data-open={open || undefined}>
        <UnstyledButton className={s.turnFold} disabled={!more} onClick={() => setOpen(!open)} aria-expanded={more ? open : undefined} data-turn-fold={more || undefined}>
          <span className={s.turnMark}>
            {!mascot ? <Glyph busy={running} /> : running || turn.waits ? <Deki pose={actPose(turn.now.act)} size={control('xs')} />
              : <DekiHead size={control('xs')} />}
          </span>
          <Text size="sm" fw="var(--mantine-font-weight-medium)" truncate className="deck-grow" c={running && !turn.waits ? undefined : toneColor(turn.tone)} data-turn-now data-act={turn.now.act}>{turn.now.text}</Text>
          {running && !Number.isNaN(started) && <Text size="xs" c="dimmed" className={s.turnFact} data-turn-timer>{clock(Math.max(0, (tick - started) / 1000))}</Text>}
          {turn.provider && <span className={s.turnModel} data-turn-model={turn.provider}><ModelMark name={turn.provider} logo={turn.logo} /></span>}
          {more && <span className={s.turnChevron} aria-hidden>{open ? <IconChevronUp {...glyph('sm')} /> : <IconChevronDown {...glyph('sm')} />}</span>}
        </UnstyledButton>
        {turn.stop && <Stop act={turn.stop} />}
      </div>
      {open && (
        <div className={s.turnBody} data-turn-open>
          {lines.length > 0 && (
            <div className={s.log} data-turn-log>
              <div className={s.logLines} role={turn.open ? 'button' : undefined} tabIndex={turn.open ? 0 : undefined}
                aria-label={turn.open ? t('Open the whole log') : undefined} title={turn.open ? t('Open the whole log') : undefined}
                onClick={() => turn.open && void log.send()} onKeyDown={(e) => { if (turn.open && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); void log.send(); } }}>
                {lines.map((l) => (
                  <div key={l.key} className={s.logLine} data-failed={l.failed || undefined} data-turn-line>
                    {l.mark} {l.doing && <span className={s.callDoing}>{l.doing}</span>}{l.doing && l.title ? ' · ' : ''}{l.title}
                  </div>
                ))}
              </div>
              {turn.open && <div className={s.logButtons}><ActionIconButton act={turn.open} variant="default" icon={<IconArrowUpRight {...glyph('sm')} />} /></div>}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
