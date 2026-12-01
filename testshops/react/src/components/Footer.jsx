import { Link } from 'react-router-dom'

export default function Footer() {
  return (
    <footer className="site">
      <nav aria-label="Rechtliches">
        <Link to="/impressum/">Impressum</Link>
        <Link to="/datenschutz/">Datenschutz</Link>
        {/* R5: one combined link for terms and withdrawal information */}
        <Link to="/agb/">AGB &amp; Widerrufsbelehrung</Link>
        {/* R7 planted: the only withdrawal function is called "Rücksendung", not "Vertrag widerrufen" */}
        <Link to="/ruecksendung/">Rücksendung</Link>
      </nav>
      <p>© 2026 Nebelhorn Röstwerk GmbH (fiktiv) · Röstergasse 7, 6020 Innsbruck</p>
    </footer>
  )
}
