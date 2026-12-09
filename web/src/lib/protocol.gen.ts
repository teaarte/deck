// Code generated from schemas/catalog.json by scripts/catalog-types.mjs. DO NOT EDIT.
import type {Action, Data} from "./catalog.gen";

/**
 * The version of deck's protocol every message carries; an adapter refuses a message of another version with the screen's error.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "version".
 */
export type Version = "deck/1";
/**
 * A message of deck's protocol: a whole screen or widget, or a patch of one block's data.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "message".
 */
export type Message = Screen | Patch;
/**
 * The ids of the nodes a container holds, in order; of tabs, a node a tab with its title.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "childIds".
 */
export type ChildIds = string[];
/**
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "amount".
 */
export type Amount = number;
/**
 * A JSON Patch (RFC 6902) of the block's data; deck sends one op, an add at the path "" that gives the block's data whole.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "jsonPatch".
 */
export type JsonPatch = PatchOp[];

export interface Protocol {
  version?: Version;
  message?: Message;
  screen?: Screen;
  patch?: Patch;
  jsonPatch?: JsonPatch;
  patchOp?: PatchOp;
  node?: Node;
  childIds?: ChildIds;
  widget?: Widget;
  outField?: OutField;
  series?: Series;
  skin?: Skin;
  skinLook?: SkinLook;
  amount?: Amount;
  readState?: ReadState;
}
/**
 * A whole screen or widget.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
 * This interface was referenced by `Protocol`'s JSON-Schema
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
  children?: ChildIds;
  /**
   * The fields of a block as its kind declares them in components, and of a dialog its name, primary and compact.
   */
  props?: {};
  widget?: Widget;
}
/**
 * A widget: the fields deck gives it, those it takes back, its buttons and the place of each for every size.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
   * For each size of sizes, the role of each field of out and in and of each action, keyed out:<name>, in:<name> and action:<index>, with no pixels of one platform.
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
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "outField".
 */
export interface OutField {
  name: string;
  /**
   * The label of the field, in the owner's language.
   */
  title?: string;
  /**
   * object only in deck's own widgets: the answer of a read whole, such as the chat's topic, topics and turn
   */
  type?: "number" | "string" | "boolean" | "array" | "object";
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
 * A widget's look: parameters the client draws, with no CSS of its own; a missing or broken skin is the theme's plain skin.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
    /**
     * The size of the card the picture is drawn for; for every size without one.
     */
    size?: string;
  }[];
  /**
   * The main of a GLSL ES 3.0 fragment shader, run only in a sandboxed frame of the second origin; an adapter may skip it.
   */
  shader?: string;
}
/**
 * The parameters of a skin, each from 0 to 1 but the material's colors.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
 * A change of one block's data.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
 * The one operation of a patch: the block's data whole. An adapter refuses any other op as a newer protocol.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "patchOp".
 */
export interface PatchOp {
  op: "add";
  /**
   * The JSON Pointer of the whole block's data.
   */
  path: "";
  value: Data;
}
/**
 * A named line of numbers, as a chart draws it.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
 * via the `definition` "series".
 */
export interface Series {
  label: string;
  values: number[];
}
/**
 * What the owner has opened on a screen, which an adapter sends with a read.
 *
 * This interface was referenced by `Protocol`'s JSON-Schema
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
