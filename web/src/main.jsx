import React from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import { LayerProvider } from '@astryxdesign/core/Layer'
import '@astryxdesign/core/reset.css'
import '@astryxdesign/core/astryx.css'
import { I18nProvider } from './i18n/index.jsx'
import { ThemeProvider } from './theme.jsx'
import App from './App.jsx'

createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <LayerProvider>
      <I18nProvider>
        <ThemeProvider>
          <BrowserRouter>
            <App />
          </BrowserRouter>
        </ThemeProvider>
      </I18nProvider>
    </LayerProvider>
  </React.StrictMode>,
)
