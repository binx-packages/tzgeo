package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

/*
The packed map: squares of 32,768 units (1.6 degrees), each cut in four,
again and again, until it has few enough sides of borders. A square is one
entry of ENTRY characters:

	0  one set of zones everywhere: its number
	1  cut in four: where the four entries start, in entries; south-west,
	   south-east, north-west, north-east
	2  borders come through: where they are described, in characters

which kind it is comes in the lowest two bits.

A description starts with the set at the square's centre, then how many
lines follow. A line: the sets on its left and right, how many points, and
the points, the first from the square's south-west corner and each other
from the one before.

Each character holds six bits: its code's lowest six. A number is five
bits a character, the lowest first; 32 says that more follow. One that can
be negative is doubled, and less one if it was: 0, -1, 1, -2 are 0, 1, 2, 3.
*/
const (
	topSize   = 1 << 15
	entryLen  = 5
	columns   = (width + topSize - 1) / topSize
	rows      = (height + topSize - 1) / topSize
	fine      = 16 // places are looked up in sixteenths of a unit
	kindPlain = 0
	kindCut   = 1
	kindLines = 2
)

// One side of a simplified border.
type segment struct {
	a, b        point
	border      int32
	left, right int
}

type packer struct {
	w        *world
	bs       *borders
	most     int
	entries  []int
	lines    strings.Builder
	disagree int
}

func (bs *borders) segments() []segment {
	var out []segment
	for i := range bs.list {
		b := &bs.list[i]
		for k := 0; k+1 < len(b.line); k++ {
			out = append(out, segment{b.line[k], b.line[k+1], int32(i), b.left, b.right})
		}
	}

	// Lines that ended up on one another count as one, from what is on the
	// left of them all to what is on the right.
	type ends struct{ a, b point }
	same := map[ends][]int{}
	for i, s := range out {
		if less(s.a, s.b) < 0 {
			same[ends{s.a, s.b}] = append(same[ends{s.a, s.b}], i)
		} else {
			same[ends{s.b, s.a}] = append(same[ends{s.b, s.a}], i)
		}
	}
	gone := make([]bool, len(out))
	for e, all := range same {
		if len(all) < 2 {
			continue
		}
		var lefts, rights []int
		for _, i := range all {
			gone[i] = true
			if out[i].a == e.a {
				lefts, rights = append(lefts, out[i].left), append(rights, out[i].right)
			} else {
				lefts, rights = append(lefts, out[i].right), append(rights, out[i].left)
			}
		}
		for k := 0; k < len(lefts); k++ {
			if at := slices.Index(rights, lefts[k]); at >= 0 {
				lefts, rights = slices.Delete(lefts, k, k+1), slices.Delete(rights, at, at+1)
				k--
			}
		}
		if len(lefts) == 1 {
			out[all[0]] = segment{e.a, e.b, int32(-1 - all[0]), lefts[0], rights[0]}
			gone[all[0]] = false
		}
	}
	var kept []segment
	for i, s := range out {
		if !gone[i] {
			kept = append(kept, s)
		}
	}
	return kept
}

func char(v int) byte {
	c := byte(v&63) + 64
	switch c {
	case '{', '}', 127:
		c -= 64
	}
	return c
}

func (p *packer) number(v int) {
	for v > 31 {
		p.lines.WriteByte(char(v&31 | 32))
		v >>= 5
	}
	p.lines.WriteByte(char(v))
}

func (p *packer) signed(v int32) {
	if v < 0 {
		p.number(int(-2*v - 1))
	} else {
		p.number(int(2 * v))
	}
}

func pack(w *world, bs *borders, most int) *packer {
	p := &packer{w: w, bs: bs, most: most, entries: make([]int, columns*rows)}
	top := make([][]segment, columns*rows)
	for _, s := range bs.segments() {
		for x := min(s.a.x, s.b.x) / topSize; x <= min(max(s.a.x, s.b.x)/topSize, columns-1); x++ {
			for y := min(s.a.y, s.b.y) / topSize; y <= min(max(s.a.y, s.b.y)/topSize, rows-1); y++ {
				if inBox(s.a, s.b, x*topSize, y*topSize, topSize) {
					top[y*columns+x] = append(top[y*columns+x], s)
				}
			}
		}
	}
	for i, all := range top {
		p.square(i, all, int32(i%columns)*topSize, int32(i/columns)*topSize, topSize)
	}
	return p
}

func (p *packer) square(at int, all []segment, x, y, size int32) {
	if len(all) == 0 {
		p.entries[at] = p.plain(x, y, size)<<2 | kindPlain
		return
	}
	if len(all) > p.most && size > 16 {
		four := len(p.entries)
		p.entries[at] = four<<2 | kindCut
		p.entries = append(p.entries, 0, 0, 0, 0)
		half := size / 2
		for i := range 4 {
			cx, cy := x+int32(i&1)*half, y+int32(i>>1)*half
			var in []segment
			for _, s := range all {
				if inBox(s.a, s.b, cx, cy, half) {
					in = append(in, s)
				}
			}
			p.square(four+i, in, cx, cy, half)
		}
		return
	}

	p.entries[at] = p.lines.Len()<<2 | kindLines
	p.number(p.center(all, x, y, size))
	var lines [][]segment
	for i, s := range all {
		if i > 0 && all[i-1].border == s.border && all[i-1].b == s.a {
			lines[len(lines)-1] = append(lines[len(lines)-1], s)
		} else {
			lines = append(lines, []segment{s})
		}
	}
	p.number(len(lines))
	for _, l := range lines {
		p.number(l[0].left)
		p.number(l[0].right)
		p.number(len(l) + 1)
		p.signed(l[0].a.x - x)
		p.signed(l[0].a.y - y)
		for _, s := range l {
			p.signed(s.b.x - s.a.x)
			p.signed(s.b.y - s.a.y)
		}
	}
}

// The set of a square without borders: that of a place in it which isn't
// in an islet left out.
func (p *packer) plain(x, y, size int32) int {
	votes := map[int]int{}
	for i := range int32(9) {
		cx := float64(x) + float64(size)*float64(2*(i%3)+1)/6
		cy := float64(y) + float64(size)*float64(2*(i/3)+1)/6
		if cx >= width || cy >= height {
			continue
		}
		wx, wy := (cx/unitsPerDegree-180)*perDegree, (cy/unitsPerDegree-90)*perDegree
		set := p.bs.set(p.w.at(wx, wy, -1))
		if p.w.distance(wx, wy, 200) >= 200 {
			return set
		}
		votes[set]++
	}
	best := 0
	for set, n := range votes {
		if n > votes[best] || n == votes[best] && set < best {
			best = set
		}
	}
	return best
}

// The place in a square that lookups start from: its centre, a little off,
// so that it isn't on the lines people draw, and never past the map's
// edge, where borders end. In sixteenths of a unit.
func start(x, y, size int32) (int, int) {
	return min((int(x)+int(size)/2)*fine+5, width*fine-3), min((int(y)+int(size)/2)*fine+3, height*fine-5)
}

// The set at the start: seen from each border in the square, over the
// first one in between. All must agree.
func (p *packer) center(all []segment, x, y, size int32) int {
	cx, cy := start(x, y, size)
	votes := map[int]int{}
	for _, s := range all {
		// The middle of the part inside the square.
		from, to := 0.0, 1.0
		clip := func(a, b, low, high float64) {
			if d := b - a; d != 0 {
				t0, t1 := (low-a)/d, (high-a)/d
				from, to = max(from, min(t0, t1)), min(to, max(t0, t1))
			}
		}
		clip(float64(s.a.x), float64(s.b.x), float64(x), float64(x+size))
		clip(float64(s.a.y), float64(s.b.y), float64(y), float64(y+size))
		if from >= to {
			continue
		}
		t := (from + to) / 2
		mx := (float64(s.a.x) + t*float64(s.b.x-s.a.x)) * fine
		my := (float64(s.a.y) + t*float64(s.b.y-s.a.y)) * fine
		if set, ok := first(all, float64(cx), float64(cy), mx+(mx-float64(cx))*1e-6, my+(my-float64(cy))*1e-6); ok {
			votes[set]++
		}
	}
	best := -1
	for set, n := range votes {
		if best < 0 || n > votes[best] || n == votes[best] && set < best {
			best = set
		}
	}
	if len(votes) > 1 {
		p.disagree++
	}
	if best < 0 {
		// They only touch its corners.
		return p.plain(x, y, size)
	}
	return best
}

// The set on this side of the first line between a place and another.
func first(all []segment, px, py, tx, ty float64) (int, bool) {
	dx, dy := tx-px, ty-py
	best, found, set := 2.0, false, 0
	for _, s := range all {
		ax, ay := float64(s.a.x)*fine-px, float64(s.a.y)*fine-py
		bx, by := float64(s.b.x)*fine-px, float64(s.b.y)*fine-py
		if (dx*ay-dy*ax >= 0) == (dx*by-dy*bx >= 0) {
			continue
		}
		num, den := ax*(by-ay)-ay*(bx-ax), dx*(by-ay)-dy*(bx-ax)
		if t := num / den; t >= 0 && t <= 1 && t < best {
			best, found, set = t, true, s.right
			if num > 0 {
				set = s.left
			}
		}
	}
	return set, found
}

// The files the package holds, as BinX.
func (p *packer) source(version string) string {
	entries := make([]byte, 0, len(p.entries)*entryLen)
	for _, e := range p.entries {
		for range entryLen {
			entries = append(entries, char(e))
			e >>= 6
		}
		if e != 0 {
			panic("an entry doesn't fit")
		}
	}

	// The names, land before sea, then alphabetically; a set's own names
	// keep that order.
	order := make([]int, len(p.w.names))
	for i := range order {
		order[i] = i
	}
	sea := func(i int) int {
		if strings.HasPrefix(p.w.names[i], "Etc/") {
			return 1
		}
		return 0
	}
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Or(sea(a)-sea(b), strings.Compare(p.w.names[a], p.w.names[b]))
	})
	place := make([]int, len(order))
	var names strings.Builder
	for n, i := range order {
		place[i] = n
		if len(p.w.names[i]) > 31 {
			panic("a name is too long")
		}
		fmt.Fprintf(&names, "%-31s%c", p.w.names[i], char(len(p.w.names[i])))
	}

	// Each set in eight characters: how many zones, then up to three.
	var sets strings.Builder
	for _, s := range p.bs.sets {
		zones := make([]int, 0, 3)
		for _, z := range s {
			zones = append(zones, place[z])
		}
		slices.Sort(zones)
		if len(zones) > 3 {
			panic("more than three zones at a place")
		}
		sets.WriteByte(char(len(zones)))
		for i := range 3 {
			v := 0
			if i < len(zones) {
				v = zones[i]
			}
			sets.WriteByte(char(v))
			sets.WriteByte(char(v >> 6))
		}
		sets.WriteByte(char(0))
	}

	text := func(s string) string { return "\"" + strings.ReplaceAll(s, "\\", "\\\\") + "\"" }
	var out strings.Builder
	fmt.Fprintf(&out, `/*
  The time zones' borders, packed by tools/ (which says how) from
  timezone-boundary-builder %[1]s, https://github.com/evansiroky/timezone-boundary-builder

  Contains information from OpenStreetMap, made available under the Open
  Database License (ODbL), https://opendatacommons.org/licenses/odbl/1-0/.
  (c) OpenStreetMap contributors, https://www.openstreetmap.org/copyright

  Don't edit: run the tool again.
*/

// The release of the borders.
let VERSION = %[2]s

// How many zones there are.
let ZONES = %[3]d

// Their names, 32 characters each, the last one for the name's length:
// those on land, then those at sea.
let NAMES = %[4]s

// The sets of zones a place can be in, 8 characters each.
let SETS = %[5]s

// The squares, 5 characters each.
let SQUARES = %[6]s

// The borders in them.
let LINES = %[7]s
`, version, text(version), len(order), text(names.String()), text(sets.String()), text(string(entries)), text(p.lines.String()))
	return out.String()
}
