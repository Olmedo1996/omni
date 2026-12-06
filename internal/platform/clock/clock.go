// Package clock gives domain and use-case code the current time through an interface,
// so tests can fix it instead of depending on time.Now().
package clock

import "time"

// Clock returns the current time.
type Clock interface {
	Now() time.Time
}

// System is the production Clock: the wall clock in UTC.
type System struct{}

// Now returns time.Now() in UTC.
func (System) Now() time.Time { return time.Now().UTC() }

// Fixed is a Clock for tests that always returns the same instant: clock.Fixed(t).
type Fixed time.Time

// Now returns the fixed instant.
func (f Fixed) Now() time.Time { return time.Time(f) }
