// Package retry holds retry policies with pluggable backoff.
package retry

import (
	"fmt"
	"hash/crc32"
)

// Backoff says how many milliseconds to wait before the next attempt.
type Backoff interface {
	Delay(attempt int) int
}

type ConstantBackoff struct {
	Millis int
}

var _ Backoff = (*ConstantBackoff)(nil)

func (c *ConstantBackoff) Delay(attempt int) int {
	return c.Millis
}

type LinearBackoff struct {
	Step int
	Cap  int
}

var _ Backoff = (*LinearBackoff)(nil)

func (l *LinearBackoff) Delay(attempt int) int {
	return min(l.Step*(attempt+1), l.Cap)
}

type ExponentialBackoff struct {
	Base   int
	Factor float64
	Cap    int
}

var _ Backoff = (*ExponentialBackoff)(nil)

func (e *ExponentialBackoff) Delay(attempt int) int {
	delay := float64(e.Base)
	for range attempt {
		delay = delay * e.Factor
	}
	return min(int(delay), e.Cap)
}

// JitterBackoff spreads another backoff's delays by a stable pseudo-random amount.
type JitterBackoff struct {
	Inner  Backoff
	Spread int
	Salt   string
}

var _ Backoff = (*JitterBackoff)(nil)

func (j *JitterBackoff) Delay(attempt int) int {
	base := j.Inner.Delay(attempt)
	if j.Spread <= 0 {
		return base
	}
	noise := int(crc32.ChecksumIEEE([]byte(fmt.Sprintf("%v:%v", j.Salt, attempt)))) % j.Spread
	return base + noise
}

// Policy retries an operation up to attempts times.
type Policy struct {
	Attempts int
	Backoff  Backoff
}

// Run calls op until it succeeds and returns how many attempts it took.
func (p *Policy) Run(op func(int) bool) (int, error) {
	waited := 0
	for attempt := range p.Attempts {
		if op(attempt) {
			return attempt + 1, nil
		}
		waited += p.Backoff.Delay(attempt)
	}
	return 0, fmt.Errorf("gave up after %v attempts and %v ms", p.Attempts, waited)
}

func (p *Policy) TotalDelay() int {
	total := 0
	for attempt := range p.Attempts {
		total += p.Backoff.Delay(attempt)
	}
	return total
}

func DefaultPolicy(salt string) *Policy {
	return &Policy{
		Attempts: 5,
		Backoff: &JitterBackoff{
			Inner:  &ExponentialBackoff{Base: 100, Factor: 2.0, Cap: 5000},
			Spread: 50,
			Salt:   salt,
		},
	}
}
