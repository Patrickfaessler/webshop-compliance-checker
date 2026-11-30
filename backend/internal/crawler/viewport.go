package crawler

// Viewport of every tab that crawls, runs axe-core or the keyboard probe (C-9): the same size as the report
// screenshots (RP-1), so a finding and its screenshot describe the same layout. Headless Chromium's default
// (about 800×600) shows most shops' tablet layout.
const (
	ViewportWidth  = 1280
	ViewportHeight = 900
)
