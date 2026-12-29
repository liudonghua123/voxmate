import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { Routes, Route, Navigate, useNavigate, useLocation } from 'react-router-dom'
import { api, getToken, logout } from './api.js'
import { useI18n } from './i18n/index.jsx'
import Shell from './components/Shell.jsx'
import Login from './pages/Login.jsx'
import Dashboard from './pages/Dashboard.jsx'
import Devices from './pages/Devices.jsx'
import Agents from './pages/Agents.jsx'
import Tools from './pages/Tools.jsx'
import Push from './pages/Push.jsx'
import Firmware from './pages/Firmware.jsx'
import Simulator from './pages/Simulator.jsx'
import NotFound from './pages/NotFound.jsx'

const AppCtx = createContext({ toast: () => {} })
export const useApp = () => useContext(AppCtx)

const PAGE_TITLE = {
  '/': 'dash.title',
  '/devices': 'dev.title',
  '/agents': 'ag.title',
  '/tools': 'tl.title',
  '/push': 'ps.title',
  '/firmware': 'fw.title',
  '/simulator': 'sim.title',
}

export default function App() {
  const [me, setMe] = useState(null)
  const [toastMsg, setToastMsg] = useState('')
  const navigate = useNavigate()
  const { t } = useI18n()
  const location = useLocation()

  const toast = useCallback((msg) => {
    setToastMsg(msg)
    setTimeout(() => setToastMsg(''), 2400)
  }, [])

  useEffect(() => {
    if (!getToken()) return
    api('/me').then(setMe).catch(() => logout())
  }, [])

  /* keep the document title in sync with locale + route */
  useEffect(() => {
    const key = PAGE_TITLE[location.pathname]
    document.title = key ? `${t(key)} · ${t('shell.console')}` : t('shell.console')
  }, [location.pathname, t])

  function onLogout() {
    logout()
    navigate('/login')
  }

  const ctx = { toast, me, tenant: me?.tenant, user: me?.user }

  return (
    <AppCtx.Provider value={ctx}>
      {getToken() ? (
        <Routes>
          <Route path="*" element={(
            <Shell tenant={me?.tenant} user={me?.user} onLogout={onLogout}>
              <Routes>
                <Route path="/" element={<Dashboard />} />
                <Route path="/login" element={<Navigate to="/" replace />} />
                <Route path="/devices" element={<Devices />} />
                <Route path="/agents" element={<Agents />} />
                <Route path="/tools" element={<Tools />} />
                <Route path="/push" element={<Push />} />
                <Route path="/firmware" element={<Firmware />} />
                <Route path="/simulator" element={<Simulator />} />
                <Route path="*" element={<NotFound />} />
              </Routes>
            </Shell>
          )} />
        </Routes>
      ) : (
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="*" element={<Navigate to="/login" replace />} />
        </Routes>
      )}
      {toastMsg && <div className="toast">{toastMsg}</div>}
    </AppCtx.Provider>
  )
}
