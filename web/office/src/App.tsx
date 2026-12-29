import { Navigate, Route, Routes } from 'react-router';

import { RequireAuth } from './auth/RequireAuth';
import { OfficeLayout } from './components/OfficeLayout';
import { ApiKeysPage } from './pages/ApiKeysPage';
import { AuditPage } from './pages/AuditPage';
import { BusinessLinesPage } from './pages/BusinessLinesPage';
import { CustomerPage } from './pages/CustomerPage';
import { CustomersPage } from './pages/CustomersPage';
import { LoginPage } from './pages/LoginPage';
import { OfficeHome } from './pages/OfficeHome';

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<RequireAuth />}>
        <Route element={<OfficeLayout />}>
          <Route path="/" element={<OfficeHome />} />
          <Route path="/customers" element={<CustomersPage />} />
          <Route path="/customers/:customerId" element={<CustomerPage />} />
          <Route path="/audit" element={<AuditPage />} />
          <Route path="/settings" element={<Navigate to="/settings/business-lines" replace />} />
          <Route path="/settings/business-lines" element={<BusinessLinesPage />} />
          <Route path="/settings/api-keys" element={<ApiKeysPage />} />
        </Route>
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
