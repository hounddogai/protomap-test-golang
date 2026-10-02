// Package profile holds the curbside profile records of omnichannel's curbside work, and the rules, stores,
// and calculations around them.
package profile

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CurbsideProfileStatus where a curbside profile is in its life cycle.
type CurbsideProfileStatus string

const (
	CurbsideProfileStatusRequested CurbsideProfileStatus = "requested"
	CurbsideProfileStatusGranted   CurbsideProfileStatus = "granted"
	CurbsideProfileStatusRevoked   CurbsideProfileStatus = "revoked"
	CurbsideProfileStatusExpired   CurbsideProfileStatus = "expired"
)

// CurbsideProfile is one curbside profile, with what the planners need to act on it.
type CurbsideProfile struct {
	Code         string
	Label        string
	Attempts     int
	DiscountRate float64
	Name         string
	GraceDays    int
	BatchSize    int
	Budget       float64
	Title        string
	Status       CurbsideProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CurbsideProfile) IsTerminal() bool {
	switch c.Status {
	case CurbsideProfileStatusExpired:
		return true
	}
	return false
}

func (c *CurbsideProfile) CanMoveTo(next CurbsideProfileStatus) bool {
	switch c.Status {
	case CurbsideProfileStatusRequested:
		return next == CurbsideProfileStatusGranted || next == CurbsideProfileStatusRevoked
	case CurbsideProfileStatusGranted:
		switch next {
		case CurbsideProfileStatusRevoked, CurbsideProfileStatusExpired:
			return true
		}
		return false
	case CurbsideProfileStatusRevoked:
		switch next {
		case CurbsideProfileStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CurbsideProfile) MoveTo(next CurbsideProfileStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("curbside profile %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CurbsideProfile) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Label)
}

func (c *CurbsideProfile) NetValue() float64 {
	return math.Round(c.DiscountRate*float64(c.GraceDays)*100) / 100
}

func (c *CurbsideProfile) Copy() *CurbsideProfile {
	return &CurbsideProfile{
		Code:         c.Code,
		Label:        c.Label,
		Attempts:     c.Attempts,
		DiscountRate: c.DiscountRate,
		Name:         c.Name,
		GraceDays:    c.GraceDays,
		BatchSize:    c.BatchSize,
		Budget:       c.Budget,
		Title:        c.Title,
		Status:       c.Status,
	}
}

func (c *CurbsideProfile) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCurbsideProfile starts a curbside profile in status requested.
func NewCurbsideProfile(code string, label string) *CurbsideProfile {
	return &CurbsideProfile{
		Code:         code,
		Label:        label,
		Attempts:     0,
		DiscountRate: 0.0,
		Name:         "",
		GraceDays:    0,
		BatchSize:    0,
		Budget:       0.0,
		Title:        "",
		Status:       CurbsideProfileStatusRequested,
	}
}

// CurbsideProfileAdjuster is one step of the curbside profile calculation.
type CurbsideProfileAdjuster interface {
	Describe() string
	Adjust(item *CurbsideProfile, value float64) float64
}

type MinimumCurbsideProfileAdjuster struct {
	Minimum float64
}

var _ CurbsideProfileAdjuster = (*MinimumCurbsideProfileAdjuster)(nil)

func (m *MinimumCurbsideProfileAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCurbsideProfileAdjuster) Adjust(item *CurbsideProfile, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CurbsideProfileGraceDaysOffsetAdjuster struct {
	Weight float64
}

var _ CurbsideProfileAdjuster = (*CurbsideProfileGraceDaysOffsetAdjuster)(nil)

func (c *CurbsideProfileGraceDaysOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus grace days times %v", c.Weight)
}

func (c *CurbsideProfileGraceDaysOffsetAdjuster) Adjust(item *CurbsideProfile, value float64) float64 {
	return value + float64(item.GraceDays)*c.Weight
}

type LabelCurbsideProfileAdjuster struct {
	Factors map[string]float64
}

var _ CurbsideProfileAdjuster = (*LabelCurbsideProfileAdjuster)(nil)

func (l *LabelCurbsideProfileAdjuster) Describe() string {
	return "by label"
}

func (l *LabelCurbsideProfileAdjuster) Adjust(item *CurbsideProfile, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredCurbsideProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CurbsideProfileAdjuster = (*TieredCurbsideProfileAdjuster)(nil)

func (tcpa *TieredCurbsideProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcpa.Bounds))
}

func (tcpa *TieredCurbsideProfileAdjuster) Adjust(item *CurbsideProfile, value float64) float64 {
	for index := range len(tcpa.Bounds) {
		if value <= tcpa.Bounds[index] && index < len(tcpa.Rates) {
			return value * tcpa.Rates[index]
		}
	}
	return value
}

type CapCurbsideProfileAdjuster struct {
	Cap float64
}

var _ CurbsideProfileAdjuster = (*CapCurbsideProfileAdjuster)(nil)

func (c *CapCurbsideProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCurbsideProfileAdjuster) Adjust(item *CurbsideProfile, value float64) float64 {
	return min(value, c.Cap)
}

// CurbsideProfileEngine runs the curbside profile steps in order and keeps a trace of each.
type CurbsideProfileEngine struct {
	Steps   []CurbsideProfileAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CurbsideProfileEngine) Evaluate(item *CurbsideProfile) float64 {
	current := item.NetValue()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CurbsideProfileEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CurbsideProfileEngine) EvaluateAll(items []*CurbsideProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Evaluate(item)
	}
	return results
}

func DefaultCurbsideProfileEngine() *CurbsideProfileEngine {
	return &CurbsideProfileEngine{
		Steps: []CurbsideProfileAdjuster{
			&MinimumCurbsideProfileAdjuster{Minimum: 13.8},
			&CurbsideProfileGraceDaysOffsetAdjuster{Weight: 1.4},
			&LabelCurbsideProfileAdjuster{Factors: map[string]float64{"online": 0.72, "south": 1.21}},
			&TieredCurbsideProfileAdjuster{
				Bounds: []float64{1464.0, 2710.0, 4292.0, 8756.0},
				Rates:  []float64{0.97, 1.08, 1.02, 0.98},
			},
			&CapCurbsideProfileAdjuster{Cap: 29699.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 47559.0,
	}
}

// CurbsideProfileView how screens and exports show a curbside profile.
type CurbsideProfileView struct {
	Code         string
	Label        string
	AttemptsText string
	DiscountRate string
	Name         string
	GraceDays    string
	BatchSize    string
	Budget       string
	Title        string
	StatusLabel  string
}

func ToCurbsideProfileView(item *CurbsideProfile) *CurbsideProfileView {
	return &CurbsideProfileView{
		Code:         item.Code,
		Label:        item.Label,
		AttemptsText: strconv.Itoa(item.Attempts),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Name:         item.Name,
		GraceDays:    strconv.Itoa(item.GraceDays),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Title:        item.Title,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCurbsideProfileViews(items []*CurbsideProfile) []*CurbsideProfileView {
	views := []*CurbsideProfileView{}
	for _, item := range items {
		views = append(views, ToCurbsideProfileView(item))
	}
	return views
}

func SumCurbsideProfileView(view *CurbsideProfileView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	return float64(parsedAttempts) + parsedDiscountRate + float64(parsedGraceDays), nil
}

func CurbsideProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// ProbeCurbsideProfile runs the default retry policy against a probe that succeeds late.
func ProbeCurbsideProfile() int {
	policy := retry.DefaultPolicy("curbside-profile")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
