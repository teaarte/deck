import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useLiveRead } from '../hooks/useLiveRead';
import type { Action } from '../lib/catalog.gen';
import { errorText } from '../lib/api';
import { MicMissing } from './voice';
import * as voice from './voiceStore';

// NoMic is why the microphone is not there, with the https address of deck on the tailnet when it has one.
export interface NoMic { https?: string }

// useVoice records the owner, or takes a file, and hands its text to heard; the recording outlives the composer, one
// that failed stays to be turned into text again, and error is why the microphone or a file gave none.
export function useVoice(heard: (text: string) => void, transcribe?: Action) {
  const { t } = useTranslation();
  const state = voice.useVoiceState();
  const [missing, setMissing] = useState(false);
  const [error, setError] = useState('');
  const at = useLiveRead<{ https?: string }>('deck.secure_address_get', {}, {}, !missing);
  const noMic: NoMic | undefined = missing ? { https: at.https } : undefined;
  const to = useRef(heard);
  to.current = heard;
  useEffect(() => voice.hearBy((text) => to.current(text), transcribe), [transcribe?.command]);
  const listen = async () => {
    setError('');
    try {
      await voice.listen();
    } catch (e) {
      if (!(e instanceof MicMissing)) {
        setError(`${t('The microphone did not start')}: ${errorText(e)}`);
        return;
      }
      setMissing(true);
    }
  };
  const hear = () => {
    try {
      voice.stop();
    } catch (e) {
      setError(`${t('The recording was not turned into text')}: ${errorText(e)}`);
    }
  };
  const take = async (file: File) => {
    setMissing(false);
    setError('');
    await voice.take(file).catch((e) => setError(`${t('The recording was not turned into text')}: ${errorText(e)}`));
  };
  return {
    recording: state.seconds, hearing: state.hearing, failed: state.failed, error, listen, hear, noMic, take,
    again: () => void voice.again(), discard: voice.discard, closeNoMic: () => setMissing(false),
  };
}
