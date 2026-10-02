package budget

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AdaptivePickupSlotCycleStatus where a adaptive pickup slot cycle is in its life cycle.
type AdaptivePickupSlotCycleStatus string

const (
	AdaptivePickupSlotCycleStatusNew     AdaptivePickupSlotCycleStatus = "new"
	AdaptivePickupSlotCycleStatusQueued  AdaptivePickupSlotCycleStatus = "queued"
	AdaptivePickupSlotCycleStatusRunning AdaptivePickupSlotCycleStatus = "running"
	AdaptivePickupSlotCycleStatusDone    AdaptivePickupSlotCycleStatus = "done"
	AdaptivePickupSlotCycleStatusFailed  AdaptivePickupSlotCycleStatus = "failed"
)

// AdaptivePickupSlotCycle is a adaptive pickup slot cycle as the pickup slot team keeps it.
type AdaptivePickupSlotCycle struct {
	Code      string
	Title     string
	Budget    float64
	Score     float64
	Minimum   float64
	Retries   int
	UnitPrice float64
	Segment   string
	Checksum  string
	StoreID   string
	Active    bool
	Status    AdaptivePickupSlotCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptivePickupSlotCycle) IsTerminal() bool {
	switch a.Status {
	case AdaptivePickupSlotCycleStatusFailed:
		return true
	}
	return false
}

func (a *AdaptivePickupSlotCycle) CanMoveTo(next AdaptivePickupSlotCycleStatus) bool {
	switch a.Status {
	case AdaptivePickupSlotCycleStatusNew:
		switch next {
		case AdaptivePickupSlotCycleStatusQueued:
			return true
		}
		return false
	case AdaptivePickupSlotCycleStatusQueued:
		switch next {
		case AdaptivePickupSlotCycleStatusFailed:
			return true
		}
		return false
	case AdaptivePickupSlotCycleStatusRunning:
		return next == AdaptivePickupSlotCycleStatusDone || next == AdaptivePickupSlotCycleStatusFailed
	case AdaptivePickupSlotCycleStatusDone:
		switch next {
		case AdaptivePickupSlotCycleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptivePickupSlotCycle) MoveTo(next AdaptivePickupSlotCycleStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive pickup slot cycle %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptivePickupSlotCycle) Label() string {
	return fmt.Sprintf("%v [%v]", a.Code, a.Title)
}

func (a *AdaptivePickupSlotCycle) ProjectedLoad() float64 {
	return math.Round((a.UnitPrice-a.Minimum)*100) / 100
}

func (a *AdaptivePickupSlotCycle) Copy() *AdaptivePickupSlotCycle {
	return &AdaptivePickupSlotCycle{
		Code:      a.Code,
		Title:     a.Title,
		Budget:    a.Budget,
		Score:     a.Score,
		Minimum:   a.Minimum,
		Retries:   a.Retries,
		UnitPrice: a.UnitPrice,
		Segment:   a.Segment,
		Checksum:  a.Checksum,
		StoreID:   a.StoreID,
		Active:    a.Active,
		Status:    a.Status,
	}
}

func (a *AdaptivePickupSlotCycle) GroupKey() string {
	return text.Normalize(a.Segment)
}

// NewAdaptivePickupSlotCycle starts a adaptive pickup slot cycle in status new.
func NewAdaptivePickupSlotCycle(code string, title string) *AdaptivePickupSlotCycle {
	return &AdaptivePickupSlotCycle{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		Score:     0.0,
		Minimum:   0.0,
		Retries:   0,
		UnitPrice: 0.0,
		Segment:   "",
		Checksum:  "",
		StoreID:   "",
		Active:    false,
		Status:    AdaptivePickupSlotCycleStatusNew,
	}
}

// AdaptivePickupSlotCycleRule is a rule a adaptive pickup slot cycle must pass. Check returns its problems,
// or none.
type AdaptivePickupSlotCycleRule interface {
	Check(item *AdaptivePickupSlotCycle) []string
}

type AdaptivePickupSlotCycleCodePrefixRule struct {
	Prefix string
}

var _ AdaptivePickupSlotCycleRule = (*AdaptivePickupSlotCycleCodePrefixRule)(nil)

func (a *AdaptivePickupSlotCycleCodePrefixRule) Check(item *AdaptivePickupSlotCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

type AdaptivePickupSlotCycleRequiredTitleRule struct {
	Message string
}

var _ AdaptivePickupSlotCycleRule = (*AdaptivePickupSlotCycleRequiredTitleRule)(nil)

func (a *AdaptivePickupSlotCycleRequiredTitleRule) Check(item *AdaptivePickupSlotCycle) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AdaptivePickupSlotCycleTitleLengthRule struct {
	MaxLength int
}

var _ AdaptivePickupSlotCycleRule = (*AdaptivePickupSlotCycleTitleLengthRule)(nil)

func (a *AdaptivePickupSlotCycleTitleLengthRule) Check(item *AdaptivePickupSlotCycle) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

// AdaptivePickupSlotCycleValidator runs every rule of a adaptive pickup slot cycle.
type AdaptivePickupSlotCycleValidator struct {
	Rules []AdaptivePickupSlotCycleRule
}

func (a *AdaptivePickupSlotCycleValidator) Validate(item *AdaptivePickupSlotCycle) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptivePickupSlotCycleValidator) RequireValid(item *AdaptivePickupSlotCycle) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptivePickupSlotCycleValidator) ValidateAll(items []*AdaptivePickupSlotCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptivePickupSlotCycleValidator() *AdaptivePickupSlotCycleValidator {
	return &AdaptivePickupSlotCycleValidator{
		Rules: []AdaptivePickupSlotCycleRule{
			&AdaptivePickupSlotCycleCodePrefixRule{Prefix: "Q"},
			&AdaptivePickupSlotCycleRequiredTitleRule{Message: "adaptive pickup slot cycle needs an entry"},
			&AdaptivePickupSlotCycleTitleLengthRule{MaxLength: 120},
		},
	}
}

// AdaptivePickupSlotCycleModifier is one step of the adaptive pickup slot cycle calculation.
type AdaptivePickupSlotCycleModifier interface {
	Describe() string
	Adjust(item *AdaptivePickupSlotCycle, value float64) float64
}

type SegmentAdaptivePickupSlotCycleAdjuster struct {
	Factors map[string]float64
}

var _ AdaptivePickupSlotCycleModifier = (*SegmentAdaptivePickupSlotCycleAdjuster)(nil)

func (s *SegmentAdaptivePickupSlotCycleAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentAdaptivePickupSlotCycleAdjuster) Adjust(item *AdaptivePickupSlotCycle, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumAdaptivePickupSlotCycleAdjuster struct {
	Minimum float64
}

var _ AdaptivePickupSlotCycleModifier = (*MinimumAdaptivePickupSlotCycleAdjuster)(nil)

func (m *MinimumAdaptivePickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAdaptivePickupSlotCycleAdjuster) Adjust(item *AdaptivePickupSlotCycle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentAdaptivePickupSlotCycleAdjuster struct {
	Percent float64
}

var _ AdaptivePickupSlotCycleModifier = (*PercentAdaptivePickupSlotCycleAdjuster)(nil)

func (p *PercentAdaptivePickupSlotCycleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptivePickupSlotCycleAdjuster) Adjust(item *AdaptivePickupSlotCycle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// AdaptivePickupSlotCycleEngine runs the adaptive pickup slot cycle steps in order and keeps a trace of each.
type AdaptivePickupSlotCycleEngine struct {
	Steps   []AdaptivePickupSlotCycleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptivePickupSlotCycleEngine) Run(item *AdaptivePickupSlotCycle) float64 {
	current := item.ProjectedLoad()
	a.Trace = []string{}
	for index := range len(a.Steps) {
		step := a.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			a.Trace = append(a.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < a.Floor {
		return a.Floor
	}
	if current > a.Ceiling {
		return a.Ceiling
	}
	return current
}

func (a *AdaptivePickupSlotCycleEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptivePickupSlotCycleEngine) EvaluateAll(items []*AdaptivePickupSlotCycle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Run(item)
	}
	return results
}

func DefaultAdaptivePickupSlotCycleEngine() *AdaptivePickupSlotCycleEngine {
	return &AdaptivePickupSlotCycleEngine{
		Steps: []AdaptivePickupSlotCycleModifier{
			&SegmentAdaptivePickupSlotCycleAdjuster{
				Factors: map[string]float64{"east": 0.96, "online": 1.1, "south": 1.29},
			},
			&MinimumAdaptivePickupSlotCycleAdjuster{Minimum: 40.2},
			&PercentAdaptivePickupSlotCycleAdjuster{Percent: -20.5},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 47163.1,
	}
}

// AdaptivePickupSlotCycleView how screens and exports show a adaptive pickup slot cycle.
type AdaptivePickupSlotCycleView struct {
	CodeText    string
	Title       string
	Budget      string
	Score       string
	MinimumText string
	Retries     string
	UnitPrice   string
	Segment     string
	Checksum    string
	StoreIDText string
	Active      string
	StatusLabel string
}

func ToAdaptivePickupSlotCycleView(item *AdaptivePickupSlotCycle) *AdaptivePickupSlotCycleView {
	return &AdaptivePickupSlotCycleView{
		CodeText:    item.Code,
		Title:       item.Title,
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		MinimumText: strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Retries:     strconv.Itoa(item.Retries),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Segment:     text.Truncate(item.Segment, 64),
		Checksum:    text.Truncate(item.Checksum, 80),
		StoreIDText: item.StoreID,
		Active:      fmt.Sprintf("%v", item.Active),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptivePickupSlotCycleViews(items []*AdaptivePickupSlotCycle) []*AdaptivePickupSlotCycleView {
	views := []*AdaptivePickupSlotCycleView{}
	for _, item := range items {
		views = append(views, ToAdaptivePickupSlotCycleView(item))
	}
	return views
}

func SumAdaptivePickupSlotCycleView(view *AdaptivePickupSlotCycleView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return parsedBudget + parsedScore + parsedMinimum, nil
}

func AdaptivePickupSlotCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func AdaptivePickupSlotCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}

// ClassifyAdaptivePickupSlotCycle names the band a adaptive pickup slot cycle score falls in.
func ClassifyAdaptivePickupSlotCycle(score float64) string {
	if score < 19.2 {
		return "high"
	}
	if score < 53.6 {
		return "critical"
	}
	return "ok"
}

// ProbeAdaptivePickupSlotCycle runs the default retry policy against a probe that succeeds late.
func ProbeAdaptivePickupSlotCycle() int {
	policy := retry.DefaultPolicy("adaptive-pickup-slot-cycle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
