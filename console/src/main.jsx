import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App.jsx'
import './styles/tokens.css'
import './styles/base.css'
import './styles/states.css'
import './styles/frame.css'
import './styles/menu.css'
import './styles/panel.css'
import './styles/gate.css'
import './styles/rows.css'
import './styles/screens.css'
import './styles/matching.css'
import './styles/check.css'
import './styles/assistants.css'
import './styles/webhooks.css'
import './styles/buy.css'
import './styles/home.css'
import './styles/daily.css'

// A notice that is touched while the app is open asks it to go to a screen; see public/sw.js.
navigator.serviceWorker?.addEventListener('message', ({ data }) => {
  if (/^#\//.test(data?.go || '')) window.location.hash = data.go
})

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
)
