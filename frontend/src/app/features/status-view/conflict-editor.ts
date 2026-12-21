import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { ConflictVersions } from '@backend/domain';
import { Service as ConflictsService } from '@backend/features/conflicts';
import { DialogStore } from '@core/dialogs/dialog-store';
import { OperationsStore } from '@core/operations/operations-store';
import { SettingsStore } from '@core/settings/settings-store';
import type { RepositorySession } from '@core/workspace/repository-session';
import { Icon } from '@shared/icon';
import { parseConflicts, resolveBlock, writeBlocks, type ConflictBlock } from './conflict-blocks';

/**
 * Resolves one conflicted file (mockup 03, version 1): the file as git left
 * it with the marker lines highlighted and each side tinted, a choice per
 * block, previous and next, take a whole side, edit the text, the external
 * merge tool, and mark resolved. Deleted and binary files get choices
 * instead of an editor.
 */
@Component({
  selector: 'app-conflict-editor',
  imports: [FormsModule, Icon],
  templateUrl: './conflict-editor.html',
  styleUrl: './conflict-editor.css',
})
export class ConflictEditor {
  readonly session = input.required<RepositorySession>();
  readonly path = input.required<string>();
  private readonly operations = inject(OperationsStore);
  private readonly dialogs = inject(DialogStore);
  private readonly settings = inject(SettingsStore);

  protected readonly versions = signal<ConflictVersions | undefined>(undefined);
  protected readonly blocks = signal<ConflictBlock[]>([]);
  protected readonly editing = signal(false);
  protected readonly text = signal('');
  protected readonly current = signal(0);
  protected readonly dirty = signal(false);

  protected readonly conflictIndexes = computed(() =>
    this.blocks()
      .map((block, index) => (block.kind === 'conflict' ? index : -1))
      .filter((index) => index >= 0),
  );
  protected readonly kind = computed(
    () =>
      this.session()
        .workingCopy()
        .conflicts?.find((conflict) => conflict.path === this.path())?.kind ?? 'bothModified',
  );
  protected readonly special = computed(
    () =>
      this.versions()?.binary ||
      ['deletedByUs', 'deletedByThem', 'bothDeleted', 'addedByUs', 'addedByThem'].includes(
        this.kind(),
      ),
  );

  constructor() {
    effect(() => {
      const path = this.path();
      void this.load(path);
    });
  }

  private async load(path: string): Promise<void> {
    const versions = await this.operations.run('Read conflict', () =>
      ConflictsService.Versions(this.session().repositoryId, path),
    );
    this.versions.set(versions);
    this.blocks.set(parseConflicts(versions?.working ?? ''));
    this.text.set(versions?.working ?? '');
    this.editing.set(false);
    this.dirty.set(false);
    this.current.set(0);
  }

  protected choose(index: number, choice: 'ours' | 'theirs' | 'both' | 'bothTheirsFirst'): void {
    this.blocks.set(resolveBlock(this.blocks(), index, choice));
    this.text.set(writeBlocks(this.blocks()));
    this.dirty.set(true);
  }

  protected move(step: number): void {
    const count = this.conflictIndexes().length;
    if (!count) return;
    this.current.set((this.current() + step + count) % count);
    const index = this.conflictIndexes()[this.current()];
    document
      .getElementById(`conflict-${index}`)
      ?.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }

  protected startEditing(): void {
    this.text.set(writeBlocks(this.blocks()));
    this.editing.set(true);
  }

  protected finishEditing(): void {
    this.blocks.set(parseConflicts(this.text()));
    this.editing.set(false);
    this.dirty.set(true);
  }

  protected async save(): Promise<number | undefined> {
    const content = this.editing() ? this.text() : writeBlocks(this.blocks());
    const left = await this.operations.run('Save', () =>
      ConflictsService.SaveResult(this.session().repositoryId, this.path(), content),
    );
    if (left !== undefined) {
      this.dirty.set(false);
      if (this.editing()) this.finishEditing();
    }
    return left;
  }

  protected async resolve(): Promise<void> {
    const left = this.dirty() || this.editing() ? await this.save() : this.conflictIndexes().length;
    if (left === undefined) return;
    if (left > 0) {
      const confirmed = await this.dialogs.confirm({
        title: 'Conflict markers are left',
        message: `${this.path()} still has ${left} conflict ${left === 1 ? 'block' : 'blocks'}. Mark it resolved anyway?`,
        confirm: 'Mark resolved',
        danger: true,
      });
      if (!confirmed) return;
    }
    await this.operations.runOutcome('Mark resolved', () =>
      ConflictsService.MarkResolved(this.session().repositoryId, [this.path()], left > 0),
    );
  }

  protected async takeSide(side: 'ours' | 'theirs'): Promise<void> {
    await this.operations.runOutcome('Take ' + side, () =>
      ConflictsService.TakeSide(this.session().repositoryId, [this.path()], side),
    );
  }

  protected async mergeTool(): Promise<void> {
    await this.operations.runOutcome('Merge tool', () =>
      ConflictsService.OpenMergeTool(
        this.session().repositoryId,
        this.path(),
        this.settings.get('tools.mergeTool'),
      ),
    );
  }

  protected lineNumbers(block: ConflictBlock): number {
    return block.kind === 'text' ? block.lines.length : 0;
  }
}
