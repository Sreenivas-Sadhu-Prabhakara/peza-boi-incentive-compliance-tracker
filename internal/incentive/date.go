package incentive

import (
	"fmt"
	"strings"
	"time"
)

// Dates are kept as "YYYY-MM-DD" strings in the data file and as UTC-midnight
// time.Time values in the arithmetic, so a time zone can never move a deadline.

const iso = "2006-01-02"

// ParseDate reads a "YYYY-MM-DD" date and refuses one that does not exist
// (2026-02-30) rather than rolling it into March.
func ParseDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	t, err := time.ParseInLocation(iso, s, time.UTC)
	if err != nil || t.Format(iso) != s {
		return time.Time{}, fmt.Errorf("%q is not a real date in YYYY-MM-DD form", raw)
	}
	return t, nil
}

// Day returns the calendar day as a UTC-midnight time.
func Day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// Today is the local calendar date, taken when it is asked for.
func Today() time.Time {
	n := time.Now()
	return Day(n.Year(), n.Month(), n.Day())
}

// ISO formats a day.
func ISO(t time.Time) string { return t.Format(iso) }

// DaysBetween counts whole days from a to b (negative if b is earlier).
func DaysBetween(a, b time.Time) int { return int(b.Sub(a).Hours() / 24) }

// firstOfMonthPlus returns the first day of the month n months after t's month.
func firstOfMonthPlus(t time.Time, n int) time.Time {
	return Day(t.Year(), t.Month()+time.Month(n), 1)
}

// dayInMonth returns day d of the month that starts at first, clamped to the
// last day of that month (day 31 in April is 30 April).
func dayInMonth(first time.Time, d int) time.Time {
	last := firstOfMonthPlus(first, 1).AddDate(0, 0, -1).Day()
	if d > last {
		d = last
	}
	return Day(first.Year(), first.Month(), d)
}
