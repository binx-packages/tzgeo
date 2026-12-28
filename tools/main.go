/*
Packs the borders of the world's time zones into ../tables/borders.bx, and makes
places to check the result with.

	go run . pack combined-with-oceans.json 2026f > ../tables/borders.bx
	go run . points combined-with-oceans.json 1000000 1 > places.txt

The first file is what timezones-with-oceans.geojson.zip holds, from
https://github.com/evansiroky/timezone-boundary-builder/releases. The last
number of `points` chooses the places: the same one, the same places.
*/
package main

import (
	"fmt"
	"os"
	"strconv"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tool:", err)
		os.Exit(1)
	}
}

// How far the packed borders may be from the full ones, in metres; the
// rounding to units adds up to 4.
const within = 45

// The most sides in a square before it's cut in four.
const mostSides = 32

func run(args []string) error {
	pack := len(args) == 3 && args[0] == "pack"
	if !pack && (len(args) != 4 || args[0] != "points") {
		return fmt.Errorf("usage: tool pack GEOJSON VERSION, or tool points GEOJSON COUNT SEED")
	}
	w, err := readWorld(args[1])
	if err != nil {
		return err
	}
	if pack {
		return packed(w, args[2])
	}

	n, err := strconv.Atoi(args[2])
	if err != nil {
		return err
	}
	seed, err := strconv.ParseUint(args[3], 10, 64)
	if err != nil {
		return err
	}
	return points(w, n, seed, os.Stdout)
}

func packed(w *world, version string) error {
	bs := w.borders()
	fmt.Fprintf(os.Stderr, "%d zones, %d sides, %d borders\n", len(w.names), len(w.sides), len(bs.list))
	left := bs.simplify(within)
	points := 0
	for _, b := range bs.list {
		points += len(b.line)
	}
	fmt.Fprintf(os.Stderr, "%d points after simplifying; %d borders still touch\n", points, left)

	p := pack(w, bs, mostSides)
	fmt.Fprintf(os.Stderr, "%d squares, %d characters of borders, %d squares unsure\n", len(p.entries), p.lines.Len(), p.disagree)
	_, err := fmt.Print(p.source(version))
	return err
}
