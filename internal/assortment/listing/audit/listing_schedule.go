package audit

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingScheduleStatus where a listing schedule is in its life cycle.
type ListingScheduleStatus string

const (
	ListingScheduleStatusPlanned    ListingScheduleStatus = "planned"
	ListingScheduleStatusScheduled  ListingScheduleStatus = "scheduled"
	ListingScheduleStatusInProgress ListingScheduleStatus = "in_progress"
	ListingScheduleStatusCompleted  ListingScheduleStatus = "completed"
	ListingScheduleStatusCancelled  ListingScheduleStatus = "cancelled"
)

// ListingSchedule is one listing schedule, with what the planners need to act on it.
type ListingSchedule struct {
	Code      string
	Name      string
	Retries   int
	Locale    string
	Quantity  int
	Attempts  int
	TaxCode   string
	Ratio     float64
	CreatedAt int
	Status    ListingScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingSchedule) IsTerminal() bool {
	switch l.Status {
	case ListingScheduleStatusCancelled:
		return true
	}
	return false
}

func (l *ListingSchedule) CanMoveTo(next ListingScheduleStatus) bool {
	switch l.Status {
	case ListingScheduleStatusPlanned:
		switch next {
		case ListingScheduleStatusCancelled:
			return true
		}
		return false
	case ListingScheduleStatusScheduled:
		return next == ListingScheduleStatusInProgress || next == ListingScheduleStatusCancelled
	case ListingScheduleStatusInProgress:
		switch next {
		case ListingScheduleStatusCancelled:
			return true
		}
		return false
	case ListingScheduleStatusCompleted:
		return next == ListingScheduleStatusCancelled
	}
	return false
}

func (l *ListingSchedule) MoveTo(next ListingScheduleStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing schedule %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.CreatedAt = int(time.Now().Unix())
	return nil
}

func (l *ListingSchedule) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingSchedule) EffectiveVolume() float64 {
	return math.Round((float64(l.Retries)-l.Ratio)*100) / 100
}

func (l *ListingSchedule) Copy() *ListingSchedule {
	return &ListingSchedule{
		Code:      l.Code,
		Name:      l.Name,
		Retries:   l.Retries,
		Locale:    l.Locale,
		Quantity:  l.Quantity,
		Attempts:  l.Attempts,
		TaxCode:   l.TaxCode,
		Ratio:     l.Ratio,
		CreatedAt: l.CreatedAt,
		Status:    l.Status,
	}
}

func (l *ListingSchedule) GroupKey() string {
	return text.Normalize(l.Locale)
}

// NewListingSchedule starts a listing schedule in status planned.
func NewListingSchedule(code string, name string) *ListingSchedule {
	return &ListingSchedule{
		Code:      code,
		Name:      name,
		Retries:   0,
		Locale:    "",
		Quantity:  0,
		Attempts:  0,
		TaxCode:   "",
		Ratio:     0.0,
		CreatedAt: 0,
		Status:    ListingScheduleStatusPlanned,
	}
}

// ListingScheduleRule is a rule a listing schedule must pass. Check returns its problems, or none.
type ListingScheduleRule interface {
	Check(item *ListingSchedule) []string
}

type ListingScheduleRetriesRangeRule struct {
	Min int
	Max int
}

var _ ListingScheduleRule = (*ListingScheduleRetriesRangeRule)(nil)

func (l *ListingScheduleRetriesRangeRule) Check(item *ListingSchedule) []string {
	value := item.Retries
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("retries %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("retries %v is above %v", value, l.Max))
	}
	return problems
}

type ListingScheduleQuantityRangeRule struct {
	Min int
	Max int
}

var _ ListingScheduleRule = (*ListingScheduleQuantityRangeRule)(nil)

func (l *ListingScheduleQuantityRangeRule) Check(item *ListingSchedule) []string {
	value := item.Quantity
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, l.Max))
	}
	return problems
}

type ListingScheduleRequiredCodeRule struct {
	Message string
}

var _ ListingScheduleRule = (*ListingScheduleRequiredCodeRule)(nil)

func (l *ListingScheduleRequiredCodeRule) Check(item *ListingSchedule) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingScheduleAttemptsRangeRule struct {
	Min int
	Max int
}

var _ ListingScheduleRule = (*ListingScheduleAttemptsRangeRule)(nil)

func (l *ListingScheduleAttemptsRangeRule) Check(item *ListingSchedule) []string {
	value := item.Attempts
	if value < l.Min || value > l.Max {
		return []string{fmt.Sprintf("attempts %v is outside %v to %v", value, l.Min, l.Max)}
	}
	return []string{}
}

type ListingScheduleAllowedLocaleRule struct {
	Allowed []string
}

var _ ListingScheduleRule = (*ListingScheduleAllowedLocaleRule)(nil)

func (l *ListingScheduleAllowedLocaleRule) Check(item *ListingSchedule) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Locale)) {
		return []string{fmt.Sprintf("locale %v is above maximum", item.Locale)}
	}
	return []string{}
}

// ListingScheduleValidator runs every rule of a listing schedule.
type ListingScheduleValidator struct {
	Rules []ListingScheduleRule
}

func (l *ListingScheduleValidator) Validate(item *ListingSchedule) []string {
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

func (l *ListingScheduleValidator) RequireValid(item *ListingSchedule) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingScheduleValidator) ValidateAll(items []*ListingSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingScheduleValidator() *ListingScheduleValidator {
	return &ListingScheduleValidator{
		Rules: []ListingScheduleRule{
			&ListingScheduleRetriesRangeRule{Min: 16, Max: 80},
			&ListingScheduleQuantityRangeRule{Min: 120, Max: 3600},
			&ListingScheduleRequiredCodeRule{Message: "listing schedule needs an entry"},
			&ListingScheduleAttemptsRangeRule{Min: 16, Max: 120},
			&ListingScheduleAllowedLocaleRule{Allowed: []string{"weighted"}},
		},
	}
}

// ListingScheduleView how screens and exports show a listing schedule.
type ListingScheduleView struct {
	CodeText      string
	NameText      string
	Retries       string
	Locale        string
	QuantityText  string
	Attempts      string
	TaxCode       string
	RatioText     string
	CreatedAtText string
	StatusLabel   string
}

func ToListingScheduleView(item *ListingSchedule) *ListingScheduleView {
	return &ListingScheduleView{
		CodeText:      item.Code,
		NameText:      item.Name,
		Retries:       strconv.Itoa(item.Retries),
		Locale:        item.Locale,
		QuantityText:  strconv.Itoa(item.Quantity),
		Attempts:      strconv.Itoa(item.Attempts),
		TaxCode:       item.TaxCode,
		RatioText:     strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToListingScheduleViews(items []*ListingSchedule) []*ListingScheduleView {
	views := []*ListingScheduleView{}
	for _, item := range items {
		views = append(views, ToListingScheduleView(item))
	}
	return views
}

func SumListingScheduleView(view *ListingScheduleView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.Retries)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedRetries) + float64(parsedQuantity) + float64(parsedAttempts), nil
}

// ListingScheduleBudgetFit counts how many amounts fit in a budget of 90384.0, in order.
func ListingScheduleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 90384.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyListingSchedule names the band a listing schedule score falls in.
func ClassifyListingSchedule(score float64) string {
	if score < 58.4 {
		return "watch"
	}
	if score < 59.1 {
		return "elevated"
	}
	if score < 80.9 {
		return "low"
	}
	return "critical"
}

func ListingScheduleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 3600
}

func MergeListingScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
