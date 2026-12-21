import { Component, computed, input, output } from '@angular/core';
import type { StatusEntry } from '@backend/domain';
import { fileName, folderName } from '@shared/format';
import { IconButton } from '@shared/icon-button';
import { StatusLetter } from '@shared/status-letter';

/** One group of the File status view: staged, unstaged or conflicts. */
@Component({
  selector: 'app-file-list',
  imports: [IconButton, StatusLetter],
  template: `
    <div class="header">
      @if (headerCheckbox()) {
        <input
          type="checkbox"
          class="checkbox"
          [checked]="checked()"
          (change)="all.emit()"
          [title]="allLabel()"
        />
      }
      <span class="section-title">{{ title() }}</span>
      <span class="count">{{ entries().length }}</span>
      <span class="space"></span>
      @if (entries().length && allLabel()) {
        <button type="button" class="link" (click)="all.emit()">
          {{ allLabel() }}
        </button>
      }
    </div>
    @for (entry of sorted(); track entry.path) {
      <div
        class="file"
        role="option"
        [class.selected]="selectedPath() === entry.path"
        (click)="selected.emit(entry)"
        (dblclick)="toggled.emit(entry)"
        (contextmenu)="menu.emit({ event: $event, entry })"
      >
        @if (checkboxes()) {
          <input
            type="checkbox"
            class="checkbox"
            [checked]="isChecked()(entry)"
            (click)="$event.stopPropagation()"
            (change)="toggled.emit(entry)"
          />
        }
        <app-status-letter [status]="conflict() ? 'conflict' : entry.status" />
        <span class="name">{{ fileName(entry.path) }}</span>
        <span class="folder">{{ folderName(entry.path) }}</span>
        @if (entry.binary) {
          <span class="muted small">binary</span>
        } @else {
          <span class="counts">
            @if (entry.additions) {
              <span class="additions">+{{ entry.additions }}</span>
            }
            @if (entry.deletions) {
              <span class="deletions">−{{ entry.deletions }}</span>
            }
          </span>
        }
        @if (discardable()) {
          <app-icon-button
            icon="discard"
            label="Discard"
            [size]="14"
            (pressed)="$event.stopPropagation(); discarded.emit(entry)"
          />
        }
        @if (actionIcon(); as icon) {
          <app-icon-button
            [icon]="icon"
            [label]="actionLabel()"
            [size]="14"
            (pressed)="$event.stopPropagation(); toggled.emit(entry)"
          />
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      padding: 0 6px 8px;
    }
    .header {
      position: sticky;
      top: 0;
      z-index: 1;
      display: flex;
      align-items: center;
      gap: 8px;
      height: 34px;
      padding: 0 10px;
      background: var(--color-background);
    }
    .count {
      color: var(--color-text-subtle);
      font-size: var(--text-xs);
    }
    .space {
      flex: 1;
    }
    .link {
      padding: 0;
      border: none;
      background: none;
      color: var(--color-accent);
      cursor: pointer;
    }
    .file {
      display: flex;
      align-items: center;
      gap: 8px;
      height: 30px;
      padding: 0 6px 0 10px;
      border-radius: var(--radius-sm);
      cursor: default;
    }
    .file:hover {
      background: var(--color-hover);
    }
    .file.selected {
      background: var(--color-selection);
    }
    .name {
      flex: none;
      max-width: 50%;
      overflow: hidden;
      color: var(--color-text-strong);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .folder {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      color: var(--color-text-subtle);
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .counts {
      display: flex;
      gap: 4px;
      font-size: var(--text-sm);
    }
    .small {
      font-size: var(--text-xs);
    }
  `,
})
export class FileList {
  readonly title = input.required<string>();
  readonly entries = input.required<StatusEntry[]>();
  readonly selectedPath = input('');
  readonly allLabel = input('');
  readonly actionIcon = input<'plus' | 'minus' | undefined>(undefined);
  readonly actionLabel = input('');
  readonly discardable = input(false);
  readonly conflict = input(false);
  readonly checkboxes = input(false);
  readonly headerCheckbox = input(false);
  readonly checked = input(false);
  readonly isChecked = input<(entry: StatusEntry) => boolean>(() => false);
  readonly selected = output<StatusEntry>();
  readonly toggled = output<StatusEntry>();
  readonly discarded = output<StatusEntry>();
  readonly all = output<void>();
  readonly menu = output<{ event: MouseEvent; entry: StatusEntry }>();
  readonly sortBy = input<'path' | 'name' | 'status'>('path');

  protected readonly fileName = fileName;
  protected readonly folderName = folderName;

  protected readonly sorted = computed(() => {
    const entries = [...this.entries()];
    const key = this.sortBy();
    return entries.sort((first, second) =>
      key === 'name'
        ? fileName(first.path).localeCompare(fileName(second.path))
        : key === 'status'
          ? first.status.localeCompare(second.status) || first.path.localeCompare(second.path)
          : first.path.localeCompare(second.path),
    );
  });
}
