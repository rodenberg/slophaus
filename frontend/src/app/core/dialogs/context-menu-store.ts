import { Injectable, signal } from '@angular/core';
import type { IconName } from '@shared/icon';

/** One entry of a context menu; a separator when it has no title. */
export interface MenuItem {
  title?: string;
  icon?: IconName;
  shortcut?: string;
  danger?: boolean;
  disabled?: boolean;
  run?: () => void;
  children?: MenuItem[];
}

/** An open context menu at a point of the window. */
export interface OpenMenu {
  x: number;
  y: number;
  items: MenuItem[];
}

/** Opens one context menu at a time. */
@Injectable({ providedIn: 'root' })
export class ContextMenuStore {
  readonly menu = signal<OpenMenu | undefined>(undefined);

  open(event: MouseEvent, items: MenuItem[]): void {
    event.preventDefault();
    event.stopPropagation();
    this.menu.set({ x: event.clientX, y: event.clientY, items });
  }

  close(): void {
    this.menu.set(undefined);
  }
}

/** A separator line between groups of items. */
export const SEPARATOR: MenuItem = {};
