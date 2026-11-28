import { useJson } from '../data.js'
import Loading from '../components/Loading.jsx'
import Title from '../components/Title.jsx'

// All provider data comes from data/legal.json after a delay; the e-mail is written "(at)" against spam bots.
export default function Impressum() {
  const d = useJson('legal.json')
  return (
    <>
      <Title>Impressum</Title>
      <h1>Impressum</h1>
      {!d ? <Loading what="Impressum" /> : (
        <>
          <p>Informationen gemäß § 5 ECG und § 25 MedienG (fiktive Angaben).</p>
          <h2>Anbieter</h2>
          <p>{d.company}<br />{d.owner}<br />{d.street}<br />{d.city}, {d.country}</p>
          <h2>Kontakt</h2>
          <p>E-Mail: {d.emailUser} (at) {d.emailDomain}<br />Telefon: {d.phone}</p>
          <h2>Unternehmensdaten</h2>
          <p>UID-Nummer: {d.vat}<br />Firmenbuch: {d.register}<br />Aufsichtsbehörde: {d.authority}</p>
          <h2>Streitbeilegung</h2>
          <p>Wir sind nicht bereit und nicht verpflichtet, an Streitbeilegungsverfahren vor einer Verbraucherschlichtungsstelle teilzunehmen.</p>
        </>
      )}
    </>
  )
}
