import { createContext, useContext, useEffect, useState } from 'react'

const CartContext = createContext(null)
const KEY = 'nebelhorn-cart'

export function CartProvider({ children }) {
  const [items, setItems] = useState(() => {
    try { return JSON.parse(localStorage.getItem(KEY)) ?? {} } catch { return {} }
  })
  useEffect(() => { localStorage.setItem(KEY, JSON.stringify(items)) }, [items])
  const add = (slug, qty = 1) => setItems((it) => ({ ...it, [slug]: (it[slug] ?? 0) + qty }))
  const set = (slug, qty) => setItems((it) => {
    const next = { ...it }
    if (qty > 0) next[slug] = qty
    else delete next[slug]
    return next
  })
  const count = Object.values(items).reduce((a, b) => a + b, 0)
  return <CartContext.Provider value={{ items, add, set, count, clear: () => setItems({}) }}>{children}</CartContext.Provider>
}

export const useCart = () => useContext(CartContext)
