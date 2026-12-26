/** True inside the program, false when a browser shows the pages. */
export const inProgram = 'chrome' in window && Boolean((window.chrome as { webview?: unknown }).webview);

/** What the program can do for its windows. Load it only inside the program. */
export const runtime = () => import('@wailsio/runtime');
