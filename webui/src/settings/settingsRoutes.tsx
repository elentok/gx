import { lazy } from "react"
import { Navigate, type RouteObject } from "react-router"
import type { RouteFetchers } from "../routes"
import { sectionPath } from "./SettingsShell"

const accountPagesModule = () => import("./AccountPages")
const AuthenticatorPage = lazy(() =>
  accountPagesModule().then(({ AuthenticatorPage }) => ({ default: AuthenticatorPage })),
)
const ChangePasswordPage = lazy(() =>
  accountPagesModule().then(({ ChangePasswordPage }) => ({ default: ChangePasswordPage })),
)

const settingsPagesModule = () => import("./SettingsPage")
const CertificatePage = lazy(() =>
  settingsPagesModule().then(({ CertificatePage }) => ({ default: CertificatePage })),
)
const ClaudeSettingsPage = lazy(() =>
  settingsPagesModule().then(({ ClaudeSettingsPage }) => ({ default: ClaudeSettingsPage })),
)
const SettingsPage = lazy(() =>
  settingsPagesModule().then(({ SettingsPage }) => ({ default: SettingsPage })),
)
const UnknownSettingsPage = lazy(() =>
  settingsPagesModule().then(({ UnknownSettingsPage }) => ({ default: UnknownSettingsPage })),
)
const WebLoginPage = lazy(() =>
  settingsPagesModule().then(({ WebLoginPage }) => ({ default: WebLoginPage })),
)
const WebLoginsPage = lazy(() =>
  settingsPagesModule().then(({ WebLoginsPage }) => ({ default: WebLoginsPage })),
)

export function settingsRoutes(fetchers: RouteFetchers): RouteObject[] {
  const settingsPage = (
    <SettingsPage
      fetchAuth={fetchers.authState}
      fetchList={fetchers.logins}
      fetchSettings={fetchers.settings}
      fetchEpics={fetchers.epicList}
      signOut={fetchers.signOut}
    />
  )
  return [
    { path: "/settings", element: settingsPage },
    { path: "/settings/s/:section", element: settingsPage },
    { path: "/settings/p/:project", element: settingsPage },
    { path: "/settings/p/:project/s/:section", element: settingsPage },
    { path: "/settings/logins", element: <WebLoginsPage fetchPage={fetchers.loginsPage} /> },
    {
      path: "/settings/logins/:id",
      element: <WebLoginPage fetchList={fetchers.logins} signOut={fetchers.signOut} />,
    },
    {
      path: "/settings/password",
      element: <ChangePasswordPage fetchAuth={fetchers.authState} fetchList={fetchers.logins} />,
    },
    {
      path: "/settings/authenticator",
      element: <AuthenticatorPage fetchAuth={fetchers.authState} fetchList={fetchers.logins} />,
    },
    { path: "/settings/certificate", element: <CertificatePage fetchAuth={fetchers.authState} /> },
    { path: "/settings/claude", element: <ClaudeSettingsPage /> },
    { path: "/settings/agents", element: <Navigate to={sectionPath("agents")} replace /> },
    { path: "/settings/*", element: <UnknownSettingsPage /> },
  ]
}
