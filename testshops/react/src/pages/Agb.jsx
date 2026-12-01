import { Link } from 'react-router-dom'
import Title from '../components/Title.jsx'

// Terms and the withdrawal information on one page, reached by one combined footer link (R5).
export default function Agb() {
  return (
    <>
      <Title>AGB &amp; Widerrufsbelehrung</Title>
      <h1>Allgemeine Geschäftsbedingungen</h1>
      <p className="stand">Stand: 1. November 2026 (fiktiv)</p>
      <h2>§ 1 Geltungsbereich</h2>
      <p>Diese AGB gelten für alle Bestellungen von Verbraucherinnen und Verbrauchern über den Online-Shop der
        Nebelhorn Röstwerk GmbH.</p>
      <h2>§ 2 Vertragsschluss</h2>
      <p>Die Darstellung der Produkte ist kein bindendes Angebot. Mit dem Absenden der Bestellung geben Sie ein
        verbindliches Angebot ab; der Vertrag kommt mit unserer Auftragsbestätigung per E-Mail zustande.</p>
      <h2>§ 3 Preise und Versand</h2>
      <p>Alle Preise in Euro inklusive Umsatzsteuer. Versand innerhalb Österreichs 4,90 €, ab 40 € versandkostenfrei.</p>
      <h2 id="widerruf">§ 4 Widerrufsbelehrung</h2>
      <h3>Widerrufsrecht</h3>
      <p>Sie haben das Recht, binnen vierzehn Tagen ohne Angabe von Gründen diesen Vertrag zu widerrufen. Die
        Widerrufsfrist beträgt 14 Tage ab dem Tag, an dem Sie oder ein von Ihnen benannter Dritter die Waren in
        Besitz genommen haben.</p>
      <p>Um Ihr Widerrufsrecht auszuüben, müssen Sie uns (Nebelhorn Röstwerk GmbH, Röstergasse 7, 6020 Innsbruck,
        kontakt (at) nebelhorn-roesterei.example) mittels einer eindeutigen Erklärung über Ihren Entschluss, diesen
        Vertrag zu widerrufen, informieren. Sie können dafür auch unser <Link to="/ruecksendung/">Rücksendeformular</Link> verwenden.</p>
      <h3>Folgen des Widerrufs</h3>
      <p>Wenn Sie diesen Vertrag widerrufen, zahlen wir Ihnen alle Zahlungen einschließlich der Lieferkosten
        unverzüglich und spätestens binnen vierzehn Tagen zurück.</p>
      <h3>Ausschluss</h3>
      <p>Das Widerrufsrecht besteht nicht bei versiegelten Waren, die aus Gründen des Gesundheitsschutzes oder der
        Hygiene nicht zur Rückgabe geeignet sind, wenn ihre Versiegelung nach der Lieferung entfernt wurde.</p>
    </>
  )
}
