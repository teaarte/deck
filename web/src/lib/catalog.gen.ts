// Code generated from schemas/catalog.json by scripts/catalog-types.mjs. DO NOT EDIT.

/**
 * The version of deck's protocol every message carries; an adapter refuses a message of another version with the screen's error.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "version".
 */
export type Version = "deck/1";
/**
 * A message of deck's protocol: a whole screen or widget, or a patch of one block's data.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "message".
 */
export type Message = Screen | Patch;
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "amount".
 */
export type Amount = number;
/**
 * How a value stands: ok, warn, error or muted.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "tone".
 */
export type Tone = "ok" | "warn" | "error" | "muted";
/**
 * One operation of a JSON Patch (RFC 6902).
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "patchOp".
 */
export type PatchOp = {
  [k: string]: unknown;
} & {
  op: "add" | "remove" | "replace" | "move" | "copy" | "test";
  /**
   * A JSON Pointer (RFC 6901) into the block's data.
   */
  path: string;
  /**
   * The JSON Pointer a move or copy takes the value from.
   */
  from?: string;
  /**
   * The value an add, replace or test gives.
   */
  value?: {
    [k: string]: unknown;
  };
};
/**
 * A JSON Patch (RFC 6902) whose paths are JSON Pointers (RFC 6901) into the block's data.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "jsonPatch".
 */
export type JsonPatch = PatchOp[];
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
  version?: Version;
  message?: Message;
  screen?: Screen;
  patch?: Patch;
  jsonPatch?: JsonPatch;
  patchOp?: PatchOp;
  node?: Node;
  widget?: Widget;
  outField?: OutField;
  series?: Series;
  skin?: Skin;
  skinLook?: SkinLook;
  amount?: Amount;
  readState?: ReadState;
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
  CardProps?: CardProps;
  StatProps?: StatProps;
  ChartProps?: ChartProps;
  MediaProps?: MediaProps;
  FilterProps?: FilterProps;
  ActionsProps?: ActionsProps;
  LogProps?: LogProps;
  FormProps?: FormProps;
  AppearanceProps?: AppearanceProps;
  DocumentProps?: DocumentProps;
  CustomProps?: CustomProps;
  ChatProps?: ChatProps;
}
/**
 * A whole screen or widget.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "screen".
 */
export interface Screen {
  version: Version;
  /**
   * The id of the root node.
   */
  root: string;
  /**
   * Each node by its id.
   */
  nodes: {
    [k: string]: Node;
  };
  /**
   * Each block's data by the block's id.
   */
  data: {
    [k: string]: Data;
  };
}
/**
 * A node of a screen: a block, a container or a widget. A node of a kind an adapter does not know keeps its kind and id, so the adapter draws Open in web.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "node".
 */
export interface Node {
  id: string;
  /**
   * One of deck's blocks of components, a container columns, tabs or dialog, or widget.
   */
  kind: string;
  title?: string;
  description?: string;
  /**
   * The ids of the nodes a container holds, in order; of tabs, a node a tab with its title.
   */
  children?: string[];
  /**
   * The fields of a block as its kind declares them in components, and of a dialog its name and primary.
   */
  props?: {};
  widget?: Widget;
}
/**
 * A widget: the fields deck gives it, those it takes back, its buttons and the place of each for every size.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "widget".
 */
export interface Widget {
  /**
   * @minItems 1
   */
  sizes: [string, ...string[]];
  /**
   * The fields deck gives it; their order is their priority, what a 1x1 shows first.
   */
  out: OutField[];
  /**
   * The fields it takes back: an object schema of App Intents types, as a command's input.
   */
  in?: {};
  actions?: Action[];
  /**
   * For each size of sizes, the role of each field of out and in and of each action by its name, with no pixels of one platform.
   */
  roles?: {
    [k: string]: {
      [k: string]: string;
    };
  };
  skin?: Skin;
}
/**
 * A field of a widget's out, typed by a subset of JSON Schema; a field with series holds a $def series.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "outField".
 */
export interface OutField {
  name: string;
  type?: "number" | "string" | "boolean" | "array";
  items?: OutField;
  format?: "date-time";
  enum?: (string | number)[];
  /**
   * An image of that type.
   */
  contentMediaType?: string;
  /**
   * The field is a series.
   */
  series?: boolean;
}
/**
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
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
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * The call that takes this one back; the client offers it for a moment after the call went through.
 */
export interface Action1 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A widget's look: parameters the engine layer draws, with no CSS level; a missing or broken skin is the theme's plain skin.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "skin".
 */
export interface Skin {
  look?: SkinLook;
  /**
   * The look by the widget's state, over look.
   */
  states?: {
    [k: string]: SkinLook;
  };
  /**
   * Picture layers an adapter may skip.
   */
  layers?: {
    /**
     * A picture file of the skin.
     */
    picture: string;
  }[];
  /**
   * The main of a GLSL ES 3.0 fragment shader, run only in a sandboxed frame of the second origin; an adapter may skip it.
   */
  shader?: string;
}
/**
 * The parameters of a skin, each from 0 to 1 but the material's colors.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "skinLook".
 */
export interface SkinLook {
  /**
   * The translucent fill of the material, a CSS color.
   */
  fill?: string;
  /**
   * The border of the material, a CSS color.
   */
  border?: string;
  float?: Amount;
  glow?: Amount;
  blur?: Amount;
  reflection?: Amount;
  particles?: Amount;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "data".
 */
export interface Data {
  state: "ready" | "empty" | "error";
  error?: string;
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
    questions?: Question[];
    /**
     * small labels beside the title
     */
    marks?: {
      text: string;
      icon?: string;
      logo?: string;
    }[];
    /**
     * the parts of the item, each with buttons of its own
     */
    parts?: {
      id: unknown;
      title: string;
      text?: string;
      actions?: Action[];
    }[];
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
    delete?: Action2;
  }[];
  /**
   * when a process still going started
   */
  since?: string;
  say?: Action3;
  /**
   * the project whose uploads a message of say may carry as its files
   */
  attach?: string;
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
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action2 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action3 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A change of one block's data.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "patch".
 */
export interface Patch {
  version: Version;
  /**
   * The id of the block whose data changes.
   */
  block: string;
  ops: JsonPatch;
}
/**
 * A named line of numbers, as a chart draws it.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "series".
 */
export interface Series {
  label: string;
  values: number[];
}
/**
 * What the owner has opened on a screen, which an adapter sends with a read.
 *
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "readState".
 */
export interface ReadState {
  /**
   * Block id to field to the value picked.
   */
  filters?: {
    [k: string]: {
      [k: string]: string;
    };
  };
  /**
   * Block id to how many pages of its limit it shows.
   */
  pages?: {
    [k: string]: number;
  };
  /**
   * The ids of the collapsed blocks opened.
   */
  open?: string[];
  dialog?: string;
  tab?: string;
  sub?: string;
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
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action4 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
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
  text: string;
  revision: number;
  editable: boolean;
  record?: number;
  /**
   * Bytes of the text, given in its place to a viewer other than the owner
   */
  size?: number;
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
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action5 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action6 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "CustomValue".
 */
export interface CustomValue {
  html: string;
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
  actions: Action[];
}
/**
 * a part of the chat: the topic picked with its messages, the topics, or the turn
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
      act?: "read" | "search" | "draw" | "work";
    }[];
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
   * what the turn going on and the processes it started wait for the owner to decide, its questions apart: items of deck.asks_list with their buttons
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
    folded?: boolean;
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
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action7 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action8 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
}
/**
 * A button: a command call or a move to a screen. verb names a built-in label the client translates.
 */
export interface Action9 {
  label?: string;
  verb?: string;
  /**
   * Name of a Tabler icon on the button.
   */
  icon?: string;
  primary?: boolean;
  command?: string;
  params?: {};
  /**
   * Param the owner types before the call.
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
   * The call goes a few seconds after the press, while a note on the screen offers to take it back; for an answer the owner may change their mind about, such as a decision.
   */
  hold?: boolean;
  /**
   * With confirm, a read command the client calls with params and lists before the yes: what the call deletes for good, as kind and name; the yes waits until the list came.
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
   * With a command, the result names a chat topic, which the client opens; alone it opens the chat in a new topic, which the button of Deki does on every screen, so a save refuses it.
   */
  chat?: boolean;
  /**
   * With a command, the result names a stored file (file), which the client downloads.
   */
  download?: boolean;
  undo?: Action1;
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
   * The dialogs of the screen, Modals whose buttons stand beside its title.
   */
  dialogs?: string[];
  /**
   * Of a widget: none of its blocks has anything to show, so its card shows the cover of its module instead.
   */
  empty?: boolean;
  /**
   * Of a tab of Tabs: its title as written, its name in the address in every language.
   */
  key?: string;
  /**
   * Of a tab of Tabs: a count of deck the client shows beside its title, kept fresh, such as the open failures.
   */
  count?: "failures";
  /**
   * Of the window of a Modal: the name of its dialog, ?dialog=<name> in the address opens it.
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
   * Of the root screen: the blocks of its side panel, beside its blocks on a computer, in a sheet on a phone.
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
 * via the `definition` "AppearanceProps".
 */
export interface AppearanceProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  part?: "look" | "pushes";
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
/**
 * This interface was referenced by `Catalog`'s JSON-Schema
 * via the `definition` "ChatProps".
 */
export interface ChatProps {
  title?: string;
  icon?: string;
  span?: 1 | 2 | "full";
  /**
   * The block stands folded under its title, which opens it; for what is seldom needed.
   */
  collapsed?: boolean;
  description?: string;
  data?: Data;
  topics?: Data;
  turn?: Data;
}
