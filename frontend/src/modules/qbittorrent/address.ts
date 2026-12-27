/** As it is typed and shown: without what goes without saying. */
export const bare = (url: string): string => url.trim().replace(/^http:\/\//i, "").replace(/\/+$/, "");

/** The password that is kept only goes to the server it was given for. */
export const sameServer = (a: string, b: string): boolean => bare(a).toLowerCase() === bare(b).toLowerCase();
