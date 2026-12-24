// The same lookups as tzgeo_bench.bx, with Go's tzf:
//
//	go test -bench .
package bench

import (
	"testing"

	"github.com/ringsaturn/tzf"
)

func run(b *testing.B, place func(i int) (y, x float64)) {
	f, err := tzf.NewDefaultFinder()
	if err != nil {
		b.Fatal(err)
	}
	found := 0
	for b.Loop() {
		for i := range 10_000 {
			y, x := place(i)
			found += len(f.GetTimezoneName(x, y))
		}
	}
}

func BenchmarkAnywhere(b *testing.B) {
	run(b, func(i int) (float64, float64) {
		return float64(i*7919%18_000)/100 - 90, float64(i*104_729%36_000)/100 - 180
	})
}

func BenchmarkAroundMontreal(b *testing.B) {
	run(b, func(i int) (float64, float64) {
		return 44.5 + float64(i*7919%2000)/1000, -75 + float64(i*104_729%3000)/1000
	})
}

func BenchmarkLoad(b *testing.B) {
	for b.Loop() {
		if _, err := tzf.NewDefaultFinder(); err != nil {
			b.Fatal(err)
		}
	}
}
