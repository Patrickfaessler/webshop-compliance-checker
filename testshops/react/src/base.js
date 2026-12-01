// The built bundle lives in <shop>/assets/, so the shop root is one level above this module.
// That makes the same build work under /roesterei/ (local, GitHub Pages) and / (roesterei.<domain>).
export const basePath = import.meta.env.DEV ? '/' : new URL(/* @vite-ignore */ '../', import.meta.url).pathname
export const basename = basePath.replace(/\/$/, '') || '/'
export const asset = (p) => basePath + p.replace(/^\//, '')
