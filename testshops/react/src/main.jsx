import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import App from './App.jsx'
import { basename } from './base.js'
import { CartProvider } from './cart.jsx'
import './styles.css'

// The HTML template has no lang attribute; the app sets it (planted for A6: the rule must read the rendered DOM).
document.documentElement.lang = 'de'

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <BrowserRouter basename={basename}>
      <CartProvider>
        <App />
      </CartProvider>
    </BrowserRouter>
  </StrictMode>,
)
