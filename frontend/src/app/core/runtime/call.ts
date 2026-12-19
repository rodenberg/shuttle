import { inDesktopHost } from './desktop-host';

/**
 * Calls the backend inside the desktop window, or returns the fallback under
 * a plain `ng serve`, where there is no backend.
 */
export async function callBackend<Result>(
  call: () => Promise<Result>,
  fallback: Result,
): Promise<Result> {
  if (!inDesktopHost()) {
    return fallback;
  }
  return call();
}
