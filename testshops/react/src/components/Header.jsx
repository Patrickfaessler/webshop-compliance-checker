import { useState } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { useCart } from '../cart.jsx'

export default function Header() {
  const { count } = useCart()
  const [q, setQ] = useState('')
  const [menuOpen, setMenuOpen] = useState(false)
  const navigate = useNavigate()

  return (
    <header className="site">
      <Link className="brand" to="/">Kaffeerösterei Nebelhorn</Link>
      <button
        type="button"
        className="menu-toggle"
        aria-expanded={menuOpen}
        aria-controls="hauptmenue"
        onClick={() => setMenuOpen((o) => !o)}
      >
        Menü
      </button>
      <nav id="hauptmenue" aria-label="Hauptmenü" className={menuOpen ? 'open' : ''}>
        <NavLink to="/" end>Start</NavLink>
        <NavLink to="/kategorie/bohnen/">Kaffeebohnen</NavLink>
        <NavLink to="/kategorie/espresso/">Espresso</NavLink>
        <NavLink to="/ueber-uns/">Über uns</NavLink>
      </nav>
      <form
        role="search"
        className="search"
        onSubmit={(e) => { e.preventDefault(); navigate(`/kategorie/bohnen/?q=${encodeURIComponent(q)}`) }}
      >
        <label htmlFor="suche" className="visually-hidden">Produkte suchen</label>
        <input id="suche" type="search" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Suchen …" />
        <button type="submit">Suchen</button>
      </form>
      {/* A5 planted (only judged once the consent dialog is gone): the cart link loses its outline, no other focus style */}
      <Link className="icon-btn cart-btn" to="/warenkorb/">
        <span aria-hidden="true">🛒</span> Warenkorb ({count})
      </Link>
    </header>
  )
}
