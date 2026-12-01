import { useState } from 'react'
import Title from '../components/Title.jsx'

// R7 planted: a withdrawal function exists, but it is labelled as a "return" and its button only says "Absenden".
// The form never sends anything (fictional shop, and the crawler must never submit forms).
export default function Ruecksendung() {
  const [sent, setSent] = useState(false)
  return (
    <>
      <Title>Rücksendung</Title>
      <h1>Rücksendung anmelden</h1>
      {sent ? <p role="status">Danke. In diesem fiktiven Testshop wurde nichts gesendet.</p> : (
        <form className="checkout" onSubmit={(e) => { e.preventDefault(); setSent(true) }}>
          <label htmlFor="bestellnr">Bestellnummer</label>
          <input id="bestellnr" required />
          <label htmlFor="r-email">E-Mail-Adresse</label>
          <input id="r-email" type="email" required />
          <label htmlFor="grund">Grund (optional)</label>
          <select id="grund" defaultValue="">
            <option value="">Bitte wählen</option>
            <option>Gefällt mir nicht</option>
            <option>Falscher Artikel</option>
            <option>Beschädigt</option>
          </select>
          <p><button type="submit" className="primary">Absenden</button></p>
        </form>
      )}
    </>
  )
}
