package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientListingQualityEntryStatus where a lenient listing quality entry is in its life cycle.
type LenientListingQualityEntryStatus string

const (
	LenientListingQualityEntryStatusNew     LenientListingQualityEntryStatus = "new"
	LenientListingQualityEntryStatusQueued  LenientListingQualityEntryStatus = "queued"
	LenientListingQualityEntryStatusRunning LenientListingQualityEntryStatus = "running"
	LenientListingQualityEntryStatusDone    LenientListingQualityEntryStatus = "done"
	LenientListingQualityEntryStatusFailed  LenientListingQualityEntryStatus = "failed"
)

// LenientListingQualityEntry is one lenient listing quality entry, with what the planners need to act on it.
type LenientListingQualityEntry struct {
	Code        string
	Name        string
	Ratio       float64
	Capacity    int
	Description string
	Status      LenientListingQualityEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientListingQualityEntry) IsTerminal() bool {
	switch l.Status {
	case LenientListingQualityEntryStatusFailed:
		return true
	}
	return false
}

func (l *LenientListingQualityEntry) CanMoveTo(next LenientListingQualityEntryStatus) bool {
	switch l.Status {
	case LenientListingQualityEntryStatusNew:
		return next == LenientListingQualityEntryStatusRunning || next == LenientListingQualityEntryStatusFailed
	case LenientListingQualityEntryStatusQueued:
		return next == LenientListingQualityEntryStatusFailed
	case LenientListingQualityEntryStatusRunning:
		return next == LenientListingQualityEntryStatusDone || next == LenientListingQualityEntryStatusFailed
	case LenientListingQualityEntryStatusDone:
		switch next {
		case LenientListingQualityEntryStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (l *LenientListingQualityEntry) MoveTo(next LenientListingQualityEntryStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient listing quality entry %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LenientListingQualityEntry) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientListingQualityEntry) WeightedLoad() float64 {
	return math.Round(l.Ratio*float64(l.Capacity)*100) / 100
}

func (l *LenientListingQualityEntry) Copy() *LenientListingQualityEntry {
	return &LenientListingQualityEntry{
		Code:        l.Code,
		Name:        l.Name,
		Ratio:       l.Ratio,
		Capacity:    l.Capacity,
		Description: l.Description,
		Status:      l.Status,
	}
}

func (l *LenientListingQualityEntry) GroupKey() string {
	return text.Normalize(l.Name)
}

// NewLenientListingQualityEntry starts a lenient listing quality entry in status new.
func NewLenientListingQualityEntry(code string, name string) *LenientListingQualityEntry {
	return &LenientListingQualityEntry{
		Code:        code,
		Name:        name,
		Ratio:       0.0,
		Capacity:    0,
		Description: "",
		Status:      LenientListingQualityEntryStatusNew,
	}
}

// LenientListingQualityEntryRule is a rule a lenient listing quality entry must pass. Check returns its
// problems, or none.
type LenientListingQualityEntryRule interface {
	Check(item *LenientListingQualityEntry) []string
}

type LenientListingQualityEntryNameLengthRule struct {
	MaxLength int
}

var _ LenientListingQualityEntryRule = (*LenientListingQualityEntryNameLengthRule)(nil)

func (l *LenientListingQualityEntryNameLengthRule) Check(item *LenientListingQualityEntry) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientListingQualityEntryAllowedCodeRule struct {
	Allowed []string
}

var _ LenientListingQualityEntryRule = (*LenientListingQualityEntryAllowedCodeRule)(nil)

func (l *LenientListingQualityEntryAllowedCodeRule) Check(item *LenientListingQualityEntry) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type LenientListingQualityEntryCodeLengthRule struct {
	MaxLength int
}

var _ LenientListingQualityEntryRule = (*LenientListingQualityEntryCodeLengthRule)(nil)

func (l *LenientListingQualityEntryCodeLengthRule) Check(item *LenientListingQualityEntry) []string {
	size := len(item.Code)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientListingQualityEntryCodePrefixRule struct {
	Prefix string
}

var _ LenientListingQualityEntryRule = (*LenientListingQualityEntryCodePrefixRule)(nil)

func (l *LenientListingQualityEntryCodePrefixRule) Check(item *LenientListingQualityEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

// LenientListingQualityEntryValidator runs every rule of a lenient listing quality entry.
type LenientListingQualityEntryValidator struct {
	Rules []LenientListingQualityEntryRule
}

func (l *LenientListingQualityEntryValidator) Validate(item *LenientListingQualityEntry) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LenientListingQualityEntryValidator) RequireValid(item *LenientListingQualityEntry) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientListingQualityEntryValidator) ValidateAll(items []*LenientListingQualityEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientListingQualityEntryValidator() *LenientListingQualityEntryValidator {
	return &LenientListingQualityEntryValidator{
		Rules: []LenientListingQualityEntryRule{
			&LenientListingQualityEntryNameLengthRule{MaxLength: 1000},
			&LenientListingQualityEntryAllowedCodeRule{Allowed: []string{"scheduled", "tiered", "seasonal"}},
			&LenientListingQualityEntryCodeLengthRule{MaxLength: 80},
			&LenientListingQualityEntryCodePrefixRule{Prefix: "ACM"},
		},
	}
}

// LenientListingQualityEntryView how screens and exports show a lenient listing quality entry.
type LenientListingQualityEntryView struct {
	Code            string
	NameText        string
	Ratio           string
	Capacity        string
	DescriptionText string
	StatusLabel     string
}

func ToLenientListingQualityEntryView(item *LenientListingQualityEntry) *LenientListingQualityEntryView {
	return &LenientListingQualityEntryView{
		Code:            item.Code,
		NameText:        item.Name,
		Ratio:           strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Capacity:        strconv.Itoa(item.Capacity),
		DescriptionText: item.Description,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToLenientListingQualityEntryViews(items []*LenientListingQualityEntry) []*LenientListingQualityEntryView {
	views := []*LenientListingQualityEntryView{}
	for _, item := range items {
		views = append(views, ToLenientListingQualityEntryView(item))
	}
	return views
}

func SumLenientListingQualityEntryView(view *LenientListingQualityEntryView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	return parsedRatio + float64(parsedCapacity), nil
}

// LenientListingQualityEntryReport totals of lenient listing quality entries by name.
type LenientListingQualityEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientListingQualityEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientListingQualityEntryReport) Render() string {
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

func BuildLenientListingQualityEntryReport(title string, items []*LenientListingQualityEntry, clockValue clock.Clock) *LenientListingQualityEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &LenientListingQualityEntryReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ProbeLenientListingQualityEntry runs the default retry policy against a probe that succeeds late.
func ProbeLenientListingQualityEntry() int {
	policy := retry.DefaultPolicy("lenient-listing-quality-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func LenientListingQualityEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 3600
}

func MergeLenientListingQualityEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// LenientListingQualityEntryBudgetFit counts how many amounts fit in a budget of 30559.0, in order.
func LenientListingQualityEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 30559.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
