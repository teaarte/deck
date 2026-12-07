import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { liveRead } from '../../lib/live';
import { createStore, useStore } from '../../lib/store';
import { useLook } from '../../theme/look';
import s from './deki.module.css';

// Pose is the state the mascot shows, one of the six fixed states, a frame each. spec: SCR-038
export type Pose = 'idle' | 'thinking' | 'working' | 'waiting' | 'done' | 'error';

// Mascot is what deck.mascot_get gives: its name and its frames, none while it is today's Deki.
type Mascot = { name: string; frames?: Record<Pose, string> };

// DEKI are today's Deki's pictures of the states, and its face.
const DEKI: Record<Pose, string> = { idle: '/deki/chill.webp', thinking: '/deki/think.webp', working: '/deki/work.webp',
  waiting: '/deki/point.webp', done: '/deki/done.webp', error: '/deki/worry.webp' };
const FACE = '/deki/avatar.webp';

// setting is the mascot of the workspace, read once for the page in its language; its pictures load once.
const setting = createStore<Mascot | undefined>(undefined);
let reading: { lang: string; stop: () => void } | undefined;
const load = (frames: Record<Pose, string>) => Object.values(frames).forEach((src) => { new Image().src = src; });
load(DEKI);

// useSetting is the mascot of the workspace, undefined until it is read.
function useSetting() {
  const lang = useTranslation().i18n.language;
  useEffect(() => {
    if (reading?.lang === lang) return;
    reading?.stop();
    reading = { lang, stop: liveRead<Mascot>('deck.mascot_get', {}, (m) => { if (m.frames) load(m.frames); setting.set(m); }) };
  }, [lang]);
  return useStore(setting);
}

// STATES are the states of the mascot by the attention's state, or the pulse's word for it.
const STATES: Record<string, Pose> = { idle: 'idle', calm: 'idle', working: 'working', running: 'working', chat: 'thinking',
  talking: 'thinking', ask: 'waiting', asks: 'waiting', done: 'done', error: 'error', errors: 'error' };

// poseOf is the state of the mascot for a state of the attention or the pulse.
export const poseOf = (state: string): Pose => STATES[state] ?? 'idle';

// ACTS are the states of what a turn of the chat does now, by its kind the server says.
const ACTS: Record<string, Pose> = { think: 'thinking', read: 'working', search: 'working', draw: 'working', write: 'working',
  work: 'working', wait: 'waiting' };

// actPose is the state of the mascot in a turn of the chat by the kind of what it does now.
export const actPose = (act: string): Pose => ACTS[act] ?? 'thinking';

// useMascot says whether this device shows the mascot.
export const useMascot = () => useLook().mascot;

// useMasterName is what the master is called: the mascot's name while the mascot is on.
export function useMasterName() {
  const { t } = useTranslation();
  const name = useSetting()?.name;
  return useMascot() ? name || t('Deki') : t('Master');
}

// still is the motion off: by the owner on this device or by the system.
const stillAll = (motion: boolean) => !motion || matchMedia('(prefers-reduced-motion: reduce)').matches;

// Picture is one pose drawn, moving the way it moves unless still; one leaving fades out under the next. Its motion
// plays again at each wake and each new pose, without the picture coming in again.
function Picture({ pose, src, size, still, leaving, wake = 0 }: { pose: Pose; src: string; size: number; still?: boolean; leaving?: boolean; wake?: number }) {
  const ref = useRef<HTMLSpanElement>(null);
  const first = useRef(true);
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    const el = ref.current;
    if (!el) return;
    el.style.animation = 'none';
    void el.offsetWidth;
    el.style.animation = '';
  }, [wake, pose]);
  return (
    <span ref={ref} className={s.pose} data-still={still || undefined}
      data-leaving={leaving || undefined} data-pose={pose} data-deki={leaving ? undefined : pose}>
      <img src={src} alt="" height={size} style={{ height: size }} />
    </span>
  );
}

// Deki is the mascot in a state, by the frames of its setting or today's Deki's, size pixels high. A new picture comes
// in over the one before as it fades; its motion plays a few times and rests, again at each wake.
export function Deki({ pose, size, still, wake = 0 }: { pose: Pose; size: number; still?: boolean; wake?: number }) {
  const mascot = useMascot();
  const frames = useSetting()?.frames ?? DEKI;
  const { motion } = useLook();
  const last = useRef(pose);
  const [was, setWas] = useState<Pose>();
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => {
    if (last.current === pose) return;
    const before = last.current;
    last.current = pose;
    clearTimeout(timer.current);
    if (before === pose || stillAll(motion)) {
      setWas(undefined);
      return;
    }
    setWas(before);
    timer.current = setTimeout(() => setWas(undefined), 400);
  }, [pose, motion]);
  useEffect(() => () => clearTimeout(timer.current), []);
  if (!mascot) return null;
  return (
    <span className={s.deki}>
      {was && <Picture pose={was} src={frames[was]} size={size} still leaving />}
      <Picture key={pose} pose={pose} src={frames[pose]} size={size} still={still} wake={wake} />
    </span>
  );
}

// DekiHead is the face of the mascot in a round or rounded square, size pixels across: today's Deki's face, else the
// frame of idle.
export function DekiHead({ size, square }: { size: number; square?: boolean }) {
  const own = useSetting()?.frames?.idle;
  if (!useMascot()) return null;
  return (
    <span className={s.head} style={{ width: size, height: size, borderRadius: `min(${square ? Math.round(size / 3) + 'px' : '50%'}, calc(var(--mantine-radius-default) * 100))` }}
      data-deki="head" data-own={own ? true : undefined}>
      <img src={own ?? FACE} alt="" />
    </span>
  );
}
