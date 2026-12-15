// Code generated from schemas/catalog.json by scripts/catalog-types.mjs. DO NOT EDIT.

/**
 * How a value stands: ok, warn, error or muted.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "tone".
 */
export type Tone = "ok" | "warn" | "error" | "muted";
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ActionsValue".
 */
export type ActionsValue = Action[];
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "StatValue".
 */
export type StatValue = number | string | boolean | null;

export interface Catalog {
  whole?: Whole;
  picture?: Picture;
  tone?: Tone;
  action?: Action;
  topic?: Topic;
  running?: Running;
  question?: Question;
  reply?: Reply;
  data?: Data;
  ActionsValue?: ActionsValue;
  CardValue?: CardValue;
  StatValue?: StatValue;
  ChartValue?: ChartValue;
  FormValue?: FormValue;
  DocumentValue?: DocumentValue;
  CustomValue?: CustomValue;
  ChatValue?: ChatValue;
  ScreenProps?: ScreenProps;
  TableProps?: TableProps;
  ListProps?: ListProps;
  DiagramProps?: DiagramProps;
  CardProps?: CardProps;
  StatProps?: StatProps;
  ChartProps?: ChartProps;
  MediaProps?: MediaProps;
  FilterProps?: FilterProps;
  ActionsProps?: ActionsProps;
  LogProps?: LogProps;
  FormProps?: FormProps;
  DocumentProps?: DocumentProps;
  CustomProps?: CustomProps;
}
/**
 * The read that gives a block whole whose body a read by anyone but the owner left out: the command with block.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "whole".
 */
export interface Whole {
  command: string;
  /**
   * The id of the block to read.
   */
  block: string;
}
/**
 * a picture on a card or a folder tile: where the client reads its light copy in the light and the dark scheme, and its main color in each, shown while it loads
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "picture".
 */
export interface Picture {
  light: string;
  dark?: string;
  color?: string;
  dark_color?: string;
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "action".
 */
export interface Action {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "topic".
 */
export interface Topic {
  id: number;
  title: string;
  /**
   * the project of the screen of its first message
   */
  project?: string;
  archived: boolean;
  updated_at: string;
  /**
   * the last message, cut short
   */
  last?: string;
  /**
   * the model its replies go on, when the owner picked one
   */
  model?: string;
  /**
   * the tokens its replies and the work they started spent
   */
  tokens?: number;
  /**
   * the model of its last reply
   */
  replied_on?: string;
  /**
   * words naming the provider and model of its last reply, whose mark the client draws
   */
  logo?: string;
  reply?: Reply;
  /**
   * its reply or a process a reply started has not ended
   */
  busy?: boolean;
  /**
   * of a busy topic: one of them waits for the owner
   */
  waits?: boolean;
  /**
   * of a busy topic: when the first of them began
   */
  since?: string;
  /**
   * the text from outside deck its words carry, where from: its replies are marked by it
   */
  read?: string;
  /**
   * what its open work holds open: the hosts of their boxes and the CLI whose login they run on
   */
  opens?: {
    hosts?: string[];
    login?: string;
  };
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "reply".
 */
export interface Reply {
  process: number;
  state: string;
  provider?: string;
  error?: string;
  /**
   * the state in the owner's words
   */
  word?: string;
  tone?: Tone;
  /**
   * it waits for the owner or its provider rather than works
   */
  waits?: boolean;
  open?: Action;
  /**
   * what a reply that broke off or the owner stopped left
   */
  cut?: {
    /**
     * the owner stopped it; its one retry goes on on its own provider
     */
    stopped?: boolean;
    /**
     * why it broke off, in words
     */
    reason?: string;
    /**
     * the calls of tools it made
     */
    steps: number;
    /**
     * the last thing it said
     */
    said?: string;
    /**
     * the calls it made that act, in order
     */
    did: string[];
    undo: {
      text: string;
      action: Action;
    }[];
    /**
     * a button per provider it can go again on
     */
    retry: Action[];
  };
}
/**
 * a process a reply of the topic started
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "running".
 */
export interface Running {
  id: number;
  project: string;
  command: string;
  state: string;
  open: Action;
  /**
   * the state in the owner's words
   */
  word?: string;
  tone?: Tone;
  /**
   * it waits for the owner or its provider rather than works
   */
  waits?: boolean;
  model?: string;
  /**
   * words naming the provider and model it goes on, whose mark the client draws
   */
  logo?: string;
  /**
   * when it last started work
   */
  started_at: string;
  finished_at?: string;
}
/**
 * a question of an agent to the owner
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "question".
 */
export interface Question {
  question: string;
  /**
   * a short name of the question
   */
  header?: string;
  /**
   * the options do not rule each other out
   */
  multiSelect?: boolean;
  options?: {
    label?: string;
    description?: string;
  }[];
  /**
   * fields the owner fills in place of options, as the value of a form block: a block of the chat that asks; its answer is the fields as a JSON object
   */
  form?: {};
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "data".
 */
export interface Data {
  state: "ready" | "empty" | "error";
  error?: string;
  /**
   * what broke in a block that failed and what to do, in the owner's words
   */
  hint?: string;
  /**
   * the text of an empty block
   */
  empty?: string;
  tone?: Tone;
  /**
   * Choices the owner narrows the block by; the client sends the picked ones back to deck.screen_get.
   */
  filters?: {
    field: string;
    /**
     * the words the owner looks for in the fields of search, sent as the value of the field ~
     */
    search?: boolean;
    /**
     * the field in the owner's language
     */
    label?: string;
    value?: string;
    /**
     * the pick is the param of the screen named by field, kept in the address: the client sets the param and reads the screen whole
     */
    param?: boolean;
    options: string[];
    /**
     * each option in the owner's language, when one differs
     */
    labels?: string[];
    /**
     * the options are shown as the blocks after the filter show its field, tag as their tags
     */
    format?: "tag";
  }[];
  rows?: {
    id: unknown;
    cells: unknown[];
    /**
     * the tone of each cell, null for none
     */
    tones?: (Tone | null)[];
    /**
     * the text of each cell shown in full on demand, null for none; such a cell shows its value in one line
     */
    details?: (string | null)[];
    /**
     * the Tabler icon each cell wears before its value, null for none
     */
    icons?: (string | null)[];
    /**
     * the words naming the model or provider whose mark each cell wears before its value, null for none
     */
    logos?: (string | null)[];
    actions?: Action[];
  }[];
  /**
   * the buttons in the head of a list, a table or a custom block
   */
  head?: Action[];
  /**
   * the lanes of a board: the field of its items and the values of its enum with their labels
   */
  board?: {
    field: string;
    lanes: {
      value: string;
      label: string;
    }[];
  };
  items?: {
    id: unknown;
    title: string;
    /**
     * the value of the board field of the item
     */
    lane?: string;
    text?: string;
    meta?: string;
    icon?: string;
    /**
     * the time the line counts from, shown as how long ago
     */
    since?: string;
    details?: string;
    tone?: Tone;
    /**
     * what the item is, said in the head of its card in a focus list
     */
    kind?: string;
    /**
     * the heading the item stands under
     */
    group?: string;
    cover?: Picture;
    /**
     * words naming a model, its maker or provider; the client draws the mark of the first it knows in place of the icon, else the first letter
     */
    logo?: string;
    /**
     * words naming models, their makers or providers, each drawn as a mark in a row under the line
     */
    logos?: string[];
    questions?: Question[];
    /**
     * small labels beside the title
     */
    marks?: {
      text: string;
      icon?: string;
      logo?: string;
      /**
       * the percent of a limit used, drawn as a bar under its text
       */
      used?: number;
    }[];
    /**
     * the ids of the items a node of a diagram leads to
     */
    links?: unknown[];
    /**
     * the schedules of a line of a list or a node of a diagram in cron syntax, which the client says in words
     */
    cron?: string[];
    actions?: Action[];
  }[];
  /**
   * how many items the limit of the source left out of a list or a table
   */
  more?: number;
  /**
   * an empty block that is not the first of its place, which the client leaves out of sight
   */
  quiet?: boolean;
  value?: unknown;
  /**
   * the value of a stat for the previous period
   */
  previous?: {
    [k: string]: unknown;
  };
  /**
   * the change of a stat's value from previous as a fraction, 0.12 for +12%; none when previous is zero or no number
   */
  change?: number;
  /**
   * The buttons of a stat; a click on it runs the first that opens a screen.
   */
  actions?: Action[];
  files?: {
    id: unknown;
    title?: string;
    name?: string;
    type?: string;
    size?: number;
    /**
     * where the client reads the file, with its token
     */
    url?: string;
    /**
     * the light copy of a picture, shown small; the file itself only in a viewer
     */
    thumb?: string;
    width?: number;
    height?: number;
    /**
     * the main color of the picture, shown while it loads
     */
    color?: string;
    /**
     * the icon of a line that is no file; its tile presses the primary button
     */
    icon?: string;
    /**
     * a short line under the title
     */
    meta?: string;
    cover?: Picture;
    error?: string;
    actions?: Action[];
  }[];
  /**
   * the steps of the folder a file manager shows, its root first, each with the button that opens it
   */
  crumbs?: {
    label: string;
    action?: Action;
  }[];
  /**
   * the log of a process, newest first
   */
  lines?: {
    at: string;
    kind: string;
    id?: string;
    title?: string;
    status?: string;
    text?: string;
    delete?: Action1;
  }[];
  /**
   * when a process still going started
   */
  since?: string;
  say?: Action2;
  /**
   * the project whose uploads a message of say may carry as its files
   */
  attach?: string;
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action1 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action2 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "CardValue".
 */
export interface CardValue {
  fields: {
    label: string;
    value?: unknown;
    markdown?: boolean;
    format?: string;
    currency?: string;
    tone?: Tone;
  }[];
  actions: Action[];
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ChartValue".
 */
export interface ChartValue {
  x: unknown[];
  /**
   * the text of each point shown beside its values
   */
  details?: unknown[];
  series: {
    label: string;
    values: (number | null)[];
  }[];
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "FormValue".
 */
export interface FormValue {
  project: string;
  commands: {
    name: string;
    title: string;
    description?: string;
    project?: string;
    input: {};
    order: string[] | null;
    result?: unknown;
    action: Action3;
  }[];
  values?: {};
  /**
   * Values of fields the form does not show and sends as they are
   */
  fixed?: {};
  readonly?: string[];
  record?: number;
  keep_open?: boolean;
  send?: Action4;
  /**
   * Values offered by field
   */
  choices?: {
    [k: string]: {
      value: unknown;
      label: string;
      /**
       * a short note of the value
       */
      note?: string;
      /**
       * words naming its model or provider, whose mark the client draws
       */
      logo?: string;
      /**
       * the name of a Tabler icon of the value
       */
      icon?: string;
      /**
       * the heading the value stands under
       */
      group?: string;
    }[];
  };
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action3 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action4 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "DocumentValue".
 */
export interface DocumentValue {
  /**
   * 0 while the document is not written yet
   */
  id: number;
  project: string;
  name: string;
  kind: string;
  /**
   * Left out of a read by anyone but the owner, which gives size and whole
   */
  text?: string;
  revision: number;
  editable: boolean;
  record?: number;
  /**
   * Bytes of the text, given in its place to a viewer other than the owner
   */
  size?: number;
  whole?: Whole;
  save?: Action5;
  revisions: {
    revision: number;
    author: string;
    reason?: string;
    created_at: string;
    revert?: Action6;
  }[];
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action5 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action6 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "CustomValue".
 */
export interface CustomValue {
  /**
   * Left out of a read by anyone but the owner, which gives size and whole
   */
  html?: string;
  items?: {}[];
  record?: {};
  /**
   * The params of the block, resolved
   */
  params?: {};
  /**
   * The module whose files the block reads; none on a screen of deck
   */
  project?: string;
  name?: string;
  /**
   * Bytes of the HTML, given in its place to a viewer other than the owner
   */
  size?: number;
  whole?: Whole;
  actions: Action[];
}
/**
 * a part of the chat widget's value: the topic picked with its messages, the topics, or the turn
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ChatValue".
 */
export interface ChatValue {
  topic?: Topic;
  topics?: Topic[];
  archived?: Topic[];
  messages?: {
    id: number;
    /**
     * deck: a message deck wrote itself, how a work started from the topic went
     */
    role: "owner" | "master" | "deck";
    text: string;
    process?: number;
    /**
     * the files the owner attached, or that the reply and the processes it started made
     */
    files?: {
      id: number;
      name: string;
      type?: string;
      size?: number;
      url?: string;
      /**
       * the light copy of a picture, shown small; the file itself only in a viewer
       */
      thumb?: string;
      width?: number;
      height?: number;
      /**
       * the main color of the picture, shown while it loads
       */
      color?: string;
    }[];
    /**
     * the screen the owner wrote it on: project, screen, record, process
     */
    screen?: {};
    /**
     * of a message of the owner: the message of the topic it replies to, whose it is, and the part quoted or its text
     */
    quote?: {
      message: number;
      role: string;
      text: string;
    };
    reply?: Reply;
    created_at: string;
    delete?: Action7;
    /**
     * of a message of the owner: the questions its reply asked in the chat, each with the owner's answer, shown folded
     */
    answered?: {
      question: string;
      answer: string;
      at: string;
    }[];
    /**
     * of a message of the master: the one block of the catalog it shows, its data in place, and the answer of the owner once given
     */
    block?: {
      type: "choice" | "form" | "table" | "chart" | "card";
      title?: string;
      /**
       * what a block of the type takes beside its data, such as the columns of a table or the kind of a chart
       */
      props?: {};
      data: Data;
      answered?: {
        at: string;
        /**
         * the option picked
         */
        choice?: string;
      };
    };
    /**
     * on a message of deck: the work it tells of, in the state it was in; its text is the result, or what it waits for
     */
    told?: {
      id: number;
      project: string;
      command: string;
      state: string;
      open: Action;
      /**
       * the state in the owner's words
       */
      word?: string;
      tone?: Tone;
      waits?: boolean;
      /**
       * why a failed work failed, in the owner's words
       */
      reason?: string;
      /**
       * what deck wrote of the failure
       */
      error?: string;
      /**
       * of the last run of a work that failed: what it left that the owner can take back
       */
      left?: {
        text: string;
        action: Action;
      }[];
      go?: Action8;
    };
    /**
     * how a reply of the master went
     */
    work?: {
      provider: string;
      /**
       * words naming the model that answered, whose mark the client draws
       */
      logo?: string;
      model?: string;
      cost_usd?: number;
      /**
       * what its calls on a subscription would cost, an estimate
       */
      subscription_usd?: number;
      seconds: number;
      steps: number;
      processes: {
        id: number;
        project: string;
        command: string;
        state: string;
        open: Action;
        /**
         * the state in the owner's words
         */
        word?: string;
        tone?: Tone;
        /**
         * it waits for the owner or its provider rather than works
         */
        waits?: boolean;
      }[];
    };
  }[];
  questions?: {
    ask: number;
    text: string;
    questions: Question[];
    answer: Action;
  }[];
  turn?: {
    process: number;
    state: string;
    provider?: string;
    /**
     * words naming the model of the turn, whose mark the client draws
     */
    logo?: string;
    /**
     * when the reply last started work
     */
    started_at?: string;
    /**
     * the state in the owner's words
     */
    word?: string;
    tone?: Tone;
    /**
     * it waits for the owner or its provider rather than works
     */
    waits?: boolean;
    processes?: {
      id: number;
      project: string;
      command: string;
      state: string;
      open: Action;
      /**
       * the state in the owner's words
       */
      word?: string;
      tone?: Tone;
      /**
       * it waits for the owner or its provider rather than works
       */
      waits?: boolean;
    }[];
    lines: {
      at: string;
      kind: string;
      id?: string;
      title?: string;
      status?: string;
      text?: string;
      /**
       * of a call: what it does, in the owner's words
       */
      doing?: string;
      /**
       * of a call: the kind of work it is
       */
      act?: "read" | "search" | "draw" | "write" | "work";
    }[];
    /**
     * what the turn does now, written by the server from its lines
     */
    now: {
      /**
       * in the owner's words, naming no command or tool
       */
      text: string;
      /**
       * the kind of work it is, which the mascot's pose shows
       */
      act: "think" | "read" | "search" | "draw" | "write" | "work" | "wait";
    };
    stop?: Action;
    open?: Action;
  };
  send?: Action;
  archive?: Action;
  delete?: Action;
  /**
   * the models the master's replies may go on
   */
  models?: string[];
  /**
   * the models priced in deck's settings, which cost money a call
   */
  paid?: {
    [k: string]: boolean;
  };
  /**
   * each model in short, in words: its price, speed and context
   */
  notes?: {
    [k: string]: string;
  };
  /**
   * the words naming each model, whose mark the client draws
   */
  logos?: {
    [k: string]: string;
  };
  /**
   * the provider each model stands under, whose words give its mark
   */
  groups?: {
    [k: string]: string;
  };
  /**
   * the master's own model, which a topic without one takes
   */
  model?: string;
  /**
   * the models with the words the owner reads each by: its account's name
   */
  options?: {
    value: string;
    label: string;
  }[];
  /**
   * the processes the replies of the topic picked started that go on
   */
  running?: Running[];
  /**
   * the processes the replies of the topic picked started that ended within the hour, the last ended first
   */
  recent?: Running[];
  choose?: Action;
  transcribe?: Action9;
  /**
   * of a topic without messages: commands of the module of the owner's screen, as texts to put in the field
   */
  suggest?: {
    icon: string;
    text: string;
  }[];
  /**
   * of a topic without messages while no model can answer yet: deck's line of it and the button that adds an account
   */
  access?: {
    title: string;
    text?: string;
    actions: Action[];
  };
  /**
   * what the turn going on and the processes it started wait for the owner to decide, its questions apart: items of deck.asks_list with their buttons in their order, later last
   */
  asks?: {
    id: number;
    kind: string;
    project?: string;
    who?: string;
    what: string;
    change?: string;
    why?: string;
    where?: string;
    /**
     * the module the call changes and what changes, the first line of the request
     */
    headline?: string;
    waits?: string;
    /**
     * where the text the turn read from outside came from, whole
     */
    read?: string;
    /**
     * the change of a document a yes makes
     */
    diff?: string;
    /**
     * the mechanics under the disclosure, never shown at once: the diff, where its text came from, who asks and the call whole
     */
    details?: string;
    text?: string;
    command?: string;
    by?: string;
    payload?: unknown;
    expires_at?: string;
    expired?: boolean;
    actions: Action[];
  }[];
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action7 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action8 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * A button: a command call, a move to a screen or a site in a new tab. verb names a built-in label the client translates.
 */
export interface Action9 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  /**
   * How the button stands, from its verb: danger takes something away.
   */
  tone?: "danger";
  /**
   * What the client does with the button, from its verb: opens is the row's opener, always the yes for good beside an ask's yes and no, resumes a message whose text may be empty, aside sets an ask aside where it is shown, with no call, follows opens the run its call started, all the yes to every ask at the head of a stack of them, manual turns auto mode off from its mark; rename, off and remove stand first, in that order, in the "…" of an entity's card.
   */
  role?: "opens" | "always" | "resumes" | "aside" | "follows" | "all" | "manual" | "rename" | "off" | "remove";
  /**
   * Why the entity cannot do what the button does, such as the removal of the theme in use: the button stands greyed with this reason and calls nothing.
   */
  greyed?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call, or picks from options starting from the value params give it.
   */
  input?: string;
  /**
   * Time after which the button is hidden.
   */
  until?: string;
  project?: string;
  screen?: string;
  record?: number;
  /**
   * A site of http or https the client opens in a new tab, with no reference to deck's page and no call to deck, its host shown; a row whose primary button it is opens it on a press of the row.
   */
  url?: string;
  /**
   * The command of a custom block's button needs no right of deck's catalog; the host asks the owner before one that may.
   */
  stays?: boolean;
  /**
   * The fields a custom block's call fills beside params; the host refuses any other.
   */
  from_block?: string[];
  /**
   * The fields of from_block that name a record: the host takes only the id of an item of the block or of the record of its page.
   */
  from_items?: string[];
  /**
   * The client asks the owner before the call: a button of deck that deletes or revokes.
   */
  confirm?: boolean;
  /**
   * The part of the screen the button stands in steps aside once its call went through; for an answer that settles that part, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call acts on, as kind and name, under the label of the button that says what the press does; the yes waits until the list came.
   */
  parts?: string;
  /**
   * Values the owner picks the input from.
   */
  options?: string[];
  /**
   * Each option in the owner's language, when one differs from its value.
   */
  labels?: string[];
  /**
   * The heading each option stands under, in the order of options.
   */
  groups?: string[];
  /**
   * A short note of each option, such as the price and speed of a model, in the order of options.
   */
  notes?: string[];
  /**
   * Words naming the model or provider of each option, whose mark the client draws, in the order of options.
   */
  logos?: string[];
  /**
   * The table column with the same pick draws the button as a picker of its options in the cell.
   */
  pick?: string;
  /**
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it unless it carries a draft.
   */
  chat?: boolean;
  /**
   * With chat alone, the text in English the new topic waits with in its input, not sent, so the owner adds words or a picture before sending.
   */
  draft?: string;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  /**
   * A step of the browser around the call: push_on asks the browser's permission, subscribes it to pushes by deck's key and gives the command the subscription (endpoint, p256dh, auth); push_off ends the browser's subscription once the call went through; picture asks for a picture by the browser's file picker, uploads it and gives the command it as file and the device's scheme as scheme, no call when none is picked.
   */
  browser?: "push_on" | "push_off" | "picture";
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ScreenProps".
 */
export interface ScreenProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  description?: string;
  children: string[];
  /**
   * The dialog nodes of the screen, whose buttons stand beside its title.
   */
  dialogs?: string[];
  /**
   * Of a tab of Tabs: its title as written, its name in the address in every language.
   */
  key?: string;
  /**
   * Of a tab of Tabs: a count of deck the client shows beside its title, kept fresh, such as the open failures.
   */
  count?: "failures";
  /**
   * Of the window of a dialog: the name of its dialog, ?dialog=<name> in the address opens it.
   */
  name?: string;
  /**
   * The cells of the grid a standard child narrower than the screen takes, by its id.
   */
  spans?: {
    [k: string]: 1 | 2;
  };
  /**
   * Of the root screen: the event topics after which the client reads it again; it ignores the others.
   */
  topics?: string[];
  /**
   * Of the root screen: the blocks of its side panel, beside its blocks on a computer, in a sheet on a phone; no filter.
   */
  side?: string[];
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "TableProps".
 */
export interface TableProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  columns: {
    label: string;
    format?: string;
    currency?: string;
    /**
     * The button of each row whose pick is the same is the one the cell picks the input of.
     */
    pick?: string;
  }[];
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ListProps".
 */
export interface ListProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  cards?: boolean;
  focus?: boolean;
  /**
   * Each item is the card of an entity the owner keeps: its main button and a "…" of the rest, rename, off and remove first.
   */
  entity?: boolean;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "DiagramProps".
 */
export interface DiagramProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "CardProps".
 */
export interface CardProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "StatProps".
 */
export interface StatProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  format?: string;
  currency?: string;
  /**
   * the words of the period the change compares, such as for the week
   */
  period?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ChartProps".
 */
export interface ChartProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  kind?: string;
  format?: string;
  currency?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "MediaProps".
 */
export interface MediaProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "FilterProps".
 */
export interface FilterProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  /**
   * the param of the screen the pick sets
   */
  param: string;
  /**
   * the filter waits under More; once set it stands in the row as a chip that clears it
   */
  more?: boolean;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ActionsProps".
 */
export interface ActionsProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "LogProps".
 */
export interface LogProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "FormProps".
 */
export interface FormProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "DocumentProps".
 */
export interface DocumentProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "CustomProps".
 */
export interface CustomProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
}
