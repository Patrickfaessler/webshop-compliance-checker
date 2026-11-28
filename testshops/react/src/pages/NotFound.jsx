import { Link } from 'react-router-dom'
import Title from '../components/Title.jsx'

// Soft 404: the server answers 200 for known route folders only; this covers bad slugs inside them.
export default function NotFound() {
  return (
    <>
      <Title>Nicht gefunden</Title>
      <h1>Seite nicht gefunden</h1>
      <p><Link to="/">Zur Startseite</Link></p>
    </>
  )
}
