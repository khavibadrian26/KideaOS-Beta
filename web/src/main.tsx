// SPDX-License-Identifier: Apache-2.0

import React from 'react';
import ReactDOM from 'react-dom/client';
import '@fontsource/roboto/400.css';
import '@fontsource/roboto/500.css';
import '@fontsource/roboto/600.css';
import App from './App';
import { ErrorBoundary } from './components/ui/ErrorBoundary';
import './index.css';
import './components/AdvancedLayout.css';
import './components/ui/FloatingDock.css';
import { initPwaPromptCapture, registerServiceWorker } from './utils/pwa';

initPwaPromptCapture();
registerServiceWorker();

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ErrorBoundary variant="app">
      <App />
    </ErrorBoundary>
  </React.StrictMode>
);
