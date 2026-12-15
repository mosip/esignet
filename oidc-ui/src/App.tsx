import { useEffect, useState, useContext } from "react";
import { createBrowserRouter, RouterProvider } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { I18nContext } from "@thunderid/react";
import "./App.css";
import NavHeader from "./components/NavHeader";
import Footer from "./components/Footer";
import AppRouter from "./routes/AppRouter";
import LoadingIndicator from "./components/LoadingIndicator";
import { initializeCSSVariables } from "./services/css-variable.service";
import { LoadingStates } from "./constants/states";
import type { LoadingState } from "./constants/states";

const RTL_LANGUAGES = ["ar"];

/**
 * Syncs document direction (ltr/rtl) based on the SDK's current language.
 * Must be rendered inside ThunderIDProvider.
 */
function LanguageDirectionSync() {
  const i18n = useContext(I18nContext);
  const currentLanguage = i18n?.currentLanguage;

  useEffect(() => {
    if (!currentLanguage) return;
    const baseCode = currentLanguage.split("-")[0].toLowerCase();
    const dir = RTL_LANGUAGES.includes(baseCode) ? "rtl" : "ltr";
    const root = document.documentElement;
    const applyDirection = () => {
      if (root.dir !== dir) root.dir = dir;
    };
    applyDirection();
    root.lang = currentLanguage;

    const observer = new MutationObserver(applyDirection);
    observer.observe(root, { attributes: true, attributeFilter: ["dir"] });
    return () => observer.disconnect();
  }, [currentLanguage]);

  return null;
}

function AppLayout() {
  return (
    <>
      <LanguageDirectionSync />
      <div className="flex flex-col min-h-screen">
        <NavHeader />
        <main className="flex-1 z-0">
          <AppRouter />
        </main>
        <Footer />
      </div>
    </>
  );
}

// createBrowserRouter (data router) is required for useBlocker in AppRouter.
// path "*" ensures AppLayout renders fir every URL; AppRouter's <Route> handles
// the specific path matchung internally
const router = createBrowserRouter([{ path: "*", element: <AppLayout /> }]);

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        const status = (error as { response?: { status?: number } })?.response
          ?.status;
        if (status && status >= 400 && status < 500) return false;
        return failureCount < 3;
      },
    },
  },
});

export default function App() {
  const [status, setStatus] = useState<LoadingState>(LoadingStates.LOADING);

  useEffect(() => {
    initializeCSSVariables();
    setStatus(LoadingStates.LOADED);
  }, []);

  if (status === LoadingStates.LOADING) {
    return (
      <div className="align-loading-center">
        <LoadingIndicator size="large" />
      </div>
    );
  }

  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  );
}
