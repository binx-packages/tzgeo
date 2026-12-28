package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

// Coordinates of the source, in ten-millionths of a degree: x is the
// longitude, y the latitude.
const perDegree = 10_000_000

type point struct{ x, y int32 }

// A side of some zones' outlines, from the lower (x, then y) of its ends
// to the higher. A zone in `left` has its inside on the left of a to b.
type side struct {
	a, b        point
	left, right []int16
}

type world struct {
	names []string
	sides []side

	// The sides crossing each band of latitude, by place in `sides`.
	bands [][]int32
}

const bandsPerDegree = 50

func band(y float64) int {
	return min(max(int((y/perDegree+90)*bandsPerDegree), 0), 180*bandsPerDegree-1)
}

func less(a, b point) int {
	if a.x != b.x {
		return int(a.x) - int(b.x)
	}
	return int(a.y) - int(b.y)
}

// One zone's side; `forward` when its inside is on the left of a to b.
type directed struct {
	a, b    point
	zone    int16
	forward bool
}

// Where a zone's corner lies along another's straight side (the borders at
// sea, cut where they meet the land's), the two outlines have no sides in
// common, and rounding leaves slivers up to ten centimetres wide between them.
// Cutting the straight side at such corners makes them match.
func splitAtCorners(all []directed) []directed {
	type ends struct{ a, b point }
	count := map[ends]int{}
	for _, d := range all {
		if d.forward {
			count[ends{d.a, d.b}]++
		} else {
			count[ends{d.a, d.b}] += 1 << 16
		}
	}
	matched := func(d directed) bool { return count[ends{d.a, d.b}] == 1<<16+1 }

	var corners []point
	for _, d := range all {
		if !matched(d) {
			corners = append(corners, d.a, d.b)
		}
	}
	slices.SortFunc(corners, less)
	corners = slices.Compact(corners)

	const near = 12.0
	var out []directed
	for _, d := range all {
		if matched(d) {
			out = append(out, d)
			continue
		}
		from, _ := slices.BinarySearchFunc(corners, point{d.a.x - near, math.MinInt32}, less)
		var cuts []point
		for _, c := range corners[from:] {
			if c.x > d.b.x+near {
				break
			}
			if c.y < min(d.a.y, d.b.y)-near || c.y > max(d.a.y, d.b.y)+near || c == d.a || c == d.b {
				continue
			}
			if segmentDistance(float64(c.x), float64(c.y), d.a, d.b, 1) <= near {
				cuts = append(cuts, c)
			}
		}

		// In order along the side.
		dx, dy := int64(d.b.x)-int64(d.a.x), int64(d.b.y)-int64(d.a.y)
		slices.SortFunc(cuts, func(p, q point) int {
			return sign(int64(p.x)*dx + int64(p.y)*dy - int64(q.x)*dx - int64(q.y)*dy)
		})
		pts := append(append([]point{d.a}, cuts...), d.b)
		for i := 0; i+1 < len(pts); i++ {
			switch c := less(pts[i], pts[i+1]); {
			case c < 0:
				out = append(out, directed{pts[i], pts[i+1], d.zone, d.forward})
			case c > 0:
				out = append(out, directed{pts[i+1], pts[i], d.zone, !d.forward})
			}
		}
	}
	return out
}

// Reads the GeoJSON of timezone-boundary-builder: every side of every
// zone once, with the zones on both of its sides.
func readWorld(path string) (*world, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var doc struct {
		Features []struct {
			Properties struct{ Tzid string }
			Geometry   struct {
				Type        string
				Coordinates json.RawMessage
			}
		}
	}
	if err := json.NewDecoder(f).Decode(&doc); err != nil {
		return nil, err
	}

	w := &world{}
	var all []directed
	slices.SortFunc(doc.Features, func(a, b struct {
		Properties struct{ Tzid string }
		Geometry   struct {
			Type        string
			Coordinates json.RawMessage
		}
	}) int {
		return strings.Compare(a.Properties.Tzid, b.Properties.Tzid)
	})
	for zone, ft := range doc.Features {
		w.names = append(w.names, ft.Properties.Tzid)
		var polygons [][][][2]float64
		switch ft.Geometry.Type {
		case "Polygon":
			var one [][][2]float64
			err = json.Unmarshal(ft.Geometry.Coordinates, &one)
			polygons = append(polygons, one)
		case "MultiPolygon":
			err = json.Unmarshal(ft.Geometry.Coordinates, &polygons)
		default:
			err = fmt.Errorf("%s: unknown geometry %s", ft.Properties.Tzid, ft.Geometry.Type)
		}
		if err != nil {
			return nil, err
		}

		for _, polygon := range polygons {
			for n, ring := range polygon {
				pts := make([]point, len(ring))
				for i, c := range ring {
					pts[i] = point{int32(math.Round(c[0] * perDegree)), int32(math.Round(c[1] * perDegree))}
				}
				// Outlines should have their inside on the left, and holes
				// on the right; turn the others around.
				var area float64
				for i := 0; i+1 < len(pts); i++ {
					area += float64(pts[i].x)*float64(pts[i+1].y) - float64(pts[i+1].x)*float64(pts[i].y)
				}
				if (area > 0) != (n == 0) {
					slices.Reverse(pts)
				}
				for i := 0; i+1 < len(pts); i++ {
					switch c := less(pts[i], pts[i+1]); {
					case c < 0:
						all = append(all, directed{pts[i], pts[i+1], int16(zone), true})
					case c > 0:
						all = append(all, directed{pts[i+1], pts[i], int16(zone), false})
					}
				}
			}
		}
	}

	all = splitAtCorners(all)
	slices.SortFunc(all, func(p, q directed) int {
		if c := less(p.a, q.a); c != 0 {
			return c
		}
		if c := less(p.b, q.b); c != 0 {
			return c
		}
		return int(p.zone) - int(q.zone)
	})
	for i := 0; i < len(all); {
		s := side{a: all[i].a, b: all[i].b}
		for ; i < len(all) && all[i].a == s.a && all[i].b == s.b; i++ {
			if all[i].forward {
				s.left = append(s.left, all[i].zone)
			} else {
				s.right = append(s.right, all[i].zone)
			}
		}
		w.sides = append(w.sides, s)
	}

	w.bands = make([][]int32, 180*bandsPerDegree)
	for i, s := range w.sides {
		for b := band(float64(min(s.a.y, s.b.y))); b <= band(float64(max(s.a.y, s.b.y))); b++ {
			w.bands[b] = append(w.bands[b], int32(i))
		}
	}
	return w, nil
}

// The zones at a place, by counting the sides between it and the right
// edge of the map; `skip` is a side not to count, or -1.
func (w *world) at(x, y float64, skip int) []int16 {
	odd := map[int16]bool{}
	for _, i := range w.bands[band(y)] {
		s := &w.sides[i]
		ay, by := float64(s.a.y), float64(s.b.y)
		if int(i) == skip || (ay <= y) == (by <= y) {
			continue
		}
		if float64(s.a.x)+(y-ay)/(by-ay)*float64(s.b.x-s.a.x) <= x {
			continue
		}
		for _, z := range s.left {
			odd[z] = !odd[z]
		}
		for _, z := range s.right {
			odd[z] = !odd[z]
		}
	}
	return sorted(odd)
}

func sorted(set map[int16]bool) []int16 {
	var out []int16
	for z, in := range set {
		if in {
			out = append(out, z)
		}
	}
	slices.Sort(out)
	return out
}

// Metres from a place to the nearest side, or `most` when none is nearer.
func (w *world) distance(x, y, most float64) float64 {
	const metres = 111_195.0 / perDegree
	reach := most / metres
	cos := math.Cos(y / perDegree * math.Pi / 180)
	best := most
	last := -1
	for b := band(y - reach); b <= band(y+reach); b++ {
		for _, i := range w.bands[b] {
			s := &w.sides[i]
			if s.onFrame() || int(i) == last {
				continue
			}
			last = int(i)
			if d := segmentDistance(x, y, s.a, s.b, cos) * metres; d < best {
				best = d
			}
		}
	}
	return best
}

// From x, y to the segment, in units of latitude; `cos` shrinks the x.
func segmentDistance(x, y float64, a, b point, cos float64) float64 {
	ax, ay := (float64(a.x)-x)*cos, float64(a.y)-y
	dx, dy := (float64(b.x)-float64(a.x))*cos, float64(b.y)-float64(a.y)
	t := 0.0
	if n := dx*dx + dy*dy; n > 0 {
		t = min(max(-(ax*dx+ay*dy)/n, 0), 1)
	}
	return math.Hypot(ax+t*dx, ay+t*dy)
}

// The map's own edge: the poles and the 180th meridian.
func (s *side) onFrame() bool {
	return s.a.x == s.b.x && (s.a.x == 180*perDegree || s.a.x == -180*perDegree) ||
		s.a.y == s.b.y && (s.a.y == 90*perDegree || s.a.y == -90*perDegree)
}
