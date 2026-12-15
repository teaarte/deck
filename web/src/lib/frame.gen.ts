// Code generated from schemas/frame.json by scripts/catalog-types.mjs. DO NOT EDIT.
import type {Action} from "./catalog.gen";

/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "AsksList".
 */
export type AsksList = {
  actions: Action[];
  always?: string;
  by?: string;
  change?: string;
  command?: string;
  count?: number;
  created_at: string;
  details?: string;
  diff?: string;
  expired: boolean;
  expires_at: string;
  heading?: string;
  headline?: string;
  id: number;
  in_view: number;
  kept?: boolean;
  kind: string;
  later?: boolean;
  later_until?: string;
  link: string;
  module?: string;
  payload: unknown;
  process?: number;
  project: string;
  project_title?: string;
  read?: string;
  seen?: boolean;
  text: string;
  topic?: number;
  turn?: boolean;
  waits?: string;
  what: string;
  where: string;
  who: string;
  why?: string;
  work?: string;
}[];

export interface Frame {
  AsksList?: AsksList;
  AttentionGet?: AttentionGet;
  LayoutGet?: LayoutGet;
  MenuGet?: MenuGet;
  ProcessGet?: ProcessGet;
  ThemeGet?: ThemeGet;
}
/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "AttentionGet".
 */
export interface AttentionGet {
  asks: number;
  chat: number;
  count: number;
  done: number;
  errors: number;
  items: {
    count: number;
    line: string;
    on_it?: number;
    open?: Action;
    project: string;
    state: "ask" | "error" | "chat" | "done" | "working" | "paused";
  }[];
  line?: string;
  state: "ask" | "error" | "chat" | "done" | "working" | "idle";
  working: number;
}
/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "LayoutGet".
 */
export interface LayoutGet {
  cards: {
    h: number;
    id: string;
    in?: string;
    w: number;
    x: number;
    y: number;
  }[];
  columns: number;
  hidden: string;
  own: boolean;
  refresh?: Action;
  save: Action;
  starters?: {
    add: Action;
    icon?: string;
    name: string;
    text?: string;
    title: string;
  }[];
}
/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "MenuGet".
 */
export interface MenuGet {
  deck: {
    asks?: number;
    cover?: string;
    cover_color?: string;
    cover_dark?: string;
    cover_dark_color?: string;
    doing?: string;
    draft?: boolean;
    draw?: Action;
    errors?: number;
    extra?: {
      icon?: string;
      name: string;
      title: string;
    }[];
    fails?: {
      times: number;
      title: string;
    };
    icon?: string;
    next?: {
      at: string;
      title: string;
    };
    open?: {
      icon?: string;
      name: string;
      title: string;
    };
    pin?: Action;
    project?: string;
    running?: number;
    screens: {
      icon?: string;
      name: string;
      title: string;
    }[];
    title: string;
    waits?: string;
    widgets?: string[];
  };
  dock: string[];
  language: string;
  master?: {
    asks?: number;
    cover?: string;
    cover_color?: string;
    cover_dark?: string;
    cover_dark_color?: string;
    doing?: string;
    draft?: boolean;
    draw?: Action;
    errors?: number;
    extra?: {
      icon?: string;
      name: string;
      title: string;
    }[];
    fails?: {
      times: number;
      title: string;
    };
    icon?: string;
    next?: {
      at: string;
      title: string;
    };
    open?: {
      icon?: string;
      name: string;
      title: string;
    };
    pin?: Action;
    project?: string;
    running?: number;
    screens: {
      icon?: string;
      name: string;
      title: string;
    }[];
    title: string;
    waits?: string;
    widgets?: string[];
  };
  projects: {
    asks?: number;
    cover?: string;
    cover_color?: string;
    cover_dark?: string;
    cover_dark_color?: string;
    doing?: string;
    draft?: boolean;
    draw?: Action;
    errors?: number;
    extra?: {
      icon?: string;
      name: string;
      title: string;
    }[];
    fails?: {
      times: number;
      title: string;
    };
    icon?: string;
    next?: {
      at: string;
      title: string;
    };
    open?: {
      icon?: string;
      name: string;
      title: string;
    };
    pin?: Action;
    project?: string;
    running?: number;
    screens: {
      icon?: string;
      name: string;
      title: string;
    }[];
    title: string;
    waits?: string;
    widgets?: string[];
  }[];
  pulse: {
    asks: number;
    errors: number;
    failed: number;
    notes: number;
  };
  system: {
    key: string;
    links: {
      icon?: string;
      name: string;
      project?: string;
      title: string;
    }[];
    title?: string;
  }[];
}
/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "ProcessGet".
 */
export interface ProcessGet {
  ask?: number;
  asking?: boolean;
  calls?: number;
  command: string;
  cost_usd?: number;
  deadline?: string;
  depth: number;
  empty?: boolean;
  error?: string;
  error_details?: string;
  error_type?: string;
  finished_at?: string;
  folder?: string;
  followed_by?: number[];
  follows?: number;
  held_ask?: number;
  held_by?: number;
  held_until?: string;
  hint?: string;
  id: number;
  input?: unknown;
  kind: "agent" | "script" | "tool" | "model";
  left?: {
    id: number;
    kind: string;
    text: string;
    undo?: boolean;
  }[];
  left_note?: string;
  long?: boolean;
  marked: boolean;
  marks?: {
    icon?: string;
    logo?: string;
    text: string;
  }[];
  model?: string;
  models?: string[];
  not_by_schema: boolean;
  online?: boolean;
  opens?: {
    hosts?: string[];
    login?: string;
  };
  parent?: number;
  project: string;
  project_title?: string;
  provider?: string;
  question?: string;
  read?: string;
  record?: number;
  record_title?: string;
  repeats?: number;
  result?: unknown;
  retry?: boolean;
  retry_key?: string;
  run_now?: boolean;
  session_id?: string;
  silent: boolean;
  silent_since?: string;
  since?: string;
  slot_ahead?: number;
  speed?: number;
  started_at: string;
  started_by?: string;
  state: "running" | "waiting" | "done" | "error" | "interrupted" | "stopped";
  submitted_at?: string;
  subscription_usd?: number;
  terminal?: string;
  title?: string;
  tone?: string;
  topic?: string;
  topic_id?: number;
  trial?: boolean;
  trigger?: number;
  trust?: string;
  valued?: boolean;
  wait?: {
    on?: string;
    reason: "answer" | "sign_in" | "right" | "limit" | "provider" | "slot" | "folder" | "run" | "node";
    silence?: string;
    until?: string;
  };
  waits?: boolean;
  waits_ask?: number;
  whose?: string;
  why?: string;
  why_waits?: string;
  word: string;
  work?: {
    choice_groups?: string[];
    choice_logos?: string[];
    choice_notes?: string[];
    choice_options?: {
      label: string;
      value: string;
    }[];
    choices?: string[];
    down?: string;
    label?: string;
    labels?: string[];
    left_out?: string;
    logo?: string;
    model?: string;
    models?: string[];
    price?: string;
    role?: "agent" | "text" | "image" | "tts" | "stt" | "music" | "video" | "search" | "widget";
    why?: string;
  };
}
/**
 * This interface was referenced by `Frame`'s JSON-Schema
 * via the `definition` "ThemeGet".
 */
export interface ThemeGet {
  accent?: string;
  css: string;
  current: boolean;
  density: string;
  font: {
    headings?: string;
    text?: string;
  };
  images: {};
  mood: string;
  name: string;
  problems?: string[];
  radius: string;
  revision?: number;
  schemes: string[];
  text: string;
  title: string;
  tokens: {};
  use?: Action;
}
