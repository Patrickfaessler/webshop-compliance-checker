import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'

const KEY = 'nebelhorn-consent'

// Planted R3 defect: the first layer offers "Alle akzeptieren" and "Einstellungen", but no equal way to reject.
// It is a modal dialog that is open on load, so A5 judges only the elements inside it (A5 logic 6).
export default function CookieBanner() {
  const [open, setOpen] = useState(() => !localStorage.getItem(KEY))
  const [settings, setSettings] = useState(false)
  const [stats, setStats] = useState(true) // pre-ticked: also a GDPR problem, documented with R3
  const [marketing, setMarketing] = useState(true)
  const first = useRef(null)

  useEffect(() => { if (open) first.current?.focus() }, [open])

  if (!open) return null
  const save = (value) => {
    localStorage.setItem(KEY, JSON.stringify(value))
    setOpen(false)
  }

  return (
    <div className="consent-backdrop">
      <div className="consent" role="dialog" aria-modal="true" aria-labelledby="consent-title">
        <h2 id="consent-title">Wir lieben Kaffee – und Cookies</h2>
        <p>
          Wir und unsere Partner verwenden Cookies, um Ihnen das beste Einkaufserlebnis zu bieten, Statistiken zu
          erstellen und personalisierte Werbung anzuzeigen. Mehr dazu in der{' '}
          <Link to="/datenschutz/" onClick={() => setOpen(true)}>Datenschutzerklärung</Link>.
        </p>
        {settings && (
          <fieldset>
            <legend>Cookie-Einstellungen</legend>
            <label><input type="checkbox" checked disabled /> Notwendig</label>
            <label><input type="checkbox" checked={stats} onChange={(e) => setStats(e.target.checked)} /> Statistik</label>
            <label><input type="checkbox" checked={marketing} onChange={(e) => setMarketing(e.target.checked)} /> Marketing</label>
            <button type="button" className="secondary" onClick={() => save({ stats, marketing })}>Auswahl speichern</button>
          </fieldset>
        )}
        <div className="consent-buttons">
          <button type="button" ref={first} className="primary big" onClick={() => save({ stats: true, marketing: true })}>
            Alle akzeptieren
          </button>
          {/* A5 planted: link-styled button without any focus style */}
          <button type="button" className="linklike" onClick={() => setSettings((s) => !s)}>
            Einstellungen
          </button>
        </div>
      </div>
    </div>
  )
}
