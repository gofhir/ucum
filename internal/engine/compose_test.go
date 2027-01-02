package engine

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// The writer refuses a part before keeping it. From outside, reading the code
// back gives the same error, so only these tests see the early check.
func TestCodeWriterChecksTheLengthBeforeKeepingAPart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		den   bool
		after []string // parts of the same side, after the long one
		extra int      // bytes besides the long part when all are written
	}{
		{"numerator", false, []string{"m"}, len(".m")},
		{"two denominators", true, []string{"m"}, len("/(" + ".m" + ")")},
		{"three denominators", true, []string{"m", "s"}, len("/(" + ".m" + ".s" + ")")},
	} {
		for _, over := range []int{0, 1} {
			parts := append([]string{strings.Repeat("a", ucumerr.MaxCodeLength-tc.extra+over)}, tc.after...)
			var w codeWriter
			var err error
			for i, part := range parts {
				if err = w.add(tc.den, part); err != nil && i != len(parts)-1 {
					t.Fatalf("%s: part %d: %v", tc.name, i, err)
				}
			}
			kept := len(w.num) + len(w.den)
			switch {
			case over == 0 && (err != nil || len(w.String()) != ucumerr.MaxCodeLength):
				t.Errorf("%s at the limit: %d bytes, %v", tc.name, len(w.String()), err)
			case over == 1 && (!errors.Is(err, ucumerr.ErrCodeTooLong) || kept != len(parts)-1):
				t.Errorf("%s over the limit: kept %d of %d parts, %v", tc.name, kept, len(parts), err)
			}
		}
	}
}

// The pieces of a refused part are not joined: that would copy a long spelling.
// It measures bytes and not allocations, whose number varies under -race, where
// sync.Pool drops items at random.
func TestCodeWriterDoesNotJoinARefusedPart(t *testing.T) {
	long := strings.Repeat("a", 1<<20)
	var w codeWriter
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := w.add(false, "k", long, "2")
	runtime.ReadMemStats(&after)
	if !errors.Is(err, ucumerr.ErrCodeTooLong) {
		t.Fatalf("got %v; want ErrCodeTooLong", err)
	}
	if got := after.TotalAlloc - before.TotalAlloc; got >= uint64(len(long)) {
		t.Errorf("refusing a part of %d bytes allocated %d", len(long), got)
	}
}
