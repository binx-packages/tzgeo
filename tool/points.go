package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strings"
)

// Writes places and what the full borders say of them, one a line:
// latitude, longitude, metres to the nearest border (999 for more), and
// the zones there. Half of the places are anywhere on Earth, half within
// a kilometre of a border on land.
func points(w *world, n int, seed uint64, out io.Writer) error {
	r := rand.New(rand.NewPCG(seed, 18))
	var land []int
	for i, s := range w.sides {
		if s.onFrame() {
			continue
		}
		on := func(zones []int16) bool {
			return len(zones) > 0 && !strings.HasPrefix(w.names[zones[0]], "Etc/")
		}
		if on(s.left) && on(s.right) {
			land = append(land, i)
		}
	}

	buf := bufio.NewWriter(out)
	for i := range n {
		var x, y float64
		if i%2 == 0 {
			x = r.Float64()*360 - 180
			y = math.Asin(r.Float64()*2-1) * 180 / math.Pi
		} else {
			s := w.sides[land[r.IntN(len(land))]]
			t, turn, far := r.Float64(), r.Float64()*2*math.Pi, r.Float64()*0.009
			y = (float64(s.a.y)+t*float64(s.b.y-s.a.y))/perDegree + far*math.Sin(turn)
			x = (float64(s.a.x)+t*float64(s.b.x-s.a.x))/perDegree + far*math.Cos(turn)/math.Cos(y*math.Pi/180)
		}

		// As written, so that both readers look up the same place.
		x, y = math.Round(x*1e6)/1e6, math.Round(y*1e6)/1e6
		if math.Abs(x) > 180 || math.Abs(y) > 90 {
			continue
		}
		var names []string
		for _, z := range w.at(x*perDegree, y*perDegree, -1) {
			names = append(names, w.names[z])
		}
		d := w.distance(x*perDegree, y*perDegree, 999)
		fmt.Fprintf(buf, "%.6f %.6f %.0f %s\n", y, x, d, strings.Join(names, ","))
	}
	return buf.Flush()
}
