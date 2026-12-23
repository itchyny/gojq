package gojq

import (
	"context"
	"encoding/json"
	"math"
	"math/big"
	"runtime"
	"strconv"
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
	empties := "[]|" + arrays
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
		empties + "flatten",
		empties + "flatten(100)",
		nested + "delpaths([[.],[{a:.a,b:.b}]])",
		nested + ". as $x | {} | delpaths([[$x],[{a:$x.a,b:$x.b}]])",
		nested + "[.] | getpath([[{a:.[0].a,b:.[0].b}]])",
		nested + "[.] | .[[{a:.[0].a,b:.[0].b}]]",
		nested + "[.] | path(getpath([[{a:.[0].a,b:.[0].b}]]))",
		nested + "[.] | getpath([[{a:.[0].a,b:.[0].b}]]) |= 1",
		numbers + "$x | getpath([[range(100000)|0]])",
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

// The limit must surface as an error, also outside of a running iterator.
func TestMaxAllocDoesNotPanic(t *testing.T) {
	defer func(n int64) { MaxAlloc = n }(MaxAlloc)
	MaxAlloc = 4 << 20

	digits := strings.Repeat("9", 400000)
	for _, src := range []string{digits, "-" + digits, ".[" + digits + "]", "{a:" + digits + "}"} {
		q, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Compile(q); err == nil {
			t.Errorf("%.10s: expected a compile error", src)
		}
	}

	n := json.Number("-" + digits)
	if i, ok := ToInt(n); !ok || i != math.MinInt {
		t.Errorf("ToInt: %d, %t", i, ok)
	}
	if f, ok := ToFloat64(n); !ok || !math.IsInf(f, -1) {
		t.Errorf("ToFloat64: %f, %t", f, ok)
	}

	bi, _ := new(big.Int).SetString(digits, 10)
	x, y := map[string]any{}, map[string]any{}
	for i := range 300000 {
		x[strconv.Itoa(i)], y[strconv.Itoa(i)] = i, i
	}
	for _, v := range []any{bi, x} {
		q, err := Parse(".a.b, .[0]")
		if err != nil {
			t.Fatal(err)
		}
		iter := q.Run(v)
		for {
			v, ok := iter.Next()
			if !ok {
				break
			}
			if err, ok := v.(error); ok {
				_ = err.Error()
			}
		}
	}

	defer func() {
		if _, ok := recover().(*allocLimitError); !ok {
			t.Error("Compare: expected the limit error")
		}
	}()
	Compare(x, y)
}

func TestWalkSizeCountsLongLeaves(t *testing.T) {
	s := strings.Repeat("9", 64000)
	bi, _ := new(big.Int).SetString(s, 10)
	for _, v := range []any{s, json.Number(s), bi, map[string]any{s: 1}} {
		if n := walkSize(v, 1<<20); n < 400 {
			t.Errorf("%T: got %d", v, n)
		}
	}
}

// Depth hidden behind shared references must not overflow the goroutine stack.
func TestWalkSizeBoundsSharedDepth(t *testing.T) {
	defer func(n int64) { MaxAlloc = n }(MaxAlloc)
	MaxAlloc = 1 << 32

	var chain any = 0
	var parts []any
	for range 8 {
		for range maxRecursionDepth - 10 {
			chain = []any{chain}
		}
		parts = append(parts, chain)
	}
	for _, src := range []string{". == [.[]]", "sort", "contains([.[]])", "flatten", "delpaths([.])", "getpath([[.[]]])"} {
		q, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := q.Run(parts).Next()
		if _, ok := v.(error); !ok {
			t.Errorf("%s: expected an error, got %T", src, v)
		}
	}
}
