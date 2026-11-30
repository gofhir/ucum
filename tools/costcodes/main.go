// Command costcodes times, through the public API, the codes of the table of
// plan 019 (docs/plans/019-exact-cost.md, 3b): valid codes whose exact cost grows
// with no bound. It uses only the exported API, so the same file runs on a copy
// of main to give the column before the plan.
//
// Each case gets a fresh service, so no cache is shared between repetitions;
// building the service is not timed. Five repetitions, median and range.
//
// Usage:
//
//	go run ./tools/costcodes
package main

import (
	"fmt"
	"math/big"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gofhir/ucum/v4"
)

// reps es el número de repeticiones de cada caso.
const reps = 5

type costCase struct {
	name string
	run  func(ucum.ExactService) error
}

func canonical(code string) costCase {
	return costCase{"CanonicalRat(1, " + code + ")", func(s ucum.ExactService) error {
		_, err := s.CanonicalRat(big.NewRat(1, 1), code)
		return err
	}}
}

func main() {
	tick := strings.Repeat("'1000.", 4) + "'1000"
	ym := strings.TrimSuffix(strings.Repeat("Ym1000.", 146), ".")
	cases := []costCase{
		canonical("'1000"),
		canonical(tick),
		canonical("'1000/'1000.'1000"),
		canonical("Gb1000"),
		{"Convert(1, W.'1000.rad-1000, B[W])", func(s ucum.ExactService) error {
			_, err := s.Convert(1, "W.'1000.rad-1000", "B[W]")
			return err
		}},
		{"CanonicalRat(1, Ym1000 x146)", func(s ucum.ExactService) error {
			_, err := s.CanonicalRat(big.NewRat(1, 1), ym)
			return err
		}},
	}
	for _, c := range cases {
		ds := make([]time.Duration, 0, reps)
		for range reps {
			svc, err := ucum.NewExact()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			start := time.Now()
			if err := c.run(svc); err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", c.name, err)
				os.Exit(1)
			}
			ds = append(ds, time.Since(start))
		}
		slices.Sort(ds)
		fmt.Printf("%-48s median %10v  range [%v, %v]\n", c.name, ds[len(ds)/2].Round(time.Microsecond),
			ds[0].Round(time.Microsecond), ds[len(ds)-1].Round(time.Microsecond))
	}
}
