// Package outreachdigest holds the global outreach digest records of clienteling's outreach work, and the
// rules, stores, and calculations around them.
package outreachdigest

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalOutreachDigestStatus where a global outreach digest is in its life cycle.
type GlobalOutreachDigestStatus string

const (
	GlobalOutreachDigestStatusPlanned    GlobalOutreachDigestStatus = "planned"
	GlobalOutreachDigestStatusScheduled  GlobalOutreachDigestStatus = "scheduled"
	GlobalOutreachDigestStatusInProgress GlobalOutreachDigestStatus = "in_progress"
	GlobalOutreachDigestStatusCompleted  GlobalOutreachDigestStatus = "completed"
	GlobalOutreachDigestStatusCancelled  GlobalOutreachDigestStatus = "cancelled"
)

// GlobalOutreachDigest is a global outreach digest as the outreach team keeps it.
type GlobalOutreachDigest struct {
	Code        string
	Label       string
	Unit        string
	Notes       string
	Score       float64
	ExternalRef string
	Ratio       float64
	Locale      string
	Tags        []string
	Visible     bool
	Status      GlobalOutreachDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalOutreachDigest) IsTerminal() bool {
	switch g.Status {
	case GlobalOutreachDigestStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalOutreachDigest) CanMoveTo(next GlobalOutreachDigestStatus) bool {
	switch g.Status {
	case GlobalOutreachDigestStatusPlanned:
		return next == GlobalOutreachDigestStatusScheduled || next == GlobalOutreachDigestStatusCompleted
	case GlobalOutreachDigestStatusScheduled:
		switch next {
		case GlobalOutreachDigestStatusCompleted:
			return true
		}
		return false
	case GlobalOutreachDigestStatusInProgress:
		return next == GlobalOutreachDigestStatusCompleted || next == GlobalOutreachDigestStatusCancelled
	case GlobalOutreachDigestStatusCompleted:
		return next == GlobalOutreachDigestStatusCancelled
	}
	return false
}

func (g *GlobalOutreachDigest) MoveTo(next GlobalOutreachDigestStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global outreach digest %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalOutreachDigest) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "global outreach digest", g.Code)
}

func (g *GlobalOutreachDigest) HasTag(tag string) bool {
	for _, candidate := range g.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (g *GlobalOutreachDigest) EffectiveExposure() float64 {
	return math.Round((g.Ratio-g.Score)*100) / 100
}

func (g *GlobalOutreachDigest) Copy() *GlobalOutreachDigest {
	return &GlobalOutreachDigest{
		Code:        g.Code,
		Label:       g.Label,
		Unit:        g.Unit,
		Notes:       g.Notes,
		Score:       g.Score,
		ExternalRef: g.ExternalRef,
		Ratio:       g.Ratio,
		Locale:      g.Locale,
		Tags:        g.Tags,
		Visible:     g.Visible,
		Status:      g.Status,
	}
}

func (g *GlobalOutreachDigest) GroupKey() string {
	return text.Normalize(g.Unit)
}

// NewGlobalOutreachDigest starts a global outreach digest in status planned.
func NewGlobalOutreachDigest(code string, label string) *GlobalOutreachDigest {
	return &GlobalOutreachDigest{
		Code:        code,
		Label:       label,
		Unit:        "",
		Notes:       "",
		Score:       0.0,
		ExternalRef: "",
		Ratio:       0.0,
		Locale:      "",
		Tags:        []string{},
		Visible:     false,
		Status:      GlobalOutreachDigestStatusPlanned,
	}
}

// GlobalOutreachDigestRule is a rule a global outreach digest must pass. Check returns its problems, or none.
type GlobalOutreachDigestRule interface {
	Check(item *GlobalOutreachDigest) []string
}

type GlobalOutreachDigestCodeLengthRule struct {
	MaxLength int
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestCodeLengthRule)(nil)

func (g *GlobalOutreachDigestCodeLengthRule) Check(item *GlobalOutreachDigest) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalOutreachDigestRequiredUnitRule struct {
	Message string
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestRequiredUnitRule)(nil)

func (g *GlobalOutreachDigestRequiredUnitRule) Check(item *GlobalOutreachDigest) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalOutreachDigestRatioRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestRatioRangeRule)(nil)

func (g *GlobalOutreachDigestRatioRangeRule) Check(item *GlobalOutreachDigest) []string {
	value := item.Ratio
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, g.Max))
	}
	return problems
}

type GlobalOutreachDigestNotesLengthRule struct {
	MaxLength int
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestNotesLengthRule)(nil)

func (g *GlobalOutreachDigestNotesLengthRule) Check(item *GlobalOutreachDigest) []string {
	size := len(item.Notes)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("notes is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalOutreachDigestLabelLengthRule struct {
	MaxLength int
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestLabelLengthRule)(nil)

func (g *GlobalOutreachDigestLabelLengthRule) Check(item *GlobalOutreachDigest) []string {
	size := len(item.Label)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalOutreachDigestRequiredNotesRule struct {
	Message string
}

var _ GlobalOutreachDigestRule = (*GlobalOutreachDigestRequiredNotesRule)(nil)

func (g *GlobalOutreachDigestRequiredNotesRule) Check(item *GlobalOutreachDigest) []string {
	if strings.TrimSpace(item.Notes) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalOutreachDigestValidator runs every rule of a global outreach digest.
type GlobalOutreachDigestValidator struct {
	Rules []GlobalOutreachDigestRule
}

func (g *GlobalOutreachDigestValidator) Validate(item *GlobalOutreachDigest) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		found := rule.Check(item)
		if len(found) == 0 {
			continue
		}
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%v: %v", item.Code, problem))
		}
	}
	return problems
}

func (g *GlobalOutreachDigestValidator) RequireValid(item *GlobalOutreachDigest) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalOutreachDigestValidator) ValidateAll(items []*GlobalOutreachDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalOutreachDigestValidator() *GlobalOutreachDigestValidator {
	return &GlobalOutreachDigestValidator{
		Rules: []GlobalOutreachDigestRule{
			&GlobalOutreachDigestCodeLengthRule{MaxLength: 32},
			&GlobalOutreachDigestRequiredUnitRule{Message: "global outreach digest needs an entry"},
			&GlobalOutreachDigestRatioRangeRule{Min: 0.7, Max: 1345.5},
			&GlobalOutreachDigestNotesLengthRule{MaxLength: 80},
			&GlobalOutreachDigestLabelLengthRule{MaxLength: 3600},
			&GlobalOutreachDigestRequiredNotesRule{Message: "global outreach digest needs an entry"},
		},
	}
}

// GlobalOutreachDigestStep is one step of the global outreach digest calculation.
type GlobalOutreachDigestStep interface {
	Describe() string
	Adjust(item *GlobalOutreachDigest, value float64) float64
}

type TieredGlobalOutreachDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalOutreachDigestStep = (*TieredGlobalOutreachDigestAdjuster)(nil)

func (tgoda *TieredGlobalOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgoda.Bounds))
}

func (tgoda *TieredGlobalOutreachDigestAdjuster) Adjust(item *GlobalOutreachDigest, value float64) float64 {
	for index := range len(tgoda.Bounds) {
		if value <= tgoda.Bounds[index] && index < len(tgoda.Rates) {
			return value * tgoda.Rates[index]
		}
	}
	return value
}

type CapGlobalOutreachDigestAdjuster struct {
	Cap float64
}

var _ GlobalOutreachDigestStep = (*CapGlobalOutreachDigestAdjuster)(nil)

func (c *CapGlobalOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalOutreachDigestAdjuster) Adjust(item *GlobalOutreachDigest, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingGlobalOutreachDigestAdjuster struct {
	Step float64
}

var _ GlobalOutreachDigestStep = (*RoundingGlobalOutreachDigestAdjuster)(nil)

func (r *RoundingGlobalOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalOutreachDigestAdjuster) Adjust(item *GlobalOutreachDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type GlobalOutreachDigestRatioOffsetAdjuster struct {
	Weight float64
}

var _ GlobalOutreachDigestStep = (*GlobalOutreachDigestRatioOffsetAdjuster)(nil)

func (g *GlobalOutreachDigestRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", g.Weight)
}

func (g *GlobalOutreachDigestRatioOffsetAdjuster) Adjust(item *GlobalOutreachDigest, value float64) float64 {
	return value + item.Ratio*g.Weight
}

type FlaggedGlobalOutreachDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalOutreachDigestStep = (*FlaggedGlobalOutreachDigestAdjuster)(nil)

func (f *FlaggedGlobalOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalOutreachDigestAdjuster) Adjust(item *GlobalOutreachDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalOutreachDigestEngine runs the global outreach digest steps in order and keeps a trace of each.
type GlobalOutreachDigestEngine struct {
	Steps   []GlobalOutreachDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalOutreachDigestEngine) Price(item *GlobalOutreachDigest) float64 {
	current := item.EffectiveExposure()
	g.Trace = []string{}
	for index := range len(g.Steps) {
		step := g.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			g.Trace = append(g.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < g.Floor {
		return g.Floor
	}
	if current > g.Ceiling {
		return g.Ceiling
	}
	return current
}

func (g *GlobalOutreachDigestEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalOutreachDigestEngine) EvaluateAll(items []*GlobalOutreachDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalOutreachDigestEngine(flagsValue *flags.Registry) *GlobalOutreachDigestEngine {
	return &GlobalOutreachDigestEngine{
		Steps: []GlobalOutreachDigestStep{
			&TieredGlobalOutreachDigestAdjuster{
				Bounds: []float64{2073.0, 4670.0, 9258.0, 9779.0},
				Rates:  []float64{1.08, 1.17, 0.96, 1.07},
			},
			&CapGlobalOutreachDigestAdjuster{Cap: 26575.0},
			&RoundingGlobalOutreachDigestAdjuster{Step: 0.1},
			&GlobalOutreachDigestRatioOffsetAdjuster{Weight: 0.48},
			&FlaggedGlobalOutreachDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "global-outreach-digest-scheduled",
				Percent: 6.3,
			},
		},
		Trace:   []string{},
		Floor:   2.4,
		Ceiling: 76153.5,
	}
}

func GlobalOutreachDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func MergeGlobalOutreachDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func GlobalOutreachDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ClassifyGlobalOutreachDigest names the band a global outreach digest score falls in.
func ClassifyGlobalOutreachDigest(score float64) string {
	if score < 7.0 {
		return "minimal"
	}
	if score < 46.8 {
		return "low"
	}
	if score < 47.8 {
		return "watch"
	}
	return "critical"
}
