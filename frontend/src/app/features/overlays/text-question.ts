import { Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { DialogStore } from '@core/dialogs/dialog-store';
import { DialogFrame } from '@shared/dialog-frame';

/** A question that wants one line of text, such as a new name. */
@Component({
  selector: 'app-text-question',
  imports: [DialogFrame, FormsModule],
  template: `
    @if (dialogs.question(); as question) {
      <app-dialog-frame
        [title]="question.title"
        [width]="440"
        (closed)="question.resolve(undefined)"
      >
        <label class="field">
          <span class="field-label">{{ question.label }}</span>
          <input
            class="text-input"
            [(ngModel)]="question.value"
            (keydown.enter)="question.resolve(question.value)"
            autofocus
          />
        </label>
        <ng-container dialog-footer>
          <button type="button" class="button" (click)="question.resolve(undefined)">Cancel</button>
          <button
            type="button"
            class="button primary"
            [disabled]="!question.value.trim()"
            (click)="question.resolve(question.value)"
          >
            {{ question.confirm }}
          </button>
        </ng-container>
      </app-dialog-frame>
    }
  `,
})
export class TextQuestionDialog {
  protected readonly dialogs = inject(DialogStore);
}
