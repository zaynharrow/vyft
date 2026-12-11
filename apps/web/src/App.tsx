import { RouterProvider } from "react-aria-components";
import {
  BrowserRouter,
  Navigate,
  Route,
  Routes,
  useHref,
  useNavigate,
} from "react-router";
import Layout from "./components/layout";
import PageContainer from "./components/page/container";
import {
  EnvironmentGuard,
  EnvironmentRedirect,
} from "./components/project/env-switcher";
import { RequireAuth } from "./lib/auth";
import Login from "./pages/login/index";
import Projects from "./pages/projects/index";
import Services from "./pages/projects/services/index";
import ProjectSettings from "./pages/projects/settings/index";
import SharedVariables from "./pages/projects/variables/index";
import Registries from "./pages/registries/index";

function AppRoutes() {
  const navigate = useNavigate();

  return (
    <RouterProvider navigate={navigate} useHref={useHref}>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          element={
            <RequireAuth>
              <Layout />
            </RequireAuth>
          }
        >
          <Route element={<PageContainer />}>
            <Route path="/" element={<Projects />} />
            <Route path="/projects" element={<Projects />} />
            <Route path="/registries" element={<Registries />} />
          </Route>
          <Route path="/projects/:project">
            <Route index element={<Navigate to="services" replace />} />
            <Route
              path="services"
              element={
                <EnvironmentRedirect page="services">
                  <Services />
                </EnvironmentRedirect>
              }
            />
            <Route
              path="variables"
              element={<EnvironmentRedirect page="variables" />}
            />
            <Route path="environments/:env" element={<EnvironmentGuard />}>
              <Route index element={<Navigate to="services" replace />} />
              <Route path="services" element={<Services />} />
              <Route element={<PageContainer />}>
                <Route path="variables" element={<SharedVariables />} />
              </Route>
            </Route>
            <Route element={<PageContainer wide />}>
              <Route path="settings" element={<ProjectSettings />} />
            </Route>
          </Route>
        </Route>
      </Routes>
    </RouterProvider>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <AppRoutes />
    </BrowserRouter>
  );
}
