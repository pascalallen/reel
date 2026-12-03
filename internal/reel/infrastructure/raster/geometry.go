package raster

import (
	"math"

	"github.com/pascalallen/reel/internal/reel/domain/picture"
)

const (
	arrowHeadLength = 18.0
	arrowHeadWidth  = 14.0
	arcStep         = math.Pi / 48
)

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec       { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y} }
func (a vec) scale(k float64) vec { return vec{a.x * k, a.y * k} }
func (a vec) length() float64     { return math.Hypot(a.x, a.y) }
func (a vec) cross(b vec) float64 { return a.x*b.y - a.y*b.x }
func (a vec) dot(b vec) float64   { return a.x*b.x + a.y*b.y }

func (a vec) unit() vec {
	l := a.length()
	if l == 0 {
		return vec{}
	}
	return vec{a.x / l, a.y / l}
}

func polyline(points []picture.Point) []vec {
	out := make([]vec, 0, len(points))
	for _, p := range points {
		v := vec{p.X, p.Y}
		if n := len(out); n > 0 && out[n-1] == v {
			continue
		}
		out = append(out, v)
	}
	return out
}

func rounded(points []vec, radius float64) []vec {
	if radius <= 0 || len(points) < 3 {
		return points
	}
	out := make([]vec, 0, len(points)+8)
	out = append(out, points[0])
	for i := 1; i < len(points)-1; i++ {
		prev, corner, next := points[i-1], points[i], points[i+1]
		in := corner.sub(prev)
		outgoing := next.sub(corner)
		d0, d1 := in.unit(), outgoing.unit()
		turn := math.Atan2(d0.cross(d1), d0.dot(d1))
		angle := math.Abs(turn)
		if angle < 1e-6 || angle > math.Pi-1e-6 {
			out = append(out, corner)
			continue
		}
		tangent := radius * math.Tan(angle/2)
		limit := math.Min(in.length(), outgoing.length()) / 2
		r := radius
		if tangent > limit {
			tangent = limit
			r = tangent / math.Tan(angle/2)
		}
		start := corner.sub(d0.scale(tangent))
		side := 1.0
		if turn < 0 {
			side = -1
		}
		centre := start.add(vec{-d0.y, d0.x}.scale(side * r))
		from := math.Atan2(start.y-centre.y, start.x-centre.x)
		steps := int(math.Ceil(angle / arcStep))
		if steps < 4 {
			steps = 4
		}
		for s := 0; s <= steps; s++ {
			a := from + turn*float64(s)/float64(steps)
			out = append(out, vec{centre.x + r*math.Cos(a), centre.y + r*math.Sin(a)})
		}
	}
	out = append(out, points[len(points)-1])
	return out
}

func pathLength(points []vec) float64 {
	total := 0.0
	for i := 1; i < len(points); i++ {
		total += points[i].sub(points[i-1]).length()
	}
	return total
}

func truncate(points []vec, length float64) []vec {
	out := []vec{points[0]}
	remaining := length
	for i := 1; i < len(points); i++ {
		seg := points[i].sub(points[i-1])
		l := seg.length()
		if l >= remaining {
			if remaining > 0 {
				out = append(out, points[i-1].add(seg.scale(remaining/l)))
			}
			return out
		}
		out = append(out, points[i])
		remaining -= l
	}
	return out
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func arrowHead(drawn []vec) ([]vec, [3]vec) {
	length := pathLength(drawn)
	headLength := math.Min(arrowHeadLength, length)
	body := truncate(drawn, length-headLength)
	tip := drawn[len(drawn)-1]
	base := body[len(body)-1]
	direction := tip.sub(base).unit()
	half := arrowHeadWidth / 2 * headLength / arrowHeadLength
	normal := vec{-direction.y, direction.x}.scale(half)
	return body, [3]vec{tip, base.add(normal), base.sub(normal)}
}
