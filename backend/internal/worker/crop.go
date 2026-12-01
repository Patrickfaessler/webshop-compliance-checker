package worker

import (
	"bytes"
	"image"
	"image/jpeg"

	"compliancechecker/internal/crawler"
)

// minCropSide: elements smaller than this (CSS px) are icons or tracking pixels; no picture is sent.
const minCropSide = 16

// cropAll cuts each placed element out of the capture's screenshot and scales it to at most maxSide px.
func cropAll(c crawler.Capture, selectors []string, maxSide int) map[string][]byte {
	out := map[string][]byte{}
	src, err := jpeg.Decode(bytes.NewReader(c.Image))
	if err != nil || c.Width <= 0 {
		return out
	}
	scale := float64(src.Bounds().Dx()) / float64(c.Width) // device pixels per CSS px
	for i, p := range c.Placements {
		if i >= len(selectors) || p.Position != crawler.PosElement || p.Box == nil ||
			p.Box.Width < minCropSide || p.Box.Height < minCropSide {
			continue
		}
		r := image.Rect(int(p.Box.X*scale), int(p.Box.Y*scale), int((p.Box.X+p.Box.Width)*scale), int((p.Box.Y+p.Box.Height)*scale)).
			Intersect(src.Bounds())
		if r.Empty() {
			continue
		}
		var buf bytes.Buffer
		if jpeg.Encode(&buf, shrink(src, r, maxSide), &jpeg.Options{Quality: 80}) == nil {
			out[selectors[i]] = buf.Bytes()
		}
	}
	return out
}

// shrink copies the rectangle r of src, scaled down (nearest neighbour) so the long side is at most maxSide.
func shrink(src image.Image, r image.Rectangle, maxSide int) image.Image {
	w, h := r.Dx(), r.Dy()
	f := 1.0
	if long := max(w, h); long > maxSide {
		f = float64(maxSide) / float64(long)
	}
	dw, dh := max(1, int(float64(w)*f)), max(1, int(float64(h)*f))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			dst.Set(x, y, src.At(r.Min.X+int(float64(x)/f), r.Min.Y+int(float64(y)/f)))
		}
	}
	return dst
}
