import i18n from '../lib/i18n';

// keyBytes turns the base64url VAPID key of deck into the bytes PushManager takes.
function keyBytes(key: string): Uint8Array<ArrayBuffer> {
  const b64 = (key + '='.repeat((4 - (key.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64);
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

const b64url = (buf: ArrayBuffer | null) =>
  buf ? btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '') : '';

const pushSupported = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

// Call is a button's call, given what the browser's step around it adds to its input.
type Call<T> = (extra: Record<string, string>) => Promise<T>;

// pushStep is the browser's step a button of pushes names around its call: push_on asks the browser's permission,
// subscribes it by deck's key and gives the call the subscription; push_off ends the subscription after the call.
export function pushStep(step: string | undefined, key: () => Promise<string>): <T>(call: Call<T>) => Promise<T> {
  if (step === 'push_on') return async (call) => {
    if (!pushSupported()) throw new Error(i18n.t('This browser takes no pushes; on an iPhone, add deck to the home screen first'));
    if ((await Notification.requestPermission()) !== 'granted') throw new Error(i18n.t('Notifications are not allowed for deck'));
    const reg = await navigator.serviceWorker.ready;
    await (await reg.pushManager.getSubscription())?.unsubscribe();
    const sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(await key()) });
    try {
      return await call({ endpoint: sub.endpoint, p256dh: b64url(sub.getKey('p256dh')), auth: b64url(sub.getKey('auth')) });
    } catch (e) {
      await sub.unsubscribe();
      throw e;
    }
  };
  if (step === 'push_off') return async (call) => {
    const done = await call({});
    if (pushSupported()) await (await (await navigator.serviceWorker.ready).pushManager.getSubscription())?.unsubscribe();
    return done;
  };
  return (call) => call({});
}
