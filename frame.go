package main

import "math"

// The window has rounder corners than Windows gives. It is cut by a region,
// whose edge is always jagged, and a second window right behind it draws
// the smooth edge, the thin border and the shadow.

// FrameColors are the colours of the window, 0xRRGGBB.
type FrameColors struct{ Ground, Border uint32 }

// edgeDistance is how far the middle of a pixel is from a rounded rectangle
// that starts at 0,0: below zero inside, above zero outside.
func edgeDistance(x, y, w, h, r int) float64 {
	fx, fy, fr := float64(x)+0.5, float64(y)+0.5, float64(r)
	dx := math.Max(fr-fx, fx-(float64(w)-fr))
	dy := math.Max(fr-fy, fy-(float64(h)-fr))
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - fr
}

// PaintFrame draws the frame of a w by h window into px, a picture with m
// more pixels at each side, four bytes a pixel: blue, green, red and alpha,
// already multiplied by it.
func PaintFrame(px []byte, w, h, r, m int, c FrameColors) {
	tw, th := w+2*m, h+2*m
	put := func(i int, rgb uint32, a float64) {
		px[i] = byte(float64(rgb&0xff)*a + 0.5)
		px[i+1] = byte(float64(rgb>>8&0xff)*a + 0.5)
		px[i+2] = byte(float64(rgb>>16&0xff)*a + 0.5)
		px[i+3] = byte(255*a + 0.5)
	}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			i := (y*tw + x) * 4
			if y >= m+r && y < th-m-r && x >= m+2 && x < tw-m-2 || y >= m+2 && y < th-m-2 && x >= m+r && x < tw-m-r {
				put(i, c.Ground, 1) // plainly inside
				continue
			}
			d := edgeDistance(x-m, y-m, w, h, r)
			// the border is the pixel just outside the window
			body := math.Min(math.Max(1.5-d, 0), 1)
			shade := 0.0
			if t := 1 - (d-1)/float64(m-1); t > 0 {
				shade = math.Min(t*t, 1) * 0.38
			}
			if body == 0 {
				put(i, 0, shade)
				continue
			}
			inner := math.Min(math.Max(0.5-d, 0), 1)
			a := body + shade*(1-body)
			for k := 0; k < 3; k++ {
				g, b := float64(c.Ground>>(8*k)&0xff), float64(c.Border>>(8*k)&0xff)
				px[i+k] = byte((g*inner+b*(1-inner))*body + 0.5)
			}
			px[i+3] = byte(255*a + 0.5)
		}
	}
}

// FrameGrip tells which way the window is resized from a point of the
// frame around it, in the numbers of Windows (1 left, 2 right, 3 top and
// so on), 0 for none. The point is in the picture of PaintFrame.
func FrameGrip(x, y, w, h, r, m int) int {
	left, right, top, bottom := x < m+r, x >= m+w-r, y < m+r, y >= m+h-r
	switch {
	case top && left:
		return 4
	case top && right:
		return 5
	case bottom && left:
		return 7
	case bottom && right:
		return 8
	case x < m:
		return 1
	case x >= m+w:
		return 2
	case y < m:
		return 3
	case y >= m+h:
		return 6
	}
	return 0
}

// FitRect moves a window back onto the work area of its screen and makes it
// smaller when it is larger than that. The order is left, top, right, bottom.
func FitRect(x, y, w, h int32, area [4]int32) (int32, int32, int32, int32) {
	w, h = min(w, area[2]-area[0]), min(h, area[3]-area[1])
	x = max(area[0], min(x, area[2]-w))
	y = max(area[1], min(y, area[3]-h))
	return x, y, w, h
}
