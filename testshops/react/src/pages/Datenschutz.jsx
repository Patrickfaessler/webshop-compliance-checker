import Title from '../components/Title.jsx'

// Lazy-loaded chunk (see App.jsx). Complete on purpose: R2 should pass once the crawler waits for it.
export default function Datenschutz() {
  return (
    <>
      <Title>Datenschutz</Title>
      <h1>Datenschutzerklärung</h1>
      <h2>1. Verantwortlicher</h2>
      <p>Verantwortlich für die Datenverarbeitung ist die Nebelhorn Röstwerk GmbH, Röstergasse 7, 6020 Innsbruck,
        E-Mail: datenschutz (at) nebelhorn-roesterei.example (fiktiv).</p>
      <h2>2. Zwecke und Rechtsgrundlage der Verarbeitung</h2>
      <p>Wir verarbeiten Ihre Bestelldaten zur Abwicklung des Kaufvertrags (Art. 6 Abs. 1 lit. b DSGVO) und zur
        Erfüllung gesetzlicher Aufbewahrungspflichten (Art. 6 Abs. 1 lit. c DSGVO). Statistik- und Marketing-Cookies
        setzen wir auf Grundlage Ihrer Einwilligung (Art. 6 Abs. 1 lit. a DSGVO).</p>
      <h2>3. Empfänger</h2>
      <p>Zur Zustellung geben wir Name und Adresse an den Versanddienstleister weiter. Unser Hosting-Anbieter ist als
        Auftragsverarbeiter vertraglich gebunden. Eine Weitergabe an Dritte zu Werbezwecken erfolgt nur mit Einwilligung.</p>
      <h2>4. Speicherdauer</h2>
      <p>Bestelldaten speichern wir sieben Jahre (steuerrechtliche Aufbewahrungspflicht), danach erfolgt die Löschung.
        Cookies werden spätestens nach 13 Monaten gelöscht.</p>
      <h2>5. Ihre Rechte</h2>
      <p>Sie haben das Recht auf Auskunft, Berichtigung, Löschung, Einschränkung der Verarbeitung,
        Datenübertragbarkeit und Widerspruch. Eine Einwilligung können Sie jederzeit widerrufen.</p>
      <h2>6. Beschwerderecht bei der Aufsichtsbehörde</h2>
      <p>Sie können sich bei der Aufsichtsbehörde beschweren, in Österreich bei der Datenschutzbehörde,
        Barichgasse 40–42, 1030 Wien.</p>
      <h2>7. Cookies und Analyse</h2>
      <p>Wir verwenden ein Statistik-Werkzeug und Marketing-Pixel. Einstellungen können Sie im Cookie-Hinweis ändern.</p>
    </>
  )
}
