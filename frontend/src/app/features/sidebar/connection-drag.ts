/** The type of the drag data that carries a connection between folder cards. */
export const CONNECTION_DRAG_TYPE = 'application/x-shuttle-connection';

/** Reports whether a drag carries a connection. */
export function carriesConnection(event: DragEvent): boolean {
  return event.dataTransfer?.types.includes(CONNECTION_DRAG_TYPE) ?? false;
}

/** The connection a drop carries, if any. */
export function droppedConnection(event: DragEvent): string | undefined {
  return event.dataTransfer?.getData(CONNECTION_DRAG_TYPE) || undefined;
}
