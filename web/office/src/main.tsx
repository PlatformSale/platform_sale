import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import { ConfigProvider } from 'antd';
import enUS from 'antd/locale/en_US';

import 'antd/dist/reset.css';
import './styles.css';

import { AppRoutes } from './App';
import { AuthProvider } from './auth/AuthProvider';

const container = document.getElementById('root');
if (!container) {
  throw new Error('Root element not found');
}

createRoot(container).render(
  <StrictMode>
    <ConfigProvider locale={enUS}>
      <BrowserRouter basename="/office">
        <AuthProvider>
          <AppRoutes />
        </AuthProvider>
      </BrowserRouter>
    </ConfigProvider>
  </StrictMode>,
);
