import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRootRouteWithContext, createRoute, createRouter, Outlet, redirect, RouterProvider } from "@tanstack/react-router";
import "./index.css";
import { ApiError, meQuery, setUnauthorizedHandler } from "./lib/api";
import { AppShell } from "./components/layout";
import { ErrorState, ToastProvider } from "./components/ui";
import { LoginPage } from "./routes/login";
import { DashboardPage } from "./routes/dashboard";
import { CollectionPage, EntryPage, SingletonPage } from "./routes/collection";
import { MediaPage } from "./routes/media";
import { ReleasePage } from "./routes/release";
import { UsersPage } from "./routes/users";
import { AuditPage } from "./routes/audit";
import { AccountPage } from "./routes/account";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: (count, e) => !(e instanceof ApiError && e.status >= 400 && e.status < 500) && count < 2,
    },
  },
});

const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: () => <Outlet />,
  notFoundComponent: () => <ErrorState error={new Error("Halaman tidak ditemukan.")} />,
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  validateSearch: (s: Record<string, unknown>) => ({ next: typeof s.next === "string" ? s.next : undefined }),
  beforeLoad: async ({ context }) => {
    if (await context.queryClient.ensureQueryData(meQuery)) throw redirect({ to: "/" });
  },
  component: LoginPage,
});

const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "app",
  beforeLoad: async ({ context, location }) => {
    const me = await context.queryClient.ensureQueryData(meQuery);
    if (!me) throw redirect({ to: "/login", search: { next: location.href } });
    return { me };
  },
  component: AppShell,
});

const adminOnly = async ({ context }: { context: { queryClient: QueryClient } }) => {
  const me = await context.queryClient.ensureQueryData(meQuery);
  if (me?.role !== "admin") throw redirect({ to: "/" });
};

const routeTree = rootRoute.addChildren([
  loginRoute,
  appRoute.addChildren([
    createRoute({ getParentRoute: () => appRoute, path: "/", component: DashboardPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/c/$collection", component: CollectionPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/c/$collection/$id", component: EntryPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/s/$collection", component: SingletonPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/media", component: MediaPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/release", component: ReleasePage }),
    createRoute({ getParentRoute: () => appRoute, path: "/users", beforeLoad: adminOnly, component: UsersPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/audit", beforeLoad: adminOnly, component: AuditPage }),
    createRoute({ getParentRoute: () => appRoute, path: "/account", component: AccountPage }),
  ]),
]);

const router = createRouter({ routeTree, context: { queryClient }, defaultPreload: "intent", scrollRestoration: true });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

// An expired session anywhere sends the user back to the login page.
setUnauthorizedHandler(() => {
  queryClient.setQueryData(meQuery.queryKey, null);
  if (router.state.location.pathname !== "/login") {
    void router.navigate({ to: "/login", search: { next: router.state.location.href } });
  }
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <RouterProvider router={router} />
      </ToastProvider>
    </QueryClientProvider>
  </StrictMode>,
);
