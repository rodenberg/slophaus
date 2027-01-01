import { bootstrapApplication } from '@angular/platform-browser';
import { appConfig } from './app/app.config';
import { App } from './app/app';
import { hideNativeContextMenu } from './app/core/runtime/native-context-menu';
import { keepTextAsTyped } from './app/core/runtime/plain-text-fields';

hideNativeContextMenu();
keepTextAsTyped();

bootstrapApplication(App, appConfig).catch((err) => console.error(err));
