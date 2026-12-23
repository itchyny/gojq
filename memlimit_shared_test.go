package gojq

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Values built from shared references are small but expand exponentially when a
// native callback walks them, which neither the meter nor the context can stop.
func TestMaxAllocBoundsSharedReferences(t *testing.T) {
	defer func(n int64) { MaxAlloc = n }(MaxAlloc)
	MaxAlloc = 4 << 20

	nested := strings.Repeat("{a:.,b:.}|", 60)
	arrays := strings.Repeat("[.,.]|", 60)
	numbers := "[range(200000)] as $x | "

	for _, src := range []string{
		nested + ". == {a:.a,b:.b}",
		nested + ". != {a:.a,b:.b}",
		nested + ". < {a:.a,b:.b}",
		nested + "[., {a:.a,b:.b}] | sort",
		nested + "[., {a:.a,b:.b}] | unique",
		nested + "[., {a:.a,b:.b}] | min",
		nested + "[., {a:.a,b:.b}] | max",
		nested + "[., {a:.a,b:.b}] | group_by(.)",
		nested + "[., {a:.a,b:.b}] | sort_by(.)",
		nested + "[., {a:.a,b:.b}] | unique_by(.)",
		nested + "[., {a:.a,b:.b}] | min_by(.)",
		nested + "[., {a:.a,b:.b}] | max_by(.)",
		nested + "[{a:.a,b:.b}] - [.]",
		nested + "contains({a:.a,b:.b})",
		nested + ". as $x | {a:.a,b:.b} | inside($x)",
		nested + "[.] | index({a:.a,b:.b})",
		nested + "[.] | bsearch({a:.a,b:.b})",
		nested + ". * {a:.a,b:.b}",
		nested + "tojson",
		nested + "tostring",
		nested + "del(.a.a)",
		nested + ".a.a = 1 | . == {a:.a,b:.b}",
		arrays + "flatten",
		arrays + ". == [.[0],.[1]]",
		arrays + "[.] | transpose | . == [[.[0][0]],[.[1][0]]]",
		arrays + "implode",
		arrays + "@csv",
		arrays + "@sh",
		arrays + "join(\",\")",
		numbers + "$x | contains([range(200000)|.+0.5])",
		numbers + "$x - [range(200000)|.+0.5]",
		numbers + "$x | indices([range(100000)|0])",
		`"x"*2147483646`,
		`[]|.[16777216]=1`,
		`reduce range(40) as $i ("x"; .+.)`,
		`[range(1e9)]`,
		`def f: [f]; f`,
	} {
		t.Run(src[max(0, len(src)-50):], func(t *testing.T) {
			q, err := Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start, done := time.Now(), make(chan any, 1)
			go func() {
				v, _ := q.RunWithContext(ctx, map[string]any{"x": 1}).Next()
				done <- v
			}()
			select {
			case v := <-done:
				runtime.ReadMemStats(&after)
				if n := after.TotalAlloc - before.TotalAlloc; n > 16*uint64(MaxAlloc) {
					t.Errorf("allocated %d MiB, result %T", n>>20, v)
				}
				if d := time.Since(start); d > 2*time.Second {
					t.Errorf("took %s, result %T", d, v)
				}
			case <-time.After(3 * time.Second):
				t.Error("does not terminate")
			}
		})
	}
}
