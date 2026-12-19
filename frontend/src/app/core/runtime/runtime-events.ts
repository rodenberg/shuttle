import { Events } from '@wailsio/runtime';
import { inDesktopHost } from './desktop-host';

/**
 * Subscribes to an event emitted by the Go backend and returns the function
 * that unsubscribes. Outside the desktop window it does nothing.
 */
export function onRuntimeEvent<Payload>(
  name: string,
  callback: (payload: Payload) => void,
): () => void {
  if (!inDesktopHost()) {
    return () => undefined;
  }
  return Events.On(name, (event) => callback(event.data as Payload));
}
