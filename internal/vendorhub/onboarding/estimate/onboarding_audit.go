package estimate

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingAuditStatus where a onboarding audit is in its life cycle.
type OnboardingAuditStatus string

const (
	OnboardingAuditStatusCreated   OnboardingAuditStatus = "created"
	OnboardingAuditStatusValidated OnboardingAuditStatus = "validated"
	OnboardingAuditStatusPublished OnboardingAuditStatus = "published"
	OnboardingAuditStatusRetired   OnboardingAuditStatus = "retired"
)

// OnboardingAudit is the record of a onboarding audit and its current status.
type OnboardingAudit struct {
	Code         string
	Label        string
	ReorderPoint int
	CreatedAt    int
	FloorValue   float64
	Status       OnboardingAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingAudit) IsTerminal() bool {
	switch o.Status {
	case OnboardingAuditStatusRetired:
		return true
	}
	return false
}

func (o *OnboardingAudit) CanMoveTo(next OnboardingAuditStatus) bool {
	switch o.Status {
	case OnboardingAuditStatusCreated:
		return next == OnboardingAuditStatusValidated || next == OnboardingAuditStatusRetired
	case OnboardingAuditStatusValidated:
		return next == OnboardingAuditStatusRetired
	case OnboardingAuditStatusPublished:
		switch next {
		case OnboardingAuditStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingAudit) MoveTo(next OnboardingAuditStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding audit %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.CreatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingAudit) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Label)
}

func (o *OnboardingAudit) NetTotal() float64 {
	return math.Round((o.FloorValue-float64(o.ReorderPoint))*100) / 100
}

func (o *OnboardingAudit) Copy() *OnboardingAudit {
	return &OnboardingAudit{
		Code:         o.Code,
		Label:        o.Label,
		ReorderPoint: o.ReorderPoint,
		CreatedAt:    o.CreatedAt,
		FloorValue:   o.FloorValue,
		Status:       o.Status,
	}
}

func (o *OnboardingAudit) GroupKey() string {
	return text.Normalize(o.Label)
}

// NewOnboardingAudit starts a onboarding audit in status created.
func NewOnboardingAudit(code string, label string) *OnboardingAudit {
	return &OnboardingAudit{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		CreatedAt:    0,
		FloorValue:   0.0,
		Status:       OnboardingAuditStatusCreated,
	}
}

// OnboardingAuditModifier is one step of the onboarding audit calculation.
type OnboardingAuditModifier interface {
	Describe() string
	Adjust(item *OnboardingAudit, value float64) float64
}

type OnboardingAuditCreatedAtOffsetAdjuster struct {
	Weight float64
}

var _ OnboardingAuditModifier = (*OnboardingAuditCreatedAtOffsetAdjuster)(nil)

func (o *OnboardingAuditCreatedAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus created at times %v", o.Weight)
}

func (o *OnboardingAuditCreatedAtOffsetAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	return value + float64(item.CreatedAt)*o.Weight
}

type RoundingOnboardingAuditAdjuster struct {
	Step float64
}

var _ OnboardingAuditModifier = (*RoundingOnboardingAuditAdjuster)(nil)

func (r *RoundingOnboardingAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingAuditAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredOnboardingAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingAuditModifier = (*TieredOnboardingAuditAdjuster)(nil)

func (toaa *TieredOnboardingAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toaa.Bounds))
}

func (toaa *TieredOnboardingAuditAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	for index := range len(toaa.Bounds) {
		if value <= toaa.Bounds[index] && index < len(toaa.Rates) {
			return value * toaa.Rates[index]
		}
	}
	return value
}

type FlaggedOnboardingAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OnboardingAuditModifier = (*FlaggedOnboardingAuditAdjuster)(nil)

func (f *FlaggedOnboardingAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOnboardingAuditAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapOnboardingAuditAdjuster struct {
	Cap float64
}

var _ OnboardingAuditModifier = (*CapOnboardingAuditAdjuster)(nil)

func (c *CapOnboardingAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingAuditAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	return min(value, c.Cap)
}

type PercentOnboardingAuditAdjuster struct {
	Percent float64
}

var _ OnboardingAuditModifier = (*PercentOnboardingAuditAdjuster)(nil)

func (p *PercentOnboardingAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingAuditAdjuster) Adjust(item *OnboardingAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// OnboardingAuditEngine runs the onboarding audit steps in order and keeps a trace of each.
type OnboardingAuditEngine struct {
	Steps   []OnboardingAuditModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingAuditEngine) Compute(item *OnboardingAudit) float64 {
	current := item.NetTotal()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OnboardingAuditEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingAuditEngine) EvaluateAll(items []*OnboardingAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOnboardingAuditEngine(flagsValue *flags.Registry) *OnboardingAuditEngine {
	return &OnboardingAuditEngine{
		Steps: []OnboardingAuditModifier{
			&OnboardingAuditCreatedAtOffsetAdjuster{Weight: 1.39},
			&RoundingOnboardingAuditAdjuster{Step: 0.05},
			&TieredOnboardingAuditAdjuster{
				Bounds: []float64{4186.0, 8203.0, 8286.0, 9013.0},
				Rates:  []float64{1.1, 1.06, 1.02, 1.0},
			},
			&FlaggedOnboardingAuditAdjuster{Flags: flagsValue, Flag: "onboarding-audit-weighted", Percent: -8.4},
			&CapOnboardingAuditAdjuster{Cap: 1655.0},
			&PercentOnboardingAuditAdjuster{Percent: 1.1},
		},
		Trace:   []string{},
		Floor:   2.3,
		Ceiling: 24399.6,
	}
}

// OnboardingAuditView how screens and exports show a onboarding audit.
type OnboardingAuditView struct {
	Code         string
	Label        string
	ReorderPoint string
	CreatedAt    string
	FloorValue   string
	StatusLabel  string
}

func ToOnboardingAuditView(item *OnboardingAudit) *OnboardingAuditView {
	return &OnboardingAuditView{
		Code:         item.Code,
		Label:        item.Label,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingAuditViews(items []*OnboardingAudit) []*OnboardingAuditView {
	views := []*OnboardingAuditView{}
	for _, item := range items {
		views = append(views, ToOnboardingAuditView(item))
	}
	return views
}

func SumOnboardingAuditView(view *OnboardingAuditView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	return float64(parsedReorderPoint) + float64(parsedCreatedAt) + parsedFloorValue, nil
}

// OnboardingAuditBudgetFit counts how many amounts fit in a budget of 22199.0, in order.
func OnboardingAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 22199.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeOnboardingAuditLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingAuditBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ProbeOnboardingAudit runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingAudit() int {
	policy := retry.DefaultPolicy("onboarding-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
