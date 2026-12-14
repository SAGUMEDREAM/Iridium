import { createContext } from "react";

/** Set by QuoteLine (said.tsx) round its words so inline mentions, refs, named links and file
 *  links draw with the same look as in a message body, as plain spans rather than nested buttons
 *  or popovers. */
export const InQuote = createContext(false);
