import { useEffect, useRef, useState } from 'react';
import { useComputedColorScheme, useMantineTheme } from '@mantine/core';
import { AppBridge, PostMessageTransport, type McpUiHostContext } from '@modelcontextprotocol/ext-apps/app-bridge';
import type { CallToolResult, ReadResourceResult } from '@modelcontextprotocol/client';
import type { BlockPort } from '../../screen/port';
import { press } from '../../screen/press';
import { go, parse } from '../../app/router';
import type { CustomValue } from '../../lib/catalog.gen';
import { hostContext } from './hostContext';

type CustomButton = NonNullable<CustomValue['actions']>[number];
export type Ask = { act: CustomButton; input: Record<string, unknown> };

// reserved are deck's own fields of a press, which a frame never gives.
const reserved = ['allows', 'retry_key', 'drawn', 'from_frame'];

// button is the one of the block's buttons a call means, by its command, fixed params the call does not contradict and
// the fields the block fills; deck checks the call against the button it drew, which the relay carries.
function button(value: CustomValue, name: string, args: Record<string, unknown>): CustomButton | undefined {
  if (Object.keys(args).some((k) => reserved.includes(k))) return undefined;
  return (value.actions ?? []).find((a) => a.command === name && a.params !== undefined && Object.hasOwn(a.params, 'drawn') &&
    Object.entries(a.params).every(([k, v]) => args[k] === undefined || String(args[k]) === String(v)) &&
    Object.keys(args).every((k) => Object.hasOwn(a.params ?? {}, k) || (a.from_block ?? []).includes(k)));
}

const PROXY_READY = 'ui/notifications/sandbox-proxy-ready';

const text = (s: string): CallToolResult['content'] => [{ type: 'text', text: s }];

type Resource = { uri: string; type: string; blob: string };

// useAppBridge connects the frame of a custom block to deck: the theme, the data of its source and its params, its
// size, the files of its module, and presses of its buttons, all but internal ones asked of the owner one by one.
export function useAppBridge(value: CustomValue, id: string, ask: (q: Ask) => Promise<boolean>, ctx: BlockPort | undefined) {
  const frame = useRef<HTMLIFrameElement>(null);
  const block = useRef(ctx);
  block.current = ctx;
  const bridge = useRef<AppBridge>(undefined);
  const latest = useRef(value);
  // relay presses a button deck drew for this block, marked as a call of its frame.
  const relay = (act: CustomButton, input: Record<string, unknown>) => press(block.current, { ...act, params: { ...input, from_frame: id } });
  const asking = useRef(false);
  latest.current = value;
  const [ready, setReady] = useState(false);
  // reads are the files the frame asked for and has not got yet; drawn is a ready frame no read kept busy a moment.
  const [reads, setReads] = useState(0);
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    setDrawn(false);
    if (!ready || reads > 0) return;
    const id = setTimeout(() => setDrawn(true), 500);
    return () => clearTimeout(id);
  }, [ready, reads]);
  const [height, setHeight] = useState(240);
  const [full, setFull] = useState(false);
  const [failed, setFailed] = useState('');
  const scheme = useComputedColorScheme('light');
  const mantine = useMantineTheme();
  const context = useRef<McpUiHostContext>(undefined);
  // The frame hears of a new theme in place, the way it hears of new data.
  useEffect(() => {
    context.current = hostContext(scheme);
    if (ready) bridge.current?.setHostContext(context.current);
  }, [scheme, mantine, ready]);

  useEffect(() => {
    const iframe = frame.current!;
    const b = new AppBridge(null, { name: 'deck', version: '1' }, { serverTools: {}, serverResources: {}, openLinks: {} }, { hostContext: context.current });
    // A link opens a screen or window of deck; a page outside would carry the data of the frame out.
    b.onopenlink = async ({ url }) => {
      const at = url.startsWith('#/') ? url : URL.canParse(url) && new URL(url).origin === location.origin ? new URL(url).hash : '';
      if (!at.startsWith('#/')) return { isError: true };
      go(parse(at));
      return {};
    };
    b.onrequestdisplaymode = async ({ mode }) => {
      const to = mode === 'fullscreen' ? 'fullscreen' : 'inline';
      setFull(to === 'fullscreen');
      context.current = { ...context.current, displayMode: to,
        containerDimensions: to === 'fullscreen' ? { width: innerWidth, height: innerHeight } : undefined };
      b.setHostContext(context.current);
      return { mode: to };
    };
    b.oncalltool = async (p): Promise<CallToolResult> => {
      const args = (p.arguments ?? {}) as Record<string, unknown>;
      const act = button(latest.current, p.name, args);
      if (!act?.command) {
        const allowed = (latest.current.actions ?? []).filter((a) => a.command)
          .map((a) => `${a.command}(${[...Object.keys(a.params ?? {}), ...(a.from_block ?? [])].join(', ')})`).join(', ') || 'none';
        return { isError: true, content: text(`deck: this block may call only its buttons' commands with their fields: ${allowed}`) };
      }
      const input = { ...args, ...(act.params ?? {}) };
      if (act.stays !== true) {
        if (asking.current) return { isError: true, content: text('deck: another call of this block waits for the owner') };
        asking.current = true;
        const ok = await ask({ act, input }).finally(() => { asking.current = false; });
        if (!ok) return { isError: true, content: text(`deck: the owner declined ${act.command}`) };
      }
      const r = await relay(act, input);
      if (r.error !== undefined) return { isError: true, content: text(r.error) };
      const out = r.result;
      const structured = out && typeof out === 'object' && !Array.isArray(out) ? (out as Record<string, unknown>) : { result: out };
      return { content: text(JSON.stringify(out ?? null)), structuredContent: structured };
    };
    // A file of the block's module comes whole from deck, which checks it is of that module.
    b.onreadresource = async ({ uri }): Promise<ReadResourceResult> => {
      const read = button(latest.current, 'deck.file_read', { uri });
      if (!read) throw new Error('deck: this block has no read of its module files');
      setReads((n) => n + 1);
      const got = await relay(read, { uri, ...read.params }).finally(() => setReads((n) => n - 1));
      if (got.error !== undefined) throw new Error(got.error);
      const r = got.result as Resource;
      return { contents: [{ uri: r.uri, mimeType: r.type, blob: r.blob }] };
    };
    b.onsizechange = ({ height: h }) => { if (h) setHeight(Math.min(Math.max(h, 40), 4000)); };
    b.oninitialized = () => setReady(true);
    b.onloggingmessage = ({ level, logger, data }) => { if (level === 'error' && logger === 'deck') setFailed(String(data)); };
    const onReady = (e: MessageEvent) => {
      if (e.source !== iframe.contentWindow || e.data?.method !== PROXY_READY) return;
      window.removeEventListener('message', onReady);
      void b.connect(new PostMessageTransport(iframe.contentWindow!, iframe.contentWindow!))
        .then(() => b.sendSandboxResourceReady({ html: latest.current.html }));
    };
    window.addEventListener('message', onReady);
    bridge.current = b;
    iframe.src = '/custom';
    return () => {
      window.removeEventListener('message', onReady);
      setReady(false);
      setFailed('');
      void b.close();
    };
  }, [value.html, id]);

  useEffect(() => {
    if (!ready || !bridge.current) return;
    const data = { items: value.items ?? [], record: value.record ?? null, params: value.params ?? {} };
    void bridge.current.sendToolResult({ content: text(JSON.stringify(data)), structuredContent: data });
  }, [ready, value.items, value.record, value.params]);

  const inline = () => {
    setFull(false);
    context.current = { ...context.current, displayMode: 'inline', containerDimensions: undefined };
    bridge.current?.setHostContext(context.current);
  };
  return { frame, height, full, inline, failed, drawn };
}
