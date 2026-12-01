import { useEffect } from 'react'

export default function Title({ children }) {
  useEffect(() => { document.title = `${children} – Kaffeerösterei Nebelhorn (fiktiv)` }, [children])
  return null
}
