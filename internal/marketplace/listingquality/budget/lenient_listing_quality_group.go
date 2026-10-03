package budget

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientListingQualityGroupStatus where a lenient listing quality group is in its life cycle.
type LenientListingQualityGroupStatus string

const (
	LenientListingQualityGroupStatusRequested LenientListingQualityGroupStatus = "requested"
	LenientListingQualityGroupStatusGranted   LenientListingQualityGroupStatus = "granted"
	LenientListingQualityGroupStatusRevoked   LenientListingQualityGroupStatus = "revoked"
	LenientListingQualityGroupStatusExpired   LenientListingQualityGroupStatus = "expired"
)

// LenientListingQualityGroup is the record of a lenient listing quality group and its current status.
type LenientListingQualityGroup struct {
	Code         string
	Name         string
	GraceDays    int
	Unit         string
	Active       bool
	FloorValue   float64
	DiscountRate float64
	Title        string
	Rate         float64
	CreatedAt    int
	Notes        string
	Status       LenientListingQualityGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientListingQualityGroup) IsTerminal() bool {
	switch l.Status {
	case LenientListingQualityGroupStatusExpired:
		return true
	}
	return false
}

func (l *LenientListingQualityGroup) CanMoveTo(next LenientListingQualityGroupStatus) bool {
	switch l.Status {
	case LenientListingQualityGroupStatusRequested:
		return next == LenientListingQualityGroupStatusRevoked || next == LenientListingQualityGroupStatusExpired
	case LenientListingQualityGroupStatusGranted:
		return next == LenientListingQualityGroupStatusRevoked || next == LenientListingQualityGroupStatusExpired
	case LenientListingQualityGroupStatusRevoked:
		switch next {
		case LenientListingQualityGroupStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (l *LenientListingQualityGroup) MoveTo(next LenientListingQualityGroupStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient listing quality group %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *LenientListingQualityGroup) Label() string {
	return fmt.Sprintf("%v %v", "lenient listing quality group", l.Code)
}

func (l *LenientListingQualityGroup) ProjectedTotal() float64 {
	return math.Round(l.DiscountRate*l.FloorValue*100) / 100
}

func (l *LenientListingQualityGroup) Copy() *LenientListingQualityGroup {
	return &LenientListingQualityGroup{
		Code:         l.Code,
		Name:         l.Name,
		GraceDays:    l.GraceDays,
		Unit:         l.Unit,
		Active:       l.Active,
		FloorValue:   l.FloorValue,
		DiscountRate: l.DiscountRate,
		Title:        l.Title,
		Rate:         l.Rate,
		CreatedAt:    l.CreatedAt,
		Notes:        l.Notes,
		Status:       l.Status,
	}
}

func (l *LenientListingQualityGroup) GroupKey() string {
	return text.Normalize(l.Unit)
}

// NewLenientListingQualityGroup starts a lenient listing quality group in status requested.
func NewLenientListingQualityGroup(code string, name string) *LenientListingQualityGroup {
	return &LenientListingQualityGroup{
		Code:         code,
		Name:         name,
		GraceDays:    0,
		Unit:         "",
		Active:       false,
		FloorValue:   0.0,
		DiscountRate: 0.0,
		Title:        "",
		Rate:         0.0,
		CreatedAt:    0,
		Notes:        "",
		Status:       LenientListingQualityGroupStatusRequested,
	}
}

// LenientListingQualityGroupRule is a rule a lenient listing quality group must pass. Check returns its
// problems, or none.
type LenientListingQualityGroupRule interface {
	Check(item *LenientListingQualityGroup) []string
}

type LenientListingQualityGroupRequiredCodeRule struct {
	Message string
}

var _ LenientListingQualityGroupRule = (*LenientListingQualityGroupRequiredCodeRule)(nil)

func (l *LenientListingQualityGroupRequiredCodeRule) Check(item *LenientListingQualityGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientListingQualityGroupNameLengthRule struct {
	MaxLength int
}

var _ LenientListingQualityGroupRule = (*LenientListingQualityGroupNameLengthRule)(nil)

func (l *LenientListingQualityGroupNameLengthRule) Check(item *LenientListingQualityGroup) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientListingQualityGroupRequiredUnitRule struct {
	Message string
}

var _ LenientListingQualityGroupRule = (*LenientListingQualityGroupRequiredUnitRule)(nil)

func (l *LenientListingQualityGroupRequiredUnitRule) Check(item *LenientListingQualityGroup) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LenientListingQualityGroupValidator runs every rule of a lenient listing quality group.
type LenientListingQualityGroupValidator struct {
	Rules []LenientListingQualityGroupRule
}

func (l *LenientListingQualityGroupValidator) Validate(item *LenientListingQualityGroup) []string {
	problems := []string{}
	for _, rule := range l.Rules {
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

func (l *LenientListingQualityGroupValidator) RequireValid(item *LenientListingQualityGroup) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientListingQualityGroupValidator) ValidateAll(items []*LenientListingQualityGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientListingQualityGroupValidator() *LenientListingQualityGroupValidator {
	return &LenientListingQualityGroupValidator{
		Rules: []LenientListingQualityGroupRule{
			&LenientListingQualityGroupRequiredCodeRule{Message: "lenient listing quality group needs an entry"},
			&LenientListingQualityGroupNameLengthRule{MaxLength: 64},
			&LenientListingQualityGroupRequiredUnitRule{Message: "lenient listing quality group needs an entry"},
		},
	}
}

// LenientListingQualityGroupStep is one step of the lenient listing quality group calculation.
type LenientListingQualityGroupStep interface {
	Describe() string
	Adjust(item *LenientListingQualityGroup, value float64) float64
}

type LenientListingQualityGroupDiscountRateOffsetAdjuster struct {
	Weight float64
}

var _ LenientListingQualityGroupStep = (*LenientListingQualityGroupDiscountRateOffsetAdjuster)(nil)

func (l *LenientListingQualityGroupDiscountRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus discount rate times %v", l.Weight)
}

func (l *LenientListingQualityGroupDiscountRateOffsetAdjuster) Adjust(item *LenientListingQualityGroup, value float64) float64 {
	return value + item.DiscountRate*l.Weight
}

type FlaggedLenientListingQualityGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientListingQualityGroupStep = (*FlaggedLenientListingQualityGroupAdjuster)(nil)

func (f *FlaggedLenientListingQualityGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientListingQualityGroupAdjuster) Adjust(item *LenientListingQualityGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLenientListingQualityGroupAdjuster struct {
	Cap float64
}

var _ LenientListingQualityGroupStep = (*CapLenientListingQualityGroupAdjuster)(nil)

func (c *CapLenientListingQualityGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientListingQualityGroupAdjuster) Adjust(item *LenientListingQualityGroup, value float64) float64 {
	return min(value, c.Cap)
}

type UnitLenientListingQualityGroupAdjuster struct {
	Factors map[string]float64
}

var _ LenientListingQualityGroupStep = (*UnitLenientListingQualityGroupAdjuster)(nil)

func (u *UnitLenientListingQualityGroupAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitLenientListingQualityGroupAdjuster) Adjust(item *LenientListingQualityGroup, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumLenientListingQualityGroupAdjuster struct {
	Minimum float64
}

var _ LenientListingQualityGroupStep = (*MinimumLenientListingQualityGroupAdjuster)(nil)

func (m *MinimumLenientListingQualityGroupAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumLenientListingQualityGroupAdjuster) Adjust(item *LenientListingQualityGroup, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// LenientListingQualityGroupEngine runs the lenient listing quality group steps in order and keeps a trace of
// each.
type LenientListingQualityGroupEngine struct {
	Steps   []LenientListingQualityGroupStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientListingQualityGroupEngine) Evaluate(item *LenientListingQualityGroup) float64 {
	current := item.ProjectedTotal()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientListingQualityGroupEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientListingQualityGroupEngine) EvaluateAll(items []*LenientListingQualityGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Evaluate(item)
	}
	return results
}

func DefaultLenientListingQualityGroupEngine(flagsValue *flags.Registry) *LenientListingQualityGroupEngine {
	return &LenientListingQualityGroupEngine{
		Steps: []LenientListingQualityGroupStep{
			&LenientListingQualityGroupDiscountRateOffsetAdjuster{Weight: 1.1},
			&FlaggedLenientListingQualityGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-listing-quality-group-fallback",
				Percent: 4.1,
			},
			&CapLenientListingQualityGroupAdjuster{Cap: 25385.0},
			&UnitLenientListingQualityGroupAdjuster{
				Factors: map[string]float64{"retail": 0.91, "central": 0.75},
			},
			&MinimumLenientListingQualityGroupAdjuster{Minimum: 27.9},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 45412.0,
	}
}

// LenientListingQualityGroupView how screens and exports show a lenient listing quality group.
type LenientListingQualityGroupView struct {
	Code         string
	Name         string
	GraceDays    string
	Unit         string
	Active       string
	FloorValue   string
	DiscountRate string
	Title        string
	Rate         string
	CreatedAt    string
	Notes        string
	StatusLabel  string
}

func ToLenientListingQualityGroupView(item *LenientListingQualityGroup) *LenientListingQualityGroupView {
	return &LenientListingQualityGroupView{
		Code:         item.Code,
		Name:         item.Name,
		GraceDays:    strconv.Itoa(item.GraceDays),
		Unit:         item.Unit,
		Active:       fmt.Sprintf("%v", item.Active),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		Title:        item.Title,
		Rate:         strconv.FormatFloat(item.Rate, 'f', 2, 64),
		CreatedAt:    strconv.Itoa(item.CreatedAt),
		Notes:        item.Notes,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToLenientListingQualityGroupViews(items []*LenientListingQualityGroup) []*LenientListingQualityGroupView {
	views := []*LenientListingQualityGroupView{}
	for _, item := range items {
		views = append(views, ToLenientListingQualityGroupView(item))
	}
	return views
}

func SumLenientListingQualityGroupView(view *LenientListingQualityGroupView) (float64, error) {
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedDiscountRate, err := strconv.ParseFloat(view.DiscountRate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount rate: %w", err)
	}
	return float64(parsedGraceDays) + parsedFloorValue + parsedDiscountRate, nil
}

// LenientListingQualityGroupBudgetFit counts how many amounts fit in a budget of 16992.0, in order.
func LenientListingQualityGroupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16992.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyLenientListingQualityGroup names the band a lenient listing quality group score falls in.
func ClassifyLenientListingQualityGroup(score float64) string {
	if score < 46.0 {
		return "high"
	}
	if score < 64.8 {
		return "medium"
	}
	return "elevated"
}
