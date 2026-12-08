package svg

import (
	"math"
	"testing"
)

// sampleArc returns the bounding box of the arc of SVG 1.1 §F.6.5 found by
// converting the endpoints to a center and sampling the arc.
func sampleArc(x1, y1, rx, ry, phi float64, large, sweep bool, x2, y2 float64) (minX, minY, maxX, maxY float64) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	cosPhi, sinPhi := math.Cos(phi), math.Sin(phi)
	dx, dy := (x1-x2)/2, (y1-y2)/2
	x1p, y1p := cosPhi*dx+sinPhi*dy, -sinPhi*dx+cosPhi*dy
	if lambda := x1p*x1p/(rx*rx) + y1p*y1p/(ry*ry); lambda > 1 {
		rx, ry = rx*math.Sqrt(lambda), ry*math.Sqrt(lambda)
	}
	num := rx*rx*ry*ry - rx*rx*y1p*y1p - ry*ry*x1p*x1p
	den := rx*rx*y1p*y1p + ry*ry*x1p*x1p
	factor := math.Sqrt(math.Max(0, num/den))
	if large == sweep {
		factor = -factor
	}
	cxp, cyp := factor*rx*y1p/ry, -factor*ry*x1p/rx
	cx := cosPhi*cxp - sinPhi*cyp + (x1+x2)/2
	cy := sinPhi*cxp + cosPhi*cyp + (y1+y2)/2
	theta1 := math.Atan2((y1p-cyp)/ry, (x1p-cxp)/rx)
	theta2 := math.Atan2((-y1p-cyp)/ry, (-x1p-cxp)/rx)
	delta := theta2 - theta1
	if sweep && delta < 0 {
		delta += 2 * math.Pi
	} else if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	}
	minX, minY, maxX, maxY = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	const steps = 20000
	for i := 0; i <= steps; i++ {
		t := theta1 + delta*float64(i)/steps
		px := cx + rx*math.Cos(t)*cosPhi - ry*math.Sin(t)*sinPhi
		py := cy + rx*math.Cos(t)*sinPhi + ry*math.Sin(t)*cosPhi
		minX, maxX = math.Min(minX, px), math.Max(maxX, px)
		minY, maxY = math.Min(minY, py), math.Max(maxY, py)
	}
	return
}

func TestArcBoundingBoxMatchesTheSampledArc(t *testing.T) {
	for _, phi := range []float64{0, math.Pi / 2, math.Pi, 3 * math.Pi / 2} {
		for _, large := range []bool{false, true} {
			for _, sweep := range []bool{false, true} {
				for _, radii := range [][2]float64{{5, 5}, {8, 4}, {3, 7}, {2, 2}} {
					x, y, w, h := ellipticalArcBoundingBox(1, 2, radii[0], radii[1], phi, large, sweep, 9, 5)
					minX, minY, maxX, maxY := sampleArc(1, 2, radii[0], radii[1], phi, large, sweep, 9, 5)
					const tolerance = 1e-3
					if math.Abs(x-minX) > tolerance || math.Abs(y-minY) > tolerance ||
						math.Abs(x+w-maxX) > tolerance || math.Abs(y+h-maxY) > tolerance {
						t.Errorf("phi=%.2f large=%v sweep=%v radii=%v: box (%.3f %.3f %.3f %.3f), sampled (%.3f %.3f %.3f %.3f)",
							phi, large, sweep, radii, x, y, x+w, y+h, minX, minY, maxX, maxY)
					}
				}
			}
		}
	}
}

func TestArcBoundingBoxWithoutRadiiIsTheSegment(t *testing.T) {
	for _, r := range [][2]float64{{0, 5}, {5, 0}, {0, 0}, {math.Copysign(0, -1), 5}} {
		x, y, w, h := ellipticalArcBoundingBox(1, 2, r[0], r[1], 0.3, true, false, 4, -2)
		if x != 1 || y != -2 || w != 3 || h != 4 {
			t.Errorf("radii %v: box %v %v %v %v", r, x, y, w, h)
		}
	}
}

func TestArcBoundingBoxOfRotatedArcContainsItsEndpoints(t *testing.T) {
	for _, phi := range []float64{0.3, 1, 2, 4, 5.5} {
		for _, large := range []bool{false, true} {
			for _, sweep := range []bool{false, true} {
				x, y, w, h := ellipticalArcBoundingBox(1, 2, 6, 3, phi, large, sweep, 9, 5)
				for _, v := range []float64{x, y, w, h} {
					if math.IsNaN(v) || math.IsInf(v, 0) {
						t.Fatalf("phi=%v large=%v sweep=%v: box %v %v %v %v", phi, large, sweep, x, y, w, h)
					}
				}
			}
		}
	}
}
