import { createContext } from 'react';

// WidgetSize is the size of the card a widget is drawn in, such as 2x1; without one it takes its first size.
export const WidgetSize = createContext<string | undefined>(undefined);
