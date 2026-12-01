import { useState } from 'react'
import { Link } from 'react-router-dom'
import Title from '../components/Title.jsx'

const STEPS = ['Adresse', 'Versand', 'Zahlung', 'Prüfen']

// Multi-step checkout held in React state on one URL. Nothing is ever sent anywhere.
export default function Checkout() {
  const [step, setStep] = useState(0)
  const [form, setForm] = useState({ vorname: '', nachname: '', strasse: '', plz: '', ort: '', email: '', versand: 'post', zahlung: 'rechnung' })
  const [done, setDone] = useState(false)
  const f = (k) => ({ value: form[k], onChange: (e) => setForm({ ...form, [k]: e.target.value }) })
  const next = (e) => { e.preventDefault(); setStep((s) => Math.min(s + 1, STEPS.length - 1)) }

  if (done) {
    return (
      <>
        <Title>Kasse</Title>
        <h1>Danke!</h1>
        <p>Das ist ein fiktiver Testshop: Es wurde nichts bestellt und nichts gespeichert. <Link to="/">Zur Startseite</Link></p>
      </>
    )
  }

  return (
    <>
      <Title>Kasse</Title>
      <h1>Kasse</h1>
      <ol className="steps" aria-label="Schritte">
        {STEPS.map((s, i) => <li key={s} aria-current={i === step ? 'step' : undefined}>{i + 1}. {s}</li>)}
      </ol>
      <form onSubmit={step === 3 ? (e) => { e.preventDefault(); setDone(true) } : next} className="checkout">
        {step === 0 && (
          <fieldset>
            <legend>Lieferadresse</legend>
            <label htmlFor="vorname">Vorname</label><input id="vorname" autoComplete="given-name" required {...f('vorname')} />
            <label htmlFor="nachname">Nachname</label><input id="nachname" autoComplete="family-name" required {...f('nachname')} />
            <label htmlFor="strasse">Straße und Hausnummer</label><input id="strasse" autoComplete="street-address" required {...f('strasse')} />
            <label htmlFor="plz">PLZ</label><input id="plz" autoComplete="postal-code" inputMode="numeric" required {...f('plz')} />
            <label htmlFor="ort">Ort</label><input id="ort" autoComplete="address-level2" required {...f('ort')} />
            <label htmlFor="email">E-Mail</label><input id="email" type="email" autoComplete="email" required {...f('email')} />
          </fieldset>
        )}
        {step === 1 && (
          <fieldset>
            <legend>Versandart</legend>
            <label><input type="radio" name="versand" value="post" checked={form.versand === 'post'} onChange={f('versand').onChange} /> Post (4,90 €)</label>
            <label><input type="radio" name="versand" value="express" checked={form.versand === 'express'} onChange={f('versand').onChange} /> Express (9,90 €)</label>
          </fieldset>
        )}
        {step === 2 && (
          <fieldset>
            <legend>Zahlungsart</legend>
            <label><input type="radio" name="zahlung" value="rechnung" checked={form.zahlung === 'rechnung'} onChange={f('zahlung').onChange} /> Rechnung</label>
            <label><input type="radio" name="zahlung" value="vorkasse" checked={form.zahlung === 'vorkasse'} onChange={f('zahlung').onChange} /> Vorkasse</label>
          </fieldset>
        )}
        {step === 3 && (
          <section aria-labelledby="pruefen">
            <h2 id="pruefen">Bestellung prüfen</h2>
            <p>{form.vorname} {form.nachname}, {form.strasse}, {form.plz} {form.ort}</p>
            <p>Versand: {form.versand}, Zahlung: {form.zahlung}</p>
            <p>Es gelten unsere <Link to="/agb/">AGB</Link>.</p>
          </section>
        )}
        <p className="checkout-buttons">
          {step > 0 && <button type="button" className="secondary" onClick={() => setStep(step - 1)}>Zurück</button>}
          {/* R6 planted: the final button says "Kauf abschließen", not "zahlungspflichtig bestellen" */}
          <button type="submit" className="primary">{step === 3 ? 'Kauf abschließen' : 'Weiter'}</button>
        </p>
      </form>
    </>
  )
}
