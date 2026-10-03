package schedule

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteDigestStatus where a competitor quote digest is in its life cycle.
type CompetitorQuoteDigestStatus string

const (
	CompetitorQuoteDigestStatusNew     CompetitorQuoteDigestStatus = "new"
	CompetitorQuoteDigestStatusQueued  CompetitorQuoteDigestStatus = "queued"
	CompetitorQuoteDigestStatusRunning CompetitorQuoteDigestStatus = "running"
	CompetitorQuoteDigestStatusDone    CompetitorQuoteDigestStatus = "done"
	CompetitorQuoteDigestStatusFailed  CompetitorQuoteDigestStatus = "failed"
)

// CompetitorQuoteDigest is a competitor quote digest. Its code is unique within a tenant.
type CompetitorQuoteDigest struct {
	Code        string
	Title       string
	Description string
	BasketSize  int
	Segment     string
	Status      CompetitorQuoteDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteDigest) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteDigestStatusFailed:
		return true
	}
	return false
}

func (c *CompetitorQuoteDigest) CanMoveTo(next CompetitorQuoteDigestStatus) bool {
	switch c.Status {
	case CompetitorQuoteDigestStatusNew:
		switch next {
		case CompetitorQuoteDigestStatusDone:
			return true
		}
		return false
	case CompetitorQuoteDigestStatusQueued:
		switch next {
		case CompetitorQuoteDigestStatusRunning, CompetitorQuoteDigestStatusFailed:
			return true
		}
		return false
	case CompetitorQuoteDigestStatusRunning:
		return next == CompetitorQuoteDigestStatusDone || next == CompetitorQuoteDigestStatusFailed
	case CompetitorQuoteDigestStatusDone:
		switch next {
		case CompetitorQuoteDigestStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteDigest) MoveTo(next CompetitorQuoteDigestStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote digest %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteDigest) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CompetitorQuoteDigest) MeasuredValue() float64 {
	return float64(c.BasketSize)
}

func (c *CompetitorQuoteDigest) Copy() *CompetitorQuoteDigest {
	return &CompetitorQuoteDigest{
		Code:        c.Code,
		Title:       c.Title,
		Description: c.Description,
		BasketSize:  c.BasketSize,
		Segment:     c.Segment,
		Status:      c.Status,
	}
}

func (c *CompetitorQuoteDigest) GroupKey() string {
	return text.Normalize(c.Segment)
}

// NewCompetitorQuoteDigest starts a competitor quote digest in status new.
func NewCompetitorQuoteDigest(code string, title string) *CompetitorQuoteDigest {
	return &CompetitorQuoteDigest{
		Code:        code,
		Title:       title,
		Description: "",
		BasketSize:  0,
		Segment:     "",
		Status:      CompetitorQuoteDigestStatusNew,
	}
}

// CompetitorQuoteDigestModifier is one step of the competitor quote digest calculation.
type CompetitorQuoteDigestModifier interface {
	Describe() string
	Adjust(item *CompetitorQuoteDigest, value float64) float64
}

type CapCompetitorQuoteDigestAdjuster struct {
	Cap float64
}

var _ CompetitorQuoteDigestModifier = (*CapCompetitorQuoteDigestAdjuster)(nil)

func (c *CapCompetitorQuoteDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCompetitorQuoteDigestAdjuster) Adjust(item *CompetitorQuoteDigest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredCompetitorQuoteDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CompetitorQuoteDigestModifier = (*TieredCompetitorQuoteDigestAdjuster)(nil)

func (tcqda *TieredCompetitorQuoteDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcqda.Bounds))
}

func (tcqda *TieredCompetitorQuoteDigestAdjuster) Adjust(item *CompetitorQuoteDigest, value float64) float64 {
	for index := range len(tcqda.Bounds) {
		if value <= tcqda.Bounds[index] && index < len(tcqda.Rates) {
			return value * tcqda.Rates[index]
		}
	}
	return value
}

type FlaggedCompetitorQuoteDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CompetitorQuoteDigestModifier = (*FlaggedCompetitorQuoteDigestAdjuster)(nil)

func (f *FlaggedCompetitorQuoteDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCompetitorQuoteDigestAdjuster) Adjust(item *CompetitorQuoteDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentCompetitorQuoteDigestAdjuster struct {
	Percent float64
}

var _ CompetitorQuoteDigestModifier = (*PercentCompetitorQuoteDigestAdjuster)(nil)

func (p *PercentCompetitorQuoteDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCompetitorQuoteDigestAdjuster) Adjust(item *CompetitorQuoteDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingCompetitorQuoteDigestAdjuster struct {
	Step float64
}

var _ CompetitorQuoteDigestModifier = (*RoundingCompetitorQuoteDigestAdjuster)(nil)

func (r *RoundingCompetitorQuoteDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCompetitorQuoteDigestAdjuster) Adjust(item *CompetitorQuoteDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// CompetitorQuoteDigestEngine runs the competitor quote digest steps in order and keeps a trace of each.
type CompetitorQuoteDigestEngine struct {
	Steps   []CompetitorQuoteDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CompetitorQuoteDigestEngine) Compute(item *CompetitorQuoteDigest) float64 {
	current := item.MeasuredValue()
	c.Trace = []string{}
	for index := range len(c.Steps) {
		step := c.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			c.Trace = append(c.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < c.Floor {
		return c.Floor
	}
	if current > c.Ceiling {
		return c.Ceiling
	}
	return current
}

func (c *CompetitorQuoteDigestEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CompetitorQuoteDigestEngine) EvaluateAll(items []*CompetitorQuoteDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCompetitorQuoteDigestEngine(flagsValue *flags.Registry) *CompetitorQuoteDigestEngine {
	return &CompetitorQuoteDigestEngine{
		Steps: []CompetitorQuoteDigestModifier{
			&CapCompetitorQuoteDigestAdjuster{Cap: 4003.0},
			&TieredCompetitorQuoteDigestAdjuster{
				Bounds: []float64{213.0, 3690.0, 6746.0},
				Rates:  []float64{1.03, 0.83, 0.9},
			},
			&FlaggedCompetitorQuoteDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "competitor-quote-digest-weighted",
				Percent: -1.5,
			},
			&PercentCompetitorQuoteDigestAdjuster{Percent: -10.1},
			&RoundingCompetitorQuoteDigestAdjuster{Step: 5.0},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 35846.3,
	}
}

// ProbeCompetitorQuoteDigest runs the default retry policy against a probe that succeeds late.
func ProbeCompetitorQuoteDigest() int {
	policy := retry.DefaultPolicy("competitor-quote-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeCompetitorQuoteDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
