import { Injectable, signal } from '@angular/core';
import type { GitInformation } from '@backend/domain';
import { Service as SettingsService } from '@backend/features/settings';
import { inDesktopHost } from '@core/runtime/desktop-host';

/** The preferences of the settings table (section 9.2), loaded once. */
@Injectable({ providedIn: 'root' })
export class SettingsStore {
  readonly values = signal<Record<string, string>>({});
  readonly git = signal<GitInformation | undefined>(undefined);

  constructor() {
    void this.refresh();
  }

  async refresh(): Promise<void> {
    if (!inDesktopHost()) {
      return;
    }
    const [values, git] = await Promise.all([
      SettingsService.All(),
      SettingsService.GitInformation(),
    ]);
    this.values.set((values ?? {}) as Record<string, string>);
    this.git.set(git);
  }

  get(key: string): string {
    return this.values()[key] ?? '';
  }

  bool(key: string): boolean {
    return this.get(key) === 'true';
  }

  number(key: string): number {
    return Number(this.get(key)) || 0;
  }

  async set(key: string, value: string): Promise<void> {
    await SettingsService.Set(key, value);
    this.values.update((values) => ({ ...values, [key]: value }));
    if (key === 'git.executable') {
      this.git.set(await SettingsService.GitInformation());
    }
  }
}
