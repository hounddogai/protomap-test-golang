// Package clock holds clocks, so code that reads the time can be tested.
package clock

import (
	"time"
)

// Clock tells the current time in Unix seconds.
type Clock interface {
	Now() int
}

// SystemClock reads the wall clock.
type SystemClock struct{}

var _ Clock = (*SystemClock)(nil)

func (s *SystemClock) Now() int {
	return int(time.Now().Unix())
}

// FixedClock always tells the same time.
type FixedClock struct {
	At int
}

var _ Clock = (*FixedClock)(nil)

func (f *FixedClock) Now() int {
	return f.At
}

// OffsetClock runs ahead of (or behind) another clock by a fixed number of seconds.
type OffsetClock struct {
	Base   Clock
	Offset int
}

var _ Clock = (*OffsetClock)(nil)

func (o *OffsetClock) Now() int {
	return o.Base.Now() + o.Offset
}

// StepClock advances by step seconds every time it is read.
type StepClock struct {
	Current int
	Step    int
}

var _ Clock = (*StepClock)(nil)

func (s *StepClock) Now() int {
	at := s.Current
	s.Current = s.Current + s.Step
	return at
}

func System() Clock {
	return &SystemClock{}
}
