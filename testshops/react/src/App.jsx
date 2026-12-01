import { lazy, Suspense, useEffect } from 'react'
import { Route, Routes, useLocation } from 'react-router-dom'
import Header from './components/Header.jsx'
import Footer from './components/Footer.jsx'
import CookieBanner from './components/CookieBanner.jsx'
import LoadError from './components/LoadError.jsx'
import { startTrackingWithoutConsent, trackPageView } from './tracker.js'
import Home from './pages/Home.jsx'
import Category from './pages/Category.jsx'
import Product from './pages/Product.jsx'
import Cart from './pages/Cart.jsx'
import Checkout from './pages/Checkout.jsx'
import Impressum from './pages/Impressum.jsx'
import Agb from './pages/Agb.jsx'
import Ruecksendung from './pages/Ruecksendung.jsx'
import UeberUns from './pages/UeberUns.jsx'
import NotFound from './pages/NotFound.jsx'

// Code-split on purpose: the privacy text is a separate chunk that loads after the shell (crawler must wait).
const Datenschutz = lazy(() => import('./pages/Datenschutz.jsx'))

export default function App() {
  const { pathname } = useLocation()

  useEffect(() => { startTrackingWithoutConsent() }, []) // R4: before consent
  useEffect(() => {
    window.scrollTo(0, 0)
    trackPageView(pathname)
  }, [pathname])

  return (
    <>
      <a className="skip" href="#inhalt">Zum Inhalt springen</a>
      <p className="testnote">
        Fiktiver Testshop für den Webshop-Check (Software-Praktikum). Es gibt keine echten Produkte, nichts kann
        bestellt werden, alle Firmendaten sind erfunden.
      </p>
      <Header />
      <main id="inhalt" tabIndex={-1}>
        <LoadError key={pathname}>
          <Suspense fallback={<p className="loading">Wird geladen …</p>}>
            <Routes>
              <Route path="/" element={<Home />} />
              <Route path="/kategorie/:cat" element={<Category />} />
              <Route path="/produkt/:slug" element={<Product />} />
              <Route path="/warenkorb" element={<Cart />} />
              <Route path="/kasse" element={<Checkout />} />
              <Route path="/impressum" element={<Impressum />} />
              <Route path="/datenschutz" element={<Datenschutz />} />
              <Route path="/agb" element={<Agb />} />
              <Route path="/ruecksendung" element={<Ruecksendung />} />
              <Route path="/ueber-uns" element={<UeberUns />} />
              <Route path="*" element={<NotFound />} />
            </Routes>
          </Suspense>
        </LoadError>
      </main>
      <Footer />
      <CookieBanner />
    </>
  )
}
