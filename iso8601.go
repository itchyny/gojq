package gojq

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// parseISO8601 parses a complete date in ISO 8601, optionally followed by a
// time of day and an offset from UTC. The date is a calendar date, an ordinal
// date, or a week date, and the date and the time are both in the extended
// format (2015-03-05T23:51:47Z) or both in the basic format (20150305T235147Z).
func parseISO8601(s string) (time.Time, bool) {
	p := &iso8601Parser{s}
	date, extended, ok := p.date()
	if !ok || p.s == "" {
		return date, ok
	}
	if !p.eat("Tt ") {
		return date, false
	}
	clock, ok := p.clock(extended)
	if !ok {
		return date, false
	}
	offset, ok := p.offset()
	return date.Add(clock - offset), ok && p.s == ""
}

type iso8601Parser struct{ s string }

// eat consumes one of the characters.
func (p *iso8601Parser) eat(chars string) bool {
	if p.s == "" || strings.IndexByte(chars, p.s[0]) < 0 {
		return false
	}
	p.s = p.s[1:]
	return true
}

// countDigits returns the number of digits ahead.
func (p *iso8601Parser) countDigits() int {
	for i := range len(p.s) {
		if p.s[i] < '0' || '9' < p.s[i] {
			return i
		}
	}
	return len(p.s)
}

// number consumes a number of exactly n digits.
func (p *iso8601Parser) number(n int) (int, bool) {
	if p.countDigits() < n {
		return 0, false
	}
	v, err := strconv.Atoi(p.s[:n])
	p.s = p.s[n:]
	return v, err == nil
}

// year parses four digits, or a sign and six digits.
func (p *iso8601Parser) year() (int, bool) {
	if p.eat("+") {
		return p.number(6)
	}
	if p.eat("-") {
		year, ok := p.number(6)
		return -year, ok
	}
	return p.number(4)
}

func (p *iso8601Parser) date() (t time.Time, extended, ok bool) {
	year, ok := p.year()
	if !ok {
		return t, false, false
	}
	extended = p.eat("-")
	if p.eat("Ww") {
		week, ok1 := p.number(2)
		ok2 := !extended || p.eat("-")
		weekday, ok3 := p.number(1)
		// January 4th is always in the first week, which starts on Monday.
		t = time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
		t = t.AddDate(0, 0, (week-1)*7+weekday-1-(int(t.Weekday())+6)%7)
		y, w := t.ISOWeek()
		return t, extended, ok1 && ok2 && ok3 &&
			1 <= weekday && weekday <= 7 && y == year && w == week
	}
	if p.countDigits() == 3 {
		day, _ := p.number(3)
		t = time.Date(year, time.January, day, 0, 0, 0, 0, time.UTC)
		return t, extended, t.Year() == year
	}
	month, ok1 := p.number(2)
	ok2 := !extended || p.eat("-")
	day, ok3 := p.number(2)
	t = time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return t, extended, ok1 && ok2 && ok3 &&
		t.Month() == time.Month(month) && t.Day() == day
}

// clock parses a time of day. The minutes and the seconds are optional, and
// the decimal fraction belongs to the lowest component present.
func (p *iso8601Parser) clock(extended bool) (time.Duration, bool) {
	var clock time.Duration
	unit := time.Hour
	for i, limit := range [...]int{24, 59, 60} {
		if i > 0 {
			if extended && !p.eat(":") || !extended && p.countDigits() == 0 {
				break
			}
			unit /= 60
		}
		v, ok := p.number(2)
		if !ok || v > limit {
			return 0, false
		}
		if i == 2 && v == 60 {
			v = 59 // a leap second is the same as the second before it
		}
		clock += time.Duration(v) * unit
	}
	if p.eat(".,") {
		n := p.countDigits()
		fraction, err := strconv.ParseFloat("0."+p.s[:n], 64)
		if n == 0 || err != nil || clock == 24*time.Hour && fraction > 0 {
			return 0, false
		}
		p.s = p.s[n:]
		clock += time.Duration(math.Round(fraction * float64(unit)))
	}
	return clock, clock <= 24*time.Hour
}

// offset parses an offset from UTC, which is zero when omitted.
func (p *iso8601Parser) offset() (time.Duration, bool) {
	sign := time.Duration(1)
	if p.eat("-") {
		sign = -1
	} else if !p.eat("+") {
		p.eat("Zz")
		return 0, true
	}
	hour, ok := p.number(2)
	var minute int
	if colon := p.eat(":"); ok && (colon || p.s != "") {
		minute, ok = p.number(2)
	}
	return sign * (time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute),
		ok && hour < 24 && minute < 60
}
