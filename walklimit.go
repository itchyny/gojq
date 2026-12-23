package gojq

import (
	"encoding/json"
	"math/big"
	"unsafe"
)

// walkFuncs are the builtins that recursively walk or compare their operands
// natively. Values built from shared references (`[., .]` repeated) are small
// but expand exponentially on such a walk, and neither the allocation meter nor
// the context can interrupt it. The value tells whether the cost is the product
// of the operand sizes instead of the sum.
var walkFuncs = map[string]bool{
	"_equal": false, "_notequal": false, "_greater": false, "_less": false,
	"_greatereq": false, "_lesseq": false, "_multiply": false,
	"sort": false, "_sort_by": false, "_group_by": false,
	"unique": false, "_unique_by": false, "min": false, "_min_by": false,
	"max": false, "_max_by": false, "bsearch": false, "flatten": false,
	"_subtract": true, "contains": true, "inside": true,
	"indices": true, "index": true, "rindex": true,
}

// maxWalkProduct bounds the comparisons of the quadratic builtins.
const maxWalkProduct = 1 << 26

// walkTooLarge reports whether calling the builtin would walk more nodes than a
// value within MaxAlloc can have when nothing is shared.
func walkTooLarge(name string, x any, args []any) bool {
	quadratic, ok := walkFuncs[name]
	if !ok {
		return false
	}
	if len(args) == 2 { // operators ignore the input
		x = nil
	}
	limit := MaxAlloc / 16
	sum, product := int64(0), int64(1)
	for i := -1; i < len(args); i++ {
		v := x
		if i >= 0 {
			v = args[i]
		}
		if _, ok := containerAddr(v); !ok {
			continue // scalars and strings compare in linear time
		}
		n := walkSize(v, limit)
		if sum += n; sum > limit {
			return true
		}
		if product *= n; quadratic && product > maxWalkProduct {
			return true
		}
	}
	return false
}

// walkSize counts the nodes visited when walking v without regard to sharing,
// saturating above limit. Containers are only memoized once v turns out to be
// large, to keep the common small case free of allocations.
func walkSize(v any, limit int64) int64 {
	const small = 256
	if n := (&walkCounter{limit: small}).count(v, 0); n <= small {
		return n
	}
	return (&walkCounter{limit: limit, seen: map[walkKey]int64{}}).count(v, 0)
}

type walkKey struct {
	ptr unsafe.Pointer
	len int
}

type walkCounter struct {
	limit int64
	seen  map[walkKey]int64
}

func (c *walkCounter) count(v any, depth int) int64 {
	if depth > maxRecursionDepth {
		return c.limit + 1
	}
	var key walkKey
	switch v := v.(type) {
	case string:
		return 1 + int64(len(v))/64
	case json.Number:
		return 1 + int64(len(v))/64
	case *big.Int:
		return 1 + int64(len(v.Bits()))/8
	case []any:
		key = walkKey{unsafe.Pointer(unsafe.SliceData(v)), len(v)}
	case map[string]any:
		key = walkKey{*(*unsafe.Pointer)(unsafe.Pointer(&v)), len(v)}
	default:
		return 1
	}
	if n, ok := c.seen[key]; ok {
		return n
	}
	n := int64(1)
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			if n += c.count(x, depth+1); n > c.limit {
				break
			}
		}
	case map[string]any:
		for k, x := range v {
			if n += int64(len(k))/64 + c.count(x, depth+1); n > c.limit {
				break
			}
		}
	}
	if c.seen != nil {
		c.seen[key] = n
	}
	return n
}
