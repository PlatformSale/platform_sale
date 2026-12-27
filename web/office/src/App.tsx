import { Navigate, Route, Routes } from 'react-router';

import { RequireAuth } from './auth/RequireAuth';
import { LoginPage } from './pages/LoginPage';
import { OfficeHome } from './pages/OfficeHome';

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<RequireAuth />}>
        <Route path="/" element={<OfficeHome />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
