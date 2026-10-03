package profile

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AppointmentWindowStatus where a appointment window is in its life cycle.
type AppointmentWindowStatus string

const (
	AppointmentWindowStatusPlanned    AppointmentWindowStatus = "planned"
	AppointmentWindowStatusScheduled  AppointmentWindowStatus = "scheduled"
	AppointmentWindowStatusInProgress AppointmentWindowStatus = "in_progress"
	AppointmentWindowStatusCompleted  AppointmentWindowStatus = "completed"
	AppointmentWindowStatusCancelled  AppointmentWindowStatus = "cancelled"
)

// AppointmentWindow is one appointment window, with what the planners need to act on it.
type AppointmentWindow struct {
	Code     string
	Title    string
	Priority int
	StartsAt int
	Ratio    float64
	Attempts int
	Status   AppointmentWindowStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AppointmentWindow) IsTerminal() bool {
	switch a.Status {
	case AppointmentWindowStatusCancelled:
		return true
	}
	return false
}

func (a *AppointmentWindow) CanMoveTo(next AppointmentWindowStatus) bool {
	switch a.Status {
	case AppointmentWindowStatusPlanned:
		return next == AppointmentWindowStatusInProgress
	case AppointmentWindowStatusScheduled:
		switch next {
		case AppointmentWindowStatusInProgress, AppointmentWindowStatusCompleted:
			return true
		}
		return false
	case AppointmentWindowStatusInProgress:
		switch next {
		case AppointmentWindowStatusCompleted, AppointmentWindowStatusCancelled:
			return true
		}
		return false
	case AppointmentWindowStatusCompleted:
		return next == AppointmentWindowStatusCancelled
	}
	return false
}

func (a *AppointmentWindow) MoveTo(next AppointmentWindowStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("appointment window %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	a.StartsAt = int(time.Now().Unix())
	return nil
}

func (a *AppointmentWindow) Label() string {
	return fmt.Sprintf("%v / %v", a.Code, a.Title)
}

func (a *AppointmentWindow) NetExposure() float64 {
	return math.Round((float64(a.Attempts)-a.Ratio)*100) / 100
}

func (a *AppointmentWindow) Copy() *AppointmentWindow {
	return &AppointmentWindow{
		Code:     a.Code,
		Title:    a.Title,
		Priority: a.Priority,
		StartsAt: a.StartsAt,
		Ratio:    a.Ratio,
		Attempts: a.Attempts,
		Status:   a.Status,
	}
}

func (a *AppointmentWindow) GroupKey() string {
	return text.Normalize(a.Title)
}

// NewAppointmentWindow starts a appointment window in status planned.
func NewAppointmentWindow(code string, title string) *AppointmentWindow {
	return &AppointmentWindow{
		Code:     code,
		Title:    title,
		Priority: 0,
		StartsAt: 0,
		Ratio:    0.0,
		Attempts: 0,
		Status:   AppointmentWindowStatusPlanned,
	}
}

// AppointmentWindowRule is a rule a appointment window must pass. Check returns its problems, or none.
type AppointmentWindowRule interface {
	Check(item *AppointmentWindow) []string
}

type AppointmentWindowCodeLengthRule struct {
	MaxLength int
}

var _ AppointmentWindowRule = (*AppointmentWindowCodeLengthRule)(nil)

func (a *AppointmentWindowCodeLengthRule) Check(item *AppointmentWindow) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentWindowTitleLengthRule struct {
	MaxLength int
}

var _ AppointmentWindowRule = (*AppointmentWindowTitleLengthRule)(nil)

func (a *AppointmentWindowTitleLengthRule) Check(item *AppointmentWindow) []string {
	size := len(item.Title)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AppointmentWindowPriorityRangeRule struct {
	Min int
	Max int
}

var _ AppointmentWindowRule = (*AppointmentWindowPriorityRangeRule)(nil)

func (a *AppointmentWindowPriorityRangeRule) Check(item *AppointmentWindow) []string {
	value := item.Priority
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("priority %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("priority %v is above %v", value, a.Max))
	}
	return problems
}

type AppointmentWindowRequiredTitleRule struct {
	Message string
}

var _ AppointmentWindowRule = (*AppointmentWindowRequiredTitleRule)(nil)

func (a *AppointmentWindowRequiredTitleRule) Check(item *AppointmentWindow) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentWindowRequiredCodeRule struct {
	Message string
}

var _ AppointmentWindowRule = (*AppointmentWindowRequiredCodeRule)(nil)

func (a *AppointmentWindowRequiredCodeRule) Check(item *AppointmentWindow) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AppointmentWindowStartsAtRangeRule struct {
	Min int
	Max int
}

var _ AppointmentWindowRule = (*AppointmentWindowStartsAtRangeRule)(nil)

func (a *AppointmentWindowStartsAtRangeRule) Check(item *AppointmentWindow) []string {
	value := item.StartsAt
	problems := []string{}
	if value < a.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, a.Min))
	}
	if value > a.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, a.Max))
	}
	return problems
}

// AppointmentWindowValidator runs every rule of a appointment window.
type AppointmentWindowValidator struct {
	Rules []AppointmentWindowRule
}

func (a *AppointmentWindowValidator) Validate(item *AppointmentWindow) []string {
	problems := []string{}
	for _, rule := range a.Rules {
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

func (a *AppointmentWindowValidator) RequireValid(item *AppointmentWindow) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AppointmentWindowValidator) ValidateAll(items []*AppointmentWindow) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAppointmentWindowValidator() *AppointmentWindowValidator {
	return &AppointmentWindowValidator{
		Rules: []AppointmentWindowRule{
			&AppointmentWindowCodeLengthRule{MaxLength: 120},
			&AppointmentWindowTitleLengthRule{MaxLength: 32},
			&AppointmentWindowPriorityRangeRule{Min: 1000, Max: 86400},
			&AppointmentWindowRequiredTitleRule{Message: "appointment window needs this field"},
			&AppointmentWindowRequiredCodeRule{Message: "appointment window needs an entry"},
			&AppointmentWindowStartsAtRangeRule{Min: 255, Max: 1000},
		},
	}
}

// AppointmentWindowStep is one step of the appointment window calculation.
type AppointmentWindowStep interface {
	Describe() string
	Adjust(item *AppointmentWindow, value float64) float64
}

type CapAppointmentWindowAdjuster struct {
	Cap float64
}

var _ AppointmentWindowStep = (*CapAppointmentWindowAdjuster)(nil)

func (c *CapAppointmentWindowAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapAppointmentWindowAdjuster) Adjust(item *AppointmentWindow, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingAppointmentWindowAdjuster struct {
	Step float64
}

var _ AppointmentWindowStep = (*RoundingAppointmentWindowAdjuster)(nil)

func (r *RoundingAppointmentWindowAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAppointmentWindowAdjuster) Adjust(item *AppointmentWindow, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleAppointmentWindowAdjuster struct {
	Factors map[string]float64
}

var _ AppointmentWindowStep = (*TitleAppointmentWindowAdjuster)(nil)

func (tawa *TitleAppointmentWindowAdjuster) Describe() string {
	return "by title"
}

func (tawa *TitleAppointmentWindowAdjuster) Adjust(item *AppointmentWindow, value float64) float64 {
	factor, ok := tawa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type AppointmentWindowPriorityOffsetAdjuster struct {
	Weight float64
}

var _ AppointmentWindowStep = (*AppointmentWindowPriorityOffsetAdjuster)(nil)

func (a *AppointmentWindowPriorityOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus priority times %v", a.Weight)
}

func (a *AppointmentWindowPriorityOffsetAdjuster) Adjust(item *AppointmentWindow, value float64) float64 {
	return value + float64(item.Priority)*a.Weight
}

// AppointmentWindowEngine runs the appointment window steps in order and keeps a trace of each.
type AppointmentWindowEngine struct {
	Steps   []AppointmentWindowStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AppointmentWindowEngine) Price(item *AppointmentWindow) float64 {
	current := item.NetExposure()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AppointmentWindowEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AppointmentWindowEngine) EvaluateAll(items []*AppointmentWindow) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAppointmentWindowEngine() *AppointmentWindowEngine {
	return &AppointmentWindowEngine{
		Steps: []AppointmentWindowStep{
			&CapAppointmentWindowAdjuster{Cap: 2170.0},
			&RoundingAppointmentWindowAdjuster{Step: 0.25},
			&TitleAppointmentWindowAdjuster{
				Factors: map[string]float64{"central": 0.74, "online": 1.3, "east": 1.29},
			},
			&AppointmentWindowPriorityOffsetAdjuster{Weight: 0.88},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 82397.8,
	}
}

// AppointmentWindowView how screens and exports show a appointment window.
type AppointmentWindowView struct {
	Code         string
	Title        string
	PriorityText string
	StartsAtText string
	Ratio        string
	Attempts     string
	StatusLabel  string
}

func ToAppointmentWindowView(item *AppointmentWindow) *AppointmentWindowView {
	return &AppointmentWindowView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 64),
		PriorityText: strconv.Itoa(item.Priority),
		StartsAtText: strconv.Itoa(item.StartsAt),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Attempts:     strconv.Itoa(item.Attempts),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToAppointmentWindowViews(items []*AppointmentWindow) []*AppointmentWindowView {
	views := []*AppointmentWindowView{}
	for _, item := range items {
		views = append(views, ToAppointmentWindowView(item))
	}
	return views
}

func SumAppointmentWindowView(view *AppointmentWindowView) (float64, error) {
	parsedPriority, err := strconv.Atoi(view.PriorityText)
	if err != nil {
		return 0, fmt.Errorf("parse priority: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedPriority) + float64(parsedStartsAt) + parsedRatio, nil
}

// NormalizeAppointmentWindowCode puts a appointment window code in its canonical AW- form.
func NormalizeAppointmentWindowCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AW-") {
		return clean
	}
	return fmt.Sprintf("AW-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAppointmentWindowLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
