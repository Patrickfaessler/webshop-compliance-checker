package crawler

import (
	"bytes"
	"context"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"compliancechecker/internal/rules"
)

// Spec: FX-1c — previews are data, only whitelisted kinds/properties become script.
func TestPreviewScript(t *testing.T) {
	if _, ok := previewScript([]Target{{Selector: "#a"}}); ok {
		t.Error("no preview → no script")
	}
	if _, ok := previewScript([]Target{{Selector: "#a", Preview: &rules.FixPreview{Kind: "style", Prop: "behavior", Value: "x"}}}); ok {
		t.Error("unknown CSS property must be ignored")
	}
	s, ok := previewScript([]Target{{Selector: "#a", Preview: &rules.FixPreview{Kind: "label", Value: `"); alert(1); ("`}}})
	if !ok || !strings.Contains(s, `\"); alert(1); (\"`) {
		t.Errorf("label value must be JSON data: %s", s)
	}
}

// Spec: FX-1c — the capture takes a second screenshot with the previews applied; the label moves the field down.
func TestCaptureAfterPreview(t *testing.T) {
	s := openOrSkip(t, &Crawler{Validate: allowLoopback})
	page := `<!DOCTYPE html><html lang="de"><body style="margin:0;background:#fff">
<p id="p" style="color:#bbbbbb;font-size:40px;margin:0;display:inline-block;font-weight:900">Preis 9,90 €</p>
<input id="mail" type="email" style="display:block">
</body></html>`
	targets := []Target{
		{Selector: "#p", Snippet: `<p id="p">`, Preview: &rules.FixPreview{Kind: "style", Prop: "color", Value: "#000000"}},
		{Selector: "#mail", Snippet: `<input id="mail">`, Preview: &rules.FixPreview{Kind: "label", Value: "E-Mail-Adresse"}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := s.CaptureHTML(ctx, page, targets, 20*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.AfterImage) == 0 || len(c.AfterPlacements) != 2 {
		t.Fatalf("after: %d bytes, %d placements", len(c.AfterImage), len(c.AfterPlacements))
	}
	if b, a := c.Placements[1].Box, c.AfterPlacements[1].Box; b == nil || a == nil || a.Y <= b.Y {
		t.Errorf("label preview should push the field down: before %+v after %+v", b, a)
	}
	// the text got darker: average brightness inside the paragraph box drops
	before, after := brightness(t, c.Image, c.Placements[0].Box), brightness(t, c.AfterImage, c.AfterPlacements[0].Box)
	if after >= before-5 {
		t.Errorf("colour preview not visible: brightness before %.1f, after %.1f", before, after)
	}
}

func brightness(t *testing.T, jpg []byte, b *Box) float64 {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil || b == nil {
		t.Fatalf("decode: %v, box %v", err, b)
	}
	sum, n := 0.0, 0
	for y := int(b.Y); y < int(b.Y+b.Height); y++ {
		for x := int(b.X); x < int(b.X+b.Width) && x < img.Bounds().Dx(); x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += float64(r+g+bl) / 3 / 257
			n++
		}
	}
	return sum / float64(n)
}
