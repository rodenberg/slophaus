import { Injectable } from '@angular/core';
import { onRuntimeEvent } from '@core/runtime/runtime-events';
import { RepositorySession } from './repository-session';

/**
 * One RepositorySession per open repository, so two tabs never share state.
 * Sessions reload only the parts a repository:changed event names.
 */
@Injectable({ providedIn: 'root' })
export class SessionsStore {
  private readonly sessions = new Map<string, RepositorySession>();

  constructor() {
    onRuntimeEvent<{ repositoryId: string; parts: string[] }>('repository:changed', (event) => {
      this.sessions.get(event.repositoryId)?.changed(event.parts ?? []);
    });
    onRuntimeEvent('window:focused', () => {
      for (const session of this.sessions.values()) {
        if (session.active) {
          session.checkNow();
        }
      }
    });
  }

  session(repositoryId: string): RepositorySession {
    let session = this.sessions.get(repositoryId);
    if (!session) {
      session = new RepositorySession(repositoryId);
      this.sessions.set(repositoryId, session);
    }
    for (const other of this.sessions.values()) {
      other.active = other === session;
    }
    return session;
  }

  peek(repositoryId: string): RepositorySession | undefined {
    return this.sessions.get(repositoryId);
  }

  drop(repositoryId: string): void {
    this.sessions.delete(repositoryId);
  }
}
