package estimate

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DefaultListingQualityProfileStatus where a default listing quality profile is in its life cycle.
type DefaultListingQualityProfileStatus string

const (
	DefaultListingQualityProfileStatusDraft     DefaultListingQualityProfileStatus = "draft"
	DefaultListingQualityProfileStatusPending   DefaultListingQualityProfileStatus = "pending"
	DefaultListingQualityProfileStatusActive    DefaultListingQualityProfileStatus = "active"
	DefaultListingQualityProfileStatusSuspended DefaultListingQualityProfileStatus = "suspended"
	DefaultListingQualityProfileStatusClosed    DefaultListingQualityProfileStatus = "closed"
)

// DefaultListingQualityProfile is one default listing quality profile, with what the planners need to act on
// it.
type DefaultListingQualityProfile struct {
	Code      string
	Title     string
	VendorID  string
	Maximum   float64
	Aisle     string
	Reviewer  string
	Sequence  int
	Margin    float64
	PromoCode string
	EndsAt    int
	Status    DefaultListingQualityProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DefaultListingQualityProfile) IsTerminal() bool {
	switch d.Status {
	case DefaultListingQualityProfileStatusClosed:
		return true
	}
	return false
}

func (d *DefaultListingQualityProfile) CanMoveTo(next DefaultListingQualityProfileStatus) bool {
	switch d.Status {
	case DefaultListingQualityProfileStatusDraft:
		return next == DefaultListingQualityProfileStatusActive || next == DefaultListingQualityProfileStatusSuspended
	case DefaultListingQualityProfileStatusPending:
		switch next {
		case DefaultListingQualityProfileStatusActive:
			return true
		}
		return false
	case DefaultListingQualityProfileStatusActive:
		switch next {
		case DefaultListingQualityProfileStatusSuspended, DefaultListingQualityProfileStatusClosed:
			return true
		}
		return false
	case DefaultListingQualityProfileStatusSuspended:
		return next == DefaultListingQualityProfileStatusClosed
	}
	return false
}

func (d *DefaultListingQualityProfile) MoveTo(next DefaultListingQualityProfileStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("default listing quality profile %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.EndsAt = int(time.Now().Unix())
	return nil
}

func (d *DefaultListingQualityProfile) Label() string {
	return fmt.Sprintf("%v %v", "default listing quality profile", d.Code)
}

func (d *DefaultListingQualityProfile) NetVolume() float64 {
	return math.Round((d.Maximum+float64(d.Sequence))*100) / 100
}

func (d *DefaultListingQualityProfile) Copy() *DefaultListingQualityProfile {
	return &DefaultListingQualityProfile{
		Code:      d.Code,
		Title:     d.Title,
		VendorID:  d.VendorID,
		Maximum:   d.Maximum,
		Aisle:     d.Aisle,
		Reviewer:  d.Reviewer,
		Sequence:  d.Sequence,
		Margin:    d.Margin,
		PromoCode: d.PromoCode,
		EndsAt:    d.EndsAt,
		Status:    d.Status,
	}
}

func (d *DefaultListingQualityProfile) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDefaultListingQualityProfile starts a default listing quality profile in status draft.
func NewDefaultListingQualityProfile(code string, title string) *DefaultListingQualityProfile {
	return &DefaultListingQualityProfile{
		Code:      code,
		Title:     title,
		VendorID:  "",
		Maximum:   0.0,
		Aisle:     "",
		Reviewer:  "",
		Sequence:  0,
		Margin:    0.0,
		PromoCode: "",
		EndsAt:    0,
		Status:    DefaultListingQualityProfileStatusDraft,
	}
}

// DefaultListingQualityProfileModifier is one step of the default listing quality profile calculation.
type DefaultListingQualityProfileModifier interface {
	Describe() string
	Adjust(item *DefaultListingQualityProfile, value float64) float64
}

type TitleDefaultListingQualityProfileAdjuster struct {
	Factors map[string]float64
}

var _ DefaultListingQualityProfileModifier = (*TitleDefaultListingQualityProfileAdjuster)(nil)

func (tdlqpa *TitleDefaultListingQualityProfileAdjuster) Describe() string {
	return "by title"
}

func (tdlqpa *TitleDefaultListingQualityProfileAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	factor, ok := tdlqpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DefaultListingQualityProfileMarginOffsetAdjuster struct {
	Weight float64
}

var _ DefaultListingQualityProfileModifier = (*DefaultListingQualityProfileMarginOffsetAdjuster)(nil)

func (d *DefaultListingQualityProfileMarginOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin times %v", d.Weight)
}

func (d *DefaultListingQualityProfileMarginOffsetAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	return value + item.Margin*d.Weight
}

type RoundingDefaultListingQualityProfileAdjuster struct {
	Step float64
}

var _ DefaultListingQualityProfileModifier = (*RoundingDefaultListingQualityProfileAdjuster)(nil)

func (r *RoundingDefaultListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDefaultListingQualityProfileAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentDefaultListingQualityProfileAdjuster struct {
	Percent float64
}

var _ DefaultListingQualityProfileModifier = (*PercentDefaultListingQualityProfileAdjuster)(nil)

func (p *PercentDefaultListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDefaultListingQualityProfileAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDefaultListingQualityProfileAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DefaultListingQualityProfileModifier = (*TieredDefaultListingQualityProfileAdjuster)(nil)

func (tdlqpa *TieredDefaultListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdlqpa.Bounds))
}

func (tdlqpa *TieredDefaultListingQualityProfileAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	for index := range len(tdlqpa.Bounds) {
		if value <= tdlqpa.Bounds[index] && index < len(tdlqpa.Rates) {
			return value * tdlqpa.Rates[index]
		}
	}
	return value
}

type CapDefaultListingQualityProfileAdjuster struct {
	Cap float64
}

var _ DefaultListingQualityProfileModifier = (*CapDefaultListingQualityProfileAdjuster)(nil)

func (c *CapDefaultListingQualityProfileAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDefaultListingQualityProfileAdjuster) Adjust(item *DefaultListingQualityProfile, value float64) float64 {
	return min(value, c.Cap)
}

// DefaultListingQualityProfileEngine runs the default listing quality profile steps in order and keeps a
// trace of each.
type DefaultListingQualityProfileEngine struct {
	Steps   []DefaultListingQualityProfileModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DefaultListingQualityProfileEngine) Compute(item *DefaultListingQualityProfile) float64 {
	current := item.NetVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DefaultListingQualityProfileEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DefaultListingQualityProfileEngine) EvaluateAll(items []*DefaultListingQualityProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDefaultListingQualityProfileEngine() *DefaultListingQualityProfileEngine {
	return &DefaultListingQualityProfileEngine{
		Steps: []DefaultListingQualityProfileModifier{
			&TitleDefaultListingQualityProfileAdjuster{Factors: map[string]float64{"east": 0.79, "west": 1.2}},
			&DefaultListingQualityProfileMarginOffsetAdjuster{Weight: 1.69},
			&RoundingDefaultListingQualityProfileAdjuster{Step: 0.25},
			&PercentDefaultListingQualityProfileAdjuster{Percent: 18.7},
			&TieredDefaultListingQualityProfileAdjuster{
				Bounds: []float64{1765.0, 2849.0, 9357.0},
				Rates:  []float64{0.99, 0.93, 0.96},
			},
			&CapDefaultListingQualityProfileAdjuster{Cap: 39482.0},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 23986.7,
	}
}

// ClassifyDefaultListingQualityProfile names the band a default listing quality profile score falls in.
func ClassifyDefaultListingQualityProfile(score float64) string {
	if score < 11.1 {
		return "medium"
	}
	if score < 36.1 {
		return "high"
	}
	if score < 65.9 {
		return "minimal"
	}
	if score < 97.0 {
		return "watch"
	}
	return "low"
}

func DefaultListingQualityProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func DefaultListingQualityProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}
