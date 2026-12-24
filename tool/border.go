package main

import (
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
)

// The packed map's unit: 20,000 to a degree, 5.6 metres of latitude. The
// borders at sea, every 7.5 degrees, fall on it exactly.
const unitsPerDegree = 20_000

const width, height = 360 * unitsPerDegree, 180 * unitsPerDegree

// A line between two places where borders meet, or a closed one: the same
// zones all along on its left, and on its right.
type border struct {
	full        []point
	left, right int

	// Simplified by `within` metres, in units from the south-west corner.
	within float64
	line   []point
}

type borders struct {
	list []border

	// The sets of zones that places can be in; borders and cells name
	// them by number.
	sets [][]int16
}

func (bs *borders) set(zones []int16) int {
	for i, s := range bs.sets {
		if slices.Equal(s, zones) {
			return i
		}
	}
	bs.sets = append(bs.sets, zones)
	return len(bs.sets) - 1
}

// Joins the sides into borders.
func (w *world) borders() *borders {
	at := map[point][]int32{}
	for i := range w.sides {
		s := &w.sides[i]
		at[s.a] = append(at[s.a], int32(i))
		at[s.b] = append(at[s.b], int32(i))
	}

	// The zones on the left and right of side i, seen from `from`.
	seen := func(i int32, from point) (l, r []int16) {
		s := &w.sides[i]
		if s.a == from {
			return s.left, s.right
		}
		return s.right, s.left
	}
	other := func(i int32, p point) point {
		if w.sides[i].a == p {
			return w.sides[i].b
		}
		return w.sides[i].a
	}
	// Whether a border goes on through p, from side i to side j.
	through := func(p point) bool {
		s := at[p]
		if len(s) != 2 || w.sides[s[0]].onFrame() != w.sides[s[1]].onFrame() {
			return false
		}
		l0, r0 := seen(s[0], p)
		l1, r1 := seen(s[1], p)
		return slices.Equal(l0, r1) && slices.Equal(r0, l1)
	}

	bs := &borders{}
	used := make([]bool, len(w.sides))
	follow := func(i int32, from point) {
		pts := []point{from}
		var members []int32
		first := from
		for {
			used[i] = true
			members = append(members, i)
			from = other(i, from)
			pts = append(pts, from)
			if from == first || !through(from) {
				break
			}
			next := at[from][0]
			if next == i {
				next = at[from][1]
			}
			i = next
		}
		if w.sides[members[0]].onFrame() {
			return
		}

		// What is on both sides, zones that go on across it included:
		// counted from the middle of the side that rises the most (or
		// just above it, when it's level).
		best := 0
		rise := func(k int) int32 { return max(pts[k+1].y-pts[k].y, pts[k].y-pts[k+1].y) }
		for k := range members {
			if rise(k) > rise(best) {
				best = k
			}
		}
		s := &w.sides[members[best]]
		a, b := pts[best], pts[best+1]
		x, y := (float64(a.x)+float64(b.x))/2, (float64(a.y)+float64(b.y))/2
		if a.y == b.y {
			y += 0.25
		}
		here := w.at(x, y, int(members[best]))
		odd := map[int16]bool{}
		for _, z := range slices.Concat(here, s.left, s.right) {
			odd[z] = !odd[z]
		}
		there := sorted(odd)

		// Going north, `here` (the east) is on the right; going east,
		// `here` (the north) is on the left.
		one := border{full: pts, left: bs.set(there), right: bs.set(here)}
		if b.y < a.y || a.y == b.y && b.x > a.x {
			one.left, one.right = one.right, one.left
		}
		bs.list = append(bs.list, one)
	}

	corners := slices.SortedFunc(maps.Keys(at), less)
	for _, p := range corners {
		if !through(p) {
			for _, i := range at[p] {
				if !used[i] {
					follow(i, p)
				}
			}
		}
	}
	for i := range w.sides {
		if !used[i] {
			follow(int32(i), w.sides[i].a)
		}
	}

	bs.fillGaps()

	// Always in the same order, so that packing again gives the same file.
	slices.SortFunc(bs.list, func(a, b border) int {
		for i := range min(len(a.full), len(b.full)) {
			if c := less(a.full[i], b.full[i]); c != 0 {
				return c
			}
		}
		return len(a.full) - len(b.full)
	})
	bs.renumber()
	return bs
}

// Gives the places that no zone claims (slivers left by rounding) to one
// of their neighbours, so that every place has a zone.
func (bs *borders) fillGaps() {
	empty := bs.set(nil)
	near := map[point]int{}
	for {
		// A border of a gap, then all those that go on around it.
		start := slices.IndexFunc(bs.list, func(b border) bool { return (b.left == empty) != (b.right == empty) })
		if start < 0 {
			break
		}
		owner := bs.list[start].left + bs.list[start].right - empty
		clear(near)
		near[bs.list[start].full[0]] = 1
		for grown := true; grown; {
			grown = false
			for i := range bs.list {
				b := &bs.list[i]
				if b.left != empty && b.right != empty {
					continue
				}
				first, last := b.full[0], b.full[len(b.full)-1]
				if near[first]+near[last] == 0 {
					continue
				}
				near[first], near[last] = 1, 1
				if b.left == empty {
					b.left = owner
				}
				if b.right == empty {
					b.right = owner
				}
				grown = true
			}
		}
	}
	bs.list = slices.DeleteFunc(bs.list, func(b border) bool { return b.left == b.right })
}

// Numbers the sets by the order in which the sorted borders name them.
func (bs *borders) renumber() {
	old := bs.sets
	bs.sets = nil
	for i := range bs.list {
		b := &bs.list[i]
		b.left, b.right = bs.set(old[b.left]), bs.set(old[b.right])
	}
}

// Keeps the points a line needs to stay within some metres of the full
// one (Douglas and Peucker's way), on the packed map's units.
func (b *border) simplify() {
	keep := make([]bool, len(b.full))
	last := len(b.full) - 1
	keep[0], keep[last] = true, true
	type span struct{ from, to int }
	stack := []span{{0, last}}
	const metres = 111_195.0 / perDegree
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		far, at := b.within/metres, -1
		for i := s.from + 1; i < s.to; i++ {
			p := b.full[i]
			cos := math.Cos(float64(p.y) / perDegree * math.Pi / 180)
			if d := segmentDistance(float64(p.x), float64(p.y), b.full[s.from], b.full[s.to], cos); d > far {
				far, at = d, i
			}
		}
		if at >= 0 {
			keep[at] = true
			stack = append(stack, span{s.from, at}, span{at, s.to})
		}
	}

	b.line = nil
	for i, k := range keep {
		if !k {
			continue
		}
		p := onUnits(b.full[i])
		if n := len(b.line); n == 0 || b.line[n-1] != p {
			b.line = append(b.line, p)
		}
	}

	// An islet or a pond smaller than `within`, or too thin to see.
	closed := b.full[0] == b.full[last]
	if len(b.line) < 2 || closed && len(b.line) < 4 {
		b.line = nil
	}
}

func onUnits(p point) point {
	unit := func(v int32, from float64) int32 {
		return int32(math.Round((float64(v)/perDegree + from) * unitsPerDegree))
	}
	return point{unit(p.x, 180), unit(p.y, 90)}
}

// Simplifies all, then again with less freedom where lines would cross or
// lie on one another. Returns how many still touch at the finest.
func (bs *borders) simplify(within float64) int {
	for i := range bs.list {
		bs.list[i].within = within
		bs.list[i].simplify()
	}
	for {
		bad := bs.touching()
		again := 0
		for i := range bad {
			b := &bs.list[i]
			if b.within > 0.5 {
				b.within /= 2
				b.simplify()
				again++
			}
		}
		if again == 0 {
			return len(bad)
		}
		fmt.Fprintf(os.Stderr, "  %d borders touch, %d of them simplified less\n", len(bad), again)
	}
}

type ref struct{ border, at int32 }

// The borders that cross or lie on another one, or on themselves.
func (bs *borders) touching() map[int]bool {
	const tile = 1024
	tiles := map[point][]ref{}
	for i := range bs.list {
		l := bs.list[i].line
		for k := 0; k+1 < len(l); k++ {
			a, b := l[k], l[k+1]
			for x := min(a.x, b.x) / tile; x <= max(a.x, b.x)/tile; x++ {
				for y := min(a.y, b.y) / tile; y <= max(a.y, b.y)/tile; y++ {
					if inBox(a, b, x*tile, y*tile, tile) {
						tiles[point{x, y}] = append(tiles[point{x, y}], ref{int32(i), int32(k)})
					}
				}
			}
		}
	}

	bad := map[int]bool{}
	for _, t := range tiles {
		for i, p := range t {
			a, b := bs.list[p.border].line[p.at], bs.list[p.border].line[p.at+1]
			for _, q := range t[i+1:] {
				c, d := bs.list[q.border].line[q.at], bs.list[q.border].line[q.at+1]
				if touch(a, b, c, d) {
					bad[int(p.border)] = true
					bad[int(q.border)] = true
				}
			}
		}
	}
	return bad
}

func cross(o, a, b point) int64 {
	return int64(a.x-o.x)*int64(b.y-o.y) - int64(a.y-o.y)*int64(b.x-o.x)
}

func sign(v int64) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// Whether two segments share more than an end of both.
func touch(a, b, c, d point) bool {
	if max(a.x, b.x) < min(c.x, d.x) || max(c.x, d.x) < min(a.x, b.x) ||
		max(a.y, b.y) < min(c.y, d.y) || max(c.y, d.y) < min(a.y, b.y) {
		return false
	}
	c1, c2 := sign(cross(a, b, c)), sign(cross(a, b, d))
	c3, c4 := sign(cross(c, d, a)), sign(cross(c, d, b))
	if c1 == 0 && c2 == 0 {
		// On one line: more than a point in common?
		along := func(p point) int64 { return int64(p.x)*int64(b.x-a.x) + int64(p.y)*int64(b.y-a.y) }
		return max(min(along(a), along(b)), min(along(c), along(d))) < min(max(along(a), along(b)), max(along(c), along(d)))
	}
	if a == c || a == d || b == c || b == d {
		return false
	}
	return c1*c2 <= 0 && c3*c4 <= 0
}

// Whether a to b comes into the square, its edge included.
func inBox(a, b point, x, y, size int32) bool {
	if max(a.x, b.x) < x || min(a.x, b.x) > x+size || max(a.y, b.y) < y || min(a.y, b.y) > y+size {
		return false
	}
	first := sign(cross(a, b, point{x, y}))
	return first == 0 ||
		sign(cross(a, b, point{x + size, y})) != first ||
		sign(cross(a, b, point{x, y + size})) != first ||
		sign(cross(a, b, point{x + size, y + size})) != first
}
