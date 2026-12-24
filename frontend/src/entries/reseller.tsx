import { createRoot } from 'react-dom/client';
import { message } from 'antd';
import axios from 'axios';
import 'antd/dist/reset.css';
import '@/styles/utils.css';
import '@/styles/page-shell.css';
import '@/styles/page-cards.css';

import { setupAxios } from '@/api/axios-init';
import { applyDocumentTitle } from '@/utils';
import { readyI18n } from '@/i18n/react';
import { ThemeProvider } from '@/hooks/useTheme';
import { QueryProvider } from '@/api/QueryProvider';
import ResellerApp from '@/pages/reseller-portal/ResellerApp';

const base = window.X_UI_BASE_PATH || '/';
window.X_UI_RESELLER = true;
window.X_UI_LOGIN_PATH = `${base}reseller/`;

setupAxios();
// The admin pages call /panel/api/...; here that is the reseller's own copy.
axios.defaults.baseURL = `${base}reseller`;
applyDocumentTitle();

const messageContainer = document.getElementById('message');
if (messageContainer) {
  message.config({ getContainer: () => messageContainer });
}

readyI18n().then(() => {
  const root = document.getElementById('app');
  if (root) {
    createRoot(root).render(
      <ThemeProvider>
        <QueryProvider>
          <ResellerApp />
        </QueryProvider>
      </ThemeProvider>,
    );
  }
});
