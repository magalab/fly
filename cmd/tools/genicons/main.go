package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// Generates Fly's complete icon set with supersampled anti-aliasing:
// - fly-1024.png (macOS squircle app icon, 1024x1024)
// - fly-fullbleed-1024.png (full-bleed square for iOS/Android adaptive icons)
// - fly-32.png (32x32 legibility verification & desktop small icon)
// - tray-template.png (32x32 macOS monochrome template)
// - tray-template@2x.png (44x44 macOS Retina menu bar template)
// - tray-color.png (32x32 Windows/Linux color tray icon)
func main() {
	outDir := filepath.Join("resources", "icons")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}

	writePNG(filepath.Join(outDir, "fly-1024.png"), renderAppIcon(1024, true, 4))
	writePNG(filepath.Join(outDir, "fly-fullbleed-1024.png"), renderAppIcon(1024, false, 4))
	writePNG(filepath.Join(outDir, "fly-32.png"), renderAppIcon(32, true, 8))

	writePNG(filepath.Join(outDir, "tray-template.png"), renderTrayIcon(
		32,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 0, G: 0, B: 0, A: 210},
	))
	writePNG(filepath.Join(outDir, "tray-template@2x.png"), renderTrayIcon(
		44,
		color.NRGBA{R: 0, G: 0, B: 0, A: 255},
		color.NRGBA{R: 0, G: 0, B: 0, A: 210},
	))
	writePNG(filepath.Join(outDir, "tray-color.png"), renderTrayIcon(
		32,
		color.NRGBA{R: 14, G: 165, B: 233, A: 255},
		color.NRGBA{R: 56, G: 189, B: 248, A: 225},
	))
}

func writePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		panic(err)
	}
	_ = f.Close()
	b := img.Bounds()
	fmt.Printf("generated %s (%dx%d)\n", path, b.Dx(), b.Dy())
}

type vec2 struct{ x, y float64 }

// renderAppIcon renders Fly's blue-gradient app icon with a crisp geometric
// taking-off airplane silhouette pointing upper-right and a tapering flight trail.
func renderAppIcon(size int, squircle bool, ss int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	// Apple macOS HIG spec: 824x824 squircle centered in 1024x1024 canvas
	// (100px transparent margin on each side -> 0.09765625 .. 0.90234375).
	const (
		sqLo = 100.0 / 1024.0
		sqHi = 924.0 / 1024.0
	)

	// Scale inner airplane & trail cleanly into the squircle body.
	mapCoord := func(p vec2) vec2 {
		if !squircle {
			return p
		}
		return vec2{
			x: lerp(sqLo, sqHi, p.x),
			y: lerp(sqLo, sqHi, p.y),
		}
	}

	nose := mapCoord(vec2{0.785, 0.215})
	leftTip := mapCoord(vec2{0.275, 0.455})
	notch := mapCoord(vec2{0.485, 0.560})
	bottomTip := mapCoord(vec2{0.605, 0.755})
	innerFold := mapCoord(vec2{0.555, 0.545})

	// Curved flight trail sweeping from lower-left toward the plane's tail
	t0 := mapCoord(vec2{0.185, 0.790})
	t1 := mapCoord(vec2{0.315, 0.725})
	t2 := mapCoord(vec2{0.440, 0.610})

	scale := 1.0
	if squircle {
		scale = sqHi - sqLo
	}

	// Shadow offset
	shadowOff := vec2{0.0, 0.024 * scale}

	// Gradient stops: bottom-left royal blue (#1D4ED8) -> mid azure (#0284C7) -> top-right sky (#38BDF8)
	c0 := [3]float64{29, 78, 216}
	c1 := [3]float64{2, 132, 199}
	c2 := [3]float64{56, 189, 248}

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(px) + (float64(sx)+0.5)/float64(ss)) / float64(size)
					v := (float64(py) + (float64(sy)+0.5)/float64(ss)) / float64(size)

					if squircle && !inSquircle(u, v, sqLo, sqHi, 5.0) {
						// Subtle Apple HIG outer drop shadow beneath the 824x824 squircle
						sdOut := squircleOutsideDist(u, v-0.012, sqLo, sqHi, 5.0)
						if sdOut < 0.032 {
							a := math.Pow(1.0-sdOut/0.032, 2.2) * 0.24
							aSum += a
						}
						continue
					}

					// Normalize u,v within the squircle body for consistent gradient & glow
					nu, nv := u, v
					if squircle {
						nu = (u - sqLo) / (sqHi - sqLo)
						nv = (v - sqLo) / (sqHi - sqLo)
					}

					// Diagonal blue gradient (0 at bottom-left -> 1 at top-right)
					gT := clamp01((nu + (1.0 - nv)) * 0.5)
					br, bg, bb := grad3(c0, c1, c2, gT)

					// Subtle top-right atmospheric glow
					glowDist := math.Hypot(nu-0.82, nv-0.18)
					glow := math.Exp(-glowDist*glowDist*5.5) * 0.16
					br = lerp(br, 255, glow)
					bg = lerp(bg, 255, glow)
					bb = lerp(bb, 255, glow)

					// Subtle inner rim highlight at top edge
					if squircle && nv < 0.05 {
						rim := (0.05 - nv) / 0.05 * 0.12
						br = lerp(br, 255, rim)
						bg = lerp(bg, 255, rim)
						bb = lerp(bb, 255, rim)
					}

					pt := vec2{u, v}

					// Soft drop shadow beneath airplane
					sd := distToPlane(vec2{u - shadowOff.x, v - shadowOff.y}, nose, leftTip, notch, bottomTip)
					if sd < 0.045*scale {
						sh := (1.0 - sd/(0.045*scale))
						sh = sh * sh * 0.24
						br = lerp(br, 10, sh)
						bg = lerp(bg, 32, sh)
						bb = lerp(bb, 92, sh)
					}

					// Tapering curved flight trail
					td, tParam := distAndParamQuadBezier(pt, t0, t1, t2)
					trailR := lerp(0.004*scale, 0.021*scale, tParam)
					if td <= trailR {
						tAlpha := lerp(0.08, 0.88, math.Pow(tParam, 0.85))
						edge := clamp01((trailR - td) / (0.004 * scale))
						a := tAlpha * edge
						br = lerp(br, 255, a)
						bg = lerp(bg, 255, a)
						bb = lerp(bb, 255, a)
					}

					// Crisp white geometric airplane silhouette
					inUpper := pointInTri(pt, nose, leftTip, notch)
					inLower := pointInTri(pt, nose, notch, bottomTip)
					if inUpper || inLower {
						pr, pg, pb := 255.0, 255.0, 255.0
						// Subtle light-blue shaded facet on lower-inner wing for depth
						if pointInTri(pt, nose, notch, innerFold) {
							pr, pg, pb = 219.0, 234.0, 254.0
						} else if inLower {
							pr, pg, pb = 244.0, 249.0, 255.0
						}
						br, bg, bb = pr, pg, pb
					}

					rSum += br
					gSum += bg
					bSum += bb
					aSum += 1.0
				}
			}

			samples := float64(ss * ss)
			a := aSum / samples
			if a <= 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(rSum / aSum)),
				G: uint8(math.Round(gSum / aSum)),
				B: uint8(math.Round(bSum / aSum)),
				A: uint8(math.Round(a * 255.0)),
			})
		}
	}
	return img
}

func renderTrayIcon(size int, ink, trail color.NRGBA) *image.NRGBA {
	const ss = 8
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	nose := vec2{0.87, 0.13}
	leftTip := vec2{0.17, 0.44}
	notch := vec2{0.44, 0.57}
	bottomTip := vec2{0.61, 0.85}

	p0 := vec2{0.13, 0.86}
	p1 := vec2{0.26, 0.78}
	p2 := vec2{0.37, 0.66}

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(px) + (float64(sx)+0.5)/float64(ss)) / float64(size)
					v := (float64(py) + (float64(sy)+0.5)/float64(ss)) / float64(size)
					pt := vec2{u, v}

					if pointInTri(pt, nose, leftTip, notch) || pointInTri(pt, nose, notch, bottomTip) {
						a := float64(ink.A) / 255.0
						rSum += float64(ink.R) * a
						gSum += float64(ink.G) * a
						bSum += float64(ink.B) * a
						aSum += a
						continue
					}

					d, tParam := distAndParamQuadBezier(pt, p0, p1, p2)
					if d <= lerp(0.022, 0.036, tParam) {
						a := float64(trail.A) / 255.0
						rSum += float64(trail.R) * a
						gSum += float64(trail.G) * a
						bSum += float64(trail.B) * a
						aSum += a
					}
				}
			}

			samples := float64(ss * ss)
			a := aSum / samples
			if a <= 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(rSum / aSum)),
				G: uint8(math.Round(gSum / aSum)),
				B: uint8(math.Round(bSum / aSum)),
				A: uint8(math.Round(a * 255.0)),
			})
		}
	}
	return img
}

func inSquircle(u, v, lo, hi, n float64) bool {
	mid := (lo + hi) * 0.5
	half := (hi - lo) * 0.5
	x := math.Abs((u - mid) / half)
	y := math.Abs((v - mid) / half)
	if x > 1 || y > 1 {
		return false
	}
	return math.Pow(x, n)+math.Pow(y, n) <= 1.0
}

func squircleOutsideDist(u, v, lo, hi, n float64) float64 {
	mid := (lo + hi) * 0.5
	half := (hi - lo) * 0.5
	x := math.Abs((u - mid) / half)
	y := math.Abs((v - mid) / half)
	val := math.Pow(math.Pow(x, n)+math.Pow(y, n), 1.0/n)
	if val <= 1.0 {
		return 0
	}
	return (val - 1.0) * half
}

func distToPlane(p, nose, leftTip, notch, bottomTip vec2) float64 {
	if pointInTri(p, nose, leftTip, notch) || pointInTri(p, nose, notch, bottomTip) {
		return 0
	}
	d := distToSegment(p, nose, leftTip)
	d = math.Min(d, distToSegment(p, leftTip, notch))
	d = math.Min(d, distToSegment(p, notch, bottomTip))
	d = math.Min(d, distToSegment(p, bottomTip, nose))
	return d
}

func distToSegment(p, a, b vec2) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	l2 := dx*dx + dy*dy
	if l2 == 0 {
		return math.Hypot(p.x-a.x, p.y-a.y)
	}
	t := clamp01(((p.x-a.x)*dx + (p.y-a.y)*dy) / l2)
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

func pointInTri(p, a, b, c vec2) bool {
	d1 := sign(p, a, b)
	d2 := sign(p, b, c)
	d3 := sign(p, c, a)
	hasNeg := (d1 < 0) || (d2 < 0) || (d3 < 0)
	hasPos := (d1 > 0) || (d2 > 0) || (d3 > 0)
	return !(hasNeg && hasPos)
}

func sign(p1, p2, p3 vec2) float64 {
	return (p1.x-p3.x)*(p2.y-p3.y) - (p2.x-p3.x)*(p1.y-p3.y)
}

func distAndParamQuadBezier(p, p0, p1, p2 vec2) (float64, float64) {
	const steps = 64
	minD := math.MaxFloat64
	bestT := 0.0
	prev := p0
	for i := 1; i <= steps; i++ {
		t1 := float64(i) / float64(steps)
		t0 := float64(i-1) / float64(steps)
		mt := 1 - t1
		curr := vec2{
			x: mt*mt*p0.x + 2*mt*t1*p1.x + t1*t1*p2.x,
			y: mt*mt*p0.y + 2*mt*t1*p1.y + t1*t1*p2.y,
		}
		dx, dy := curr.x-prev.x, curr.y-prev.y
		l2 := dx*dx + dy*dy
		var frac float64
		if l2 > 0 {
			frac = clamp01(((p.x-prev.x)*dx + (p.y-prev.y)*dy) / l2)
		}
		d := math.Hypot(p.x-(prev.x+frac*dx), p.y-(prev.y+frac*dy))
		if d < minD {
			minD = d
			bestT = t0 + frac*(t1-t0)
		}
		prev = curr
	}
	return minD, bestT
}

func grad3(c0, c1, c2 [3]float64, t float64) (float64, float64, float64) {
	if t <= 0.55 {
		u := t / 0.55
		return lerp(c0[0], c1[0], u), lerp(c0[1], c1[1], u), lerp(c0[2], c1[2], u)
	}
	u := (t - 0.55) / 0.45
	return lerp(c1[0], c2[0], u), lerp(c1[1], c2[1], u), lerp(c1[2], c2[2], u)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
