package crawler

import (
	"context"
	"sync"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Settle limits (spec C-1a). A page counts as settled when no request is in flight, the DOM has not changed
// for settleQuiet and no loading indicator is visible; never before settleMin (cookie banners often appear
// on a timer), never after settleMax.
const (
	settleMin   = 700 * time.Millisecond
	settleMax   = 2 * time.Second
	settleQuiet = 500 * time.Millisecond
	settlePoll  = 100 * time.Millisecond
)

// inflight counts the page's open network requests from CDP events. Its observe method runs inside the
// tab's listener, so it only updates counters.
type inflight struct {
	mu   sync.Mutex
	open map[network.RequestID]bool
	last time.Time // last time a request started or ended
}

func newInflight() *inflight { return &inflight{open: map[network.RequestID]bool{}, last: time.Now()} }

func (f *inflight) observe(ev any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch e := ev.(type) {
	case *network.EventRequestWillBeSent:
		f.open[e.RequestID] = true
	case *network.EventLoadingFinished:
		delete(f.open, e.RequestID)
	case *network.EventLoadingFailed:
		delete(f.open, e.RequestID)
	default:
		return
	}
	f.last = time.Now()
}

// idleFor reports how long no request has been open (0 while one is).
func (f *inflight) idleFor() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.open) > 0 {
		return 0
	}
	return time.Since(f.last)
}

// settleScript installs a MutationObserver once and reports the time since the last DOM change and
// whether a loading indicator is visible: [aria-busy="true"], or role=status/progressbar or a
// .loading/.spinner/.skeleton element whose text says it is loading (de/en), or any visible text that is only a
// loading phrase (W5). Spec: C-1a.
const settleScript = `(() => {
  if (!window.__wccSettle) {
    window.__wccSettle = { last: performance.now() };
    new MutationObserver(() => { window.__wccSettle.last = performance.now(); })
      .observe(document.documentElement, { subtree: true, childList: true, attributes: true, characterData: true });
  }
  const visible = (el) => !!(el.offsetWidth || el.offsetHeight || el.getClientRects().length);
  const word = /(wird geladen|werden geladen|lädt|laden\s*(…|\.\.\.)|bitte warten|loading|please wait)/i;
  let busy = Array.from(document.querySelectorAll('[aria-busy="true"]')).some(visible);
  if (!busy) {
    busy = Array.from(document.querySelectorAll('[role="status"],[role="progressbar"],.loading,.spinner,.skeleton'))
      .some((el) => visible(el) && (el.getAttribute('role') === 'progressbar' || word.test(el.textContent || '')));
  }
  if (!busy && document.body) {
    // W5: a visible placeholder whose whole text is a loading phrase ("Wird geladen …"), e.g. a product template
    // waiting for its data
    const only = /^(wird geladen|lädt|laden|bitte warten|loading|please wait)\s*(…|\.\.\.|\.)?$/i;
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let t = tw.nextNode(), i = 0; t && i < 5000 && !busy; t = tw.nextNode(), i++) {
      const s = t.data.trim();
      if (s.length > 0 && s.length < 25 && only.test(s) && t.parentElement && visible(t.parentElement) &&
          !t.parentElement.closest('script,style,noscript,template')) busy = true;
    }
  }
  return { quietMs: performance.now() - window.__wccSettle.last, busy };
})()`

type settleState struct {
	QuietMs float64 `json:"quietMs"`
	Busy    bool    `json:"busy"`
}

// waitSettled waits after the load event until the page is settled (C-1a). Reaching settleMax is not an
// error: the page is read as it is then.
func waitSettled(ctx context.Context, net *inflight) error {
	start := time.Now()
	// install the observer right away, so DOM changes during the first settleMin count too
	// C-1b: a document replaced by script meanwhile only means "not settled yet"; the script installs again on it
	if _, err := chromedp.Run(ctx, chromedp.Evaluate[settleState](settleScript)); err != nil && !replaced(err) {
		return err
	}
	for {
		if err := chromedp.Do(ctx, chromedp.Sleep(settlePoll)); err != nil {
			return err
		}
		elapsed := time.Since(start)
		if elapsed >= settleMax {
			return nil
		}
		if elapsed < settleMin {
			continue
		}
		st, err := chromedp.Run(ctx, chromedp.Evaluate[settleState](settleScript))
		if replaced(err) {
			continue
		}
		if err != nil {
			return err
		}
		quiet := time.Duration(st.QuietMs * float64(time.Millisecond))
		if !st.Busy && quiet >= settleQuiet && net.idleFor() >= settleQuiet {
			return nil
		}
	}
}
