/**
 * Reports whether the page runs inside the Wails window. Under a plain
 * `ng serve` in a browser the backend is absent, and runtime calls must be
 * skipped.
 */
export function inDesktopHost(): boolean {
  const host = window as unknown as {
    chrome?: { webview?: { postMessage?: unknown } };
    webkit?: { messageHandlers?: { external?: { postMessage?: unknown } } };
    _wails?: unknown;
  };
  return Boolean(
    host._wails ||
    host.chrome?.webview?.postMessage ||
    host.webkit?.messageHandlers?.external?.postMessage,
  );
}

/** Reports whether the operating system is macOS. */
export function onMacOS(): boolean {
  return /Macintosh|Mac OS X/.test(navigator.userAgent);
}

/** Reports whether the operating system is Windows. */
export function onWindows(): boolean {
  return /Windows/.test(navigator.userAgent);
}

/** The file manager's name, for "Show in …" labels. */
export const FILE_MANAGER = onWindows() ? 'Explorer' : onMacOS() ? 'Finder' : 'Files';

/** The trash's name: the Recycle Bin on Windows. */
export const TRASH = onWindows() ? 'Recycle Bin' : 'Trash';
