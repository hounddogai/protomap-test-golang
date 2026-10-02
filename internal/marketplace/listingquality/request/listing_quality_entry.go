package request

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ListingQualityEntryStatus where a listing quality entry is in its life cycle.
type ListingQualityEntryStatus string

const (
	ListingQualityEntryStatusNew     ListingQualityEntryStatus = "new"
	ListingQualityEntryStatusQueued  ListingQualityEntryStatus = "queued"
	ListingQualityEntryStatusRunning ListingQualityEntryStatus = "running"
	ListingQualityEntryStatusDone    ListingQualityEntryStatus = "done"
	ListingQualityEntryStatusFailed  ListingQualityEntryStatus = "failed"
)

// ListingQualityEntry is one listing quality entry, with what the planners need to act on it.
type ListingQualityEntry struct {
	Code     string
	Name     string
	Timezone string
	Quantity int
	Ratio    float64
	Minimum  float64
	Status   ListingQualityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *ListingQualityEntry) IsTerminal() bool {
	switch l.Status {
	case ListingQualityEntryStatusFailed:
		return true
	}
	return false
}

func (l *ListingQualityEntry) CanMoveTo(next ListingQualityEntryStatus) bool {
	switch l.Status {
	case ListingQualityEntryStatusNew:
		switch next {
		case ListingQualityEntryStatusQueued, ListingQualityEntryStatusDone:
			return true
		}
		return false
	case ListingQualityEntryStatusQueued:
		return next == ListingQualityEntryStatusRunning || next == ListingQualityEntryStatusDone
	case ListingQualityEntryStatusRunning:
		switch next {
		case ListingQualityEntryStatusFailed:
			return true
		}
		return false
	case ListingQualityEntryStatusDone:
		switch next {
		case ListingQualityEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *ListingQualityEntry) MoveTo(next ListingQualityEntryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("listing quality entry %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *ListingQualityEntry) Label() string {
	return fmt.Sprintf("%v: %v", l.Code, l.Name)
}

func (l *ListingQualityEntry) NetVolume() float64 {
	return math.Round((l.Minimum+float64(l.Quantity))*100) / 100
}

func (l *ListingQualityEntry) Copy() *ListingQualityEntry {
	return &ListingQualityEntry{
		Code:     l.Code,
		Name:     l.Name,
		Timezone: l.Timezone,
		Quantity: l.Quantity,
		Ratio:    l.Ratio,
		Minimum:  l.Minimum,
		Status:   l.Status,
	}
}

func (l *ListingQualityEntry) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewListingQualityEntry starts a listing quality entry in status new.
func NewListingQualityEntry(code string, name string) *ListingQualityEntry {
	return &ListingQualityEntry{
		Code:     code,
		Name:     name,
		Timezone: "",
		Quantity: 0,
		Ratio:    0.0,
		Minimum:  0.0,
		Status:   ListingQualityEntryStatusNew,
	}
}

// ListingQualityEntryRule is a rule a listing quality entry must pass. Check returns its problems, or none.
type ListingQualityEntryRule interface {
	Check(item *ListingQualityEntry) []string
}

type ListingQualityEntryMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ListingQualityEntryRule = (*ListingQualityEntryMinimumRangeRule)(nil)

func (l *ListingQualityEntryMinimumRangeRule) Check(item *ListingQualityEntry) []string {
	value := item.Minimum
	problems := []string{}
	if value < l.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, l.Min))
	}
	if value > l.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, l.Max))
	}
	return problems
}

type ListingQualityEntryCodePrefixRule struct {
	Prefix string
}

var _ ListingQualityEntryRule = (*ListingQualityEntryCodePrefixRule)(nil)

func (l *ListingQualityEntryCodePrefixRule) Check(item *ListingQualityEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type ListingQualityEntryRequiredNameRule struct {
	Message string
}

var _ ListingQualityEntryRule = (*ListingQualityEntryRequiredNameRule)(nil)

func (l *ListingQualityEntryRequiredNameRule) Check(item *ListingQualityEntry) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type ListingQualityEntryRequiredCodeRule struct {
	Message string
}

var _ ListingQualityEntryRule = (*ListingQualityEntryRequiredCodeRule)(nil)

func (l *ListingQualityEntryRequiredCodeRule) Check(item *ListingQualityEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// ListingQualityEntryValidator runs every rule of a listing quality entry.
type ListingQualityEntryValidator struct {
	Rules []ListingQualityEntryRule
}

func (l *ListingQualityEntryValidator) Validate(item *ListingQualityEntry) []string {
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

func (l *ListingQualityEntryValidator) RequireValid(item *ListingQualityEntry) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *ListingQualityEntryValidator) ValidateAll(items []*ListingQualityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultListingQualityEntryValidator() *ListingQualityEntryValidator {
	return &ListingQualityEntryValidator{
		Rules: []ListingQualityEntryRule{
			&ListingQualityEntryMinimumRangeRule{Min: 5.6, Max: 3136.1},
			&ListingQualityEntryCodePrefixRule{Prefix: "OPS"},
			&ListingQualityEntryRequiredNameRule{Message: "listing quality entry needs this field"},
			&ListingQualityEntryRequiredCodeRule{Message: "listing quality entry needs a value"},
		},
	}
}

// ListingQualityEntryView how screens and exports show a listing quality entry.
type ListingQualityEntryView struct {
	Code         string
	NameText     string
	TimezoneText string
	Quantity     string
	Ratio        string
	Minimum      string
	StatusLabel  string
}

func ToListingQualityEntryView(item *ListingQualityEntry) *ListingQualityEntryView {
	return &ListingQualityEntryView{
		Code:         item.Code,
		NameText:     item.Name,
		TimezoneText: text.Truncate(item.Timezone, 64),
		Quantity:     strconv.Itoa(item.Quantity),
		Ratio:        strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToListingQualityEntryViews(items []*ListingQualityEntry) []*ListingQualityEntryView {
	views := []*ListingQualityEntryView{}
	for _, item := range items {
		views = append(views, ToListingQualityEntryView(item))
	}
	return views
}

func SumListingQualityEntryView(view *ListingQualityEntryView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedQuantity) + parsedRatio + parsedMinimum, nil
}

// ListingQualityEntryReport totals of listing quality entries by name.
type ListingQualityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *ListingQualityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *ListingQualityEntryReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(l.Totals)) {
		total := l.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(l.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildListingQualityEntryReport(title string, items []*ListingQualityEntry, clockValue clock.Clock) *ListingQualityEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetVolume()
		counts[key] += 1
	}
	return &ListingQualityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func MergeListingQualityEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func ListingQualityEntryWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.92
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
