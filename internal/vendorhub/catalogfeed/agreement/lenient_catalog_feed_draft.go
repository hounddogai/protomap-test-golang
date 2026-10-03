package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// LenientCatalogFeedDraftStatus where a lenient catalog feed draft is in its life cycle.
type LenientCatalogFeedDraftStatus string

const (
	LenientCatalogFeedDraftStatusPlanned    LenientCatalogFeedDraftStatus = "planned"
	LenientCatalogFeedDraftStatusScheduled  LenientCatalogFeedDraftStatus = "scheduled"
	LenientCatalogFeedDraftStatusInProgress LenientCatalogFeedDraftStatus = "in_progress"
	LenientCatalogFeedDraftStatusCompleted  LenientCatalogFeedDraftStatus = "completed"
	LenientCatalogFeedDraftStatusCancelled  LenientCatalogFeedDraftStatus = "cancelled"
)

// LenientCatalogFeedDraft is a lenient catalog feed draft as the catalog feed team keeps it.
type LenientCatalogFeedDraft struct {
	Code      string
	Name      string
	VendorID  string
	Active    bool
	SKU       string
	ExpiresAt int
	Source    string
	Status    LenientCatalogFeedDraftStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LenientCatalogFeedDraft) IsTerminal() bool {
	switch l.Status {
	case LenientCatalogFeedDraftStatusCancelled:
		return true
	}
	return false
}

func (l *LenientCatalogFeedDraft) CanMoveTo(next LenientCatalogFeedDraftStatus) bool {
	switch l.Status {
	case LenientCatalogFeedDraftStatusPlanned:
		switch next {
		case LenientCatalogFeedDraftStatusCompleted:
			return true
		}
		return false
	case LenientCatalogFeedDraftStatusScheduled:
		return next == LenientCatalogFeedDraftStatusCompleted
	case LenientCatalogFeedDraftStatusInProgress:
		switch next {
		case LenientCatalogFeedDraftStatusCompleted, LenientCatalogFeedDraftStatusCancelled:
			return true
		}
		return false
	case LenientCatalogFeedDraftStatusCompleted:
		return next == LenientCatalogFeedDraftStatusCancelled
	}
	return false
}

func (l *LenientCatalogFeedDraft) MoveTo(next LenientCatalogFeedDraftStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("lenient catalog feed draft %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	l.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (l *LenientCatalogFeedDraft) Label() string {
	return fmt.Sprintf("%v (%v)", l.Code, l.Name)
}

func (l *LenientCatalogFeedDraft) MeasuredValue() float64 {
	return float64(l.ExpiresAt)
}

func (l *LenientCatalogFeedDraft) Copy() *LenientCatalogFeedDraft {
	return &LenientCatalogFeedDraft{
		Code:      l.Code,
		Name:      l.Name,
		VendorID:  l.VendorID,
		Active:    l.Active,
		SKU:       l.SKU,
		ExpiresAt: l.ExpiresAt,
		Source:    l.Source,
		Status:    l.Status,
	}
}

func (l *LenientCatalogFeedDraft) GroupKey() string {
	return text.Normalize(l.Source)
}

// NewLenientCatalogFeedDraft starts a lenient catalog feed draft in status planned.
func NewLenientCatalogFeedDraft(code string, name string) *LenientCatalogFeedDraft {
	return &LenientCatalogFeedDraft{
		Code:      code,
		Name:      name,
		VendorID:  "",
		Active:    false,
		SKU:       "",
		ExpiresAt: 0,
		Source:    "",
		Status:    LenientCatalogFeedDraftStatusPlanned,
	}
}

// LenientCatalogFeedDraftRule is a rule a lenient catalog feed draft must pass. Check returns its problems,
// or none.
type LenientCatalogFeedDraftRule interface {
	Check(item *LenientCatalogFeedDraft) []string
}

type LenientCatalogFeedDraftVendorIDLengthRule struct {
	MaxLength int
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftVendorIDLengthRule)(nil)

func (l *LenientCatalogFeedDraftVendorIDLengthRule) Check(item *LenientCatalogFeedDraft) []string {
	size := len(item.VendorID)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LenientCatalogFeedDraftRequiredNameRule struct {
	Message string
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftRequiredNameRule)(nil)

func (l *LenientCatalogFeedDraftRequiredNameRule) Check(item *LenientCatalogFeedDraft) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedDraftRequiredCodeRule struct {
	Message string
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftRequiredCodeRule)(nil)

func (l *LenientCatalogFeedDraftRequiredCodeRule) Check(item *LenientCatalogFeedDraft) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedDraftRequiredVendorIDRule struct {
	Message string
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftRequiredVendorIDRule)(nil)

func (l *LenientCatalogFeedDraftRequiredVendorIDRule) Check(item *LenientCatalogFeedDraft) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedDraftRequiredSKURule struct {
	Message string
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftRequiredSKURule)(nil)

func (l *LenientCatalogFeedDraftRequiredSKURule) Check(item *LenientCatalogFeedDraft) []string {
	if strings.TrimSpace(item.SKU) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LenientCatalogFeedDraftAllowedNameRule struct {
	Allowed []string
}

var _ LenientCatalogFeedDraftRule = (*LenientCatalogFeedDraftAllowedNameRule)(nil)

func (l *LenientCatalogFeedDraftAllowedNameRule) Check(item *LenientCatalogFeedDraft) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is below minimum", item.Name)}
	}
	return []string{}
}

// LenientCatalogFeedDraftValidator runs every rule of a lenient catalog feed draft.
type LenientCatalogFeedDraftValidator struct {
	Rules []LenientCatalogFeedDraftRule
}

func (l *LenientCatalogFeedDraftValidator) Validate(item *LenientCatalogFeedDraft) []string {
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

func (l *LenientCatalogFeedDraftValidator) RequireValid(item *LenientCatalogFeedDraft) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LenientCatalogFeedDraftValidator) ValidateAll(items []*LenientCatalogFeedDraft) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLenientCatalogFeedDraftValidator() *LenientCatalogFeedDraftValidator {
	return &LenientCatalogFeedDraftValidator{
		Rules: []LenientCatalogFeedDraftRule{
			&LenientCatalogFeedDraftVendorIDLengthRule{MaxLength: 86400},
			&LenientCatalogFeedDraftRequiredNameRule{Message: "lenient catalog feed draft needs a value"},
			&LenientCatalogFeedDraftRequiredCodeRule{Message: "lenient catalog feed draft needs an entry"},
			&LenientCatalogFeedDraftRequiredVendorIDRule{Message: "lenient catalog feed draft needs an entry"},
			&LenientCatalogFeedDraftRequiredSKURule{Message: "lenient catalog feed draft needs a value"},
			&LenientCatalogFeedDraftAllowedNameRule{Allowed: []string{"rolling", "batched"}},
		},
	}
}

// LenientCatalogFeedDraftAdjuster is one step of the lenient catalog feed draft calculation.
type LenientCatalogFeedDraftAdjuster interface {
	Describe() string
	Adjust(item *LenientCatalogFeedDraft, value float64) float64
}

type LenientCatalogFeedDraftExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ LenientCatalogFeedDraftAdjuster = (*LenientCatalogFeedDraftExpiresAtOffsetAdjuster)(nil)

func (l *LenientCatalogFeedDraftExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", l.Weight)
}

func (l *LenientCatalogFeedDraftExpiresAtOffsetAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	return value + float64(item.ExpiresAt)*l.Weight
}

type FlaggedLenientCatalogFeedDraftAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LenientCatalogFeedDraftAdjuster = (*FlaggedLenientCatalogFeedDraftAdjuster)(nil)

func (f *FlaggedLenientCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLenientCatalogFeedDraftAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapLenientCatalogFeedDraftAdjuster struct {
	Cap float64
}

var _ LenientCatalogFeedDraftAdjuster = (*CapLenientCatalogFeedDraftAdjuster)(nil)

func (c *CapLenientCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapLenientCatalogFeedDraftAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	return min(value, c.Cap)
}

type SourceLenientCatalogFeedDraftAdjuster struct {
	Factors map[string]float64
}

var _ LenientCatalogFeedDraftAdjuster = (*SourceLenientCatalogFeedDraftAdjuster)(nil)

func (s *SourceLenientCatalogFeedDraftAdjuster) Describe() string {
	return "by source"
}

func (s *SourceLenientCatalogFeedDraftAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentLenientCatalogFeedDraftAdjuster struct {
	Percent float64
}

var _ LenientCatalogFeedDraftAdjuster = (*PercentLenientCatalogFeedDraftAdjuster)(nil)

func (p *PercentLenientCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLenientCatalogFeedDraftAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLenientCatalogFeedDraftAdjuster struct {
	Step float64
}

var _ LenientCatalogFeedDraftAdjuster = (*RoundingLenientCatalogFeedDraftAdjuster)(nil)

func (r *RoundingLenientCatalogFeedDraftAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLenientCatalogFeedDraftAdjuster) Adjust(item *LenientCatalogFeedDraft, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// LenientCatalogFeedDraftEngine runs the lenient catalog feed draft steps in order and keeps a trace of each.
type LenientCatalogFeedDraftEngine struct {
	Steps   []LenientCatalogFeedDraftAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LenientCatalogFeedDraftEngine) Run(item *LenientCatalogFeedDraft) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LenientCatalogFeedDraftEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LenientCatalogFeedDraftEngine) EvaluateAll(items []*LenientCatalogFeedDraft) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Run(item)
	}
	return results
}

func DefaultLenientCatalogFeedDraftEngine(flagsValue *flags.Registry) *LenientCatalogFeedDraftEngine {
	return &LenientCatalogFeedDraftEngine{
		Steps: []LenientCatalogFeedDraftAdjuster{
			&LenientCatalogFeedDraftExpiresAtOffsetAdjuster{Weight: 0.74},
			&FlaggedLenientCatalogFeedDraftAdjuster{
				Flags:   flagsValue,
				Flag:    "lenient-catalog-feed-draft-strict",
				Percent: 7.5,
			},
			&CapLenientCatalogFeedDraftAdjuster{Cap: 49236.0},
			&SourceLenientCatalogFeedDraftAdjuster{Factors: map[string]float64{"online": 1.27, "east": 0.89}},
			&PercentLenientCatalogFeedDraftAdjuster{Percent: -7.2},
			&RoundingLenientCatalogFeedDraftAdjuster{Step: 0.25},
		},
		Trace:   []string{},
		Floor:   2.7,
		Ceiling: 20155.6,
	}
}

// LenientCatalogFeedDraftReport totals of lenient catalog feed drafts by source.
type LenientCatalogFeedDraftReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LenientCatalogFeedDraftReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LenientCatalogFeedDraftReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"source", "count", "total", "share"})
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

func BuildLenientCatalogFeedDraftReport(title string, items []*LenientCatalogFeedDraft, clockValue clock.Clock) *LenientCatalogFeedDraftReport {
	groups := collections.GroupBy(items, func(entry *LenientCatalogFeedDraft) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LenientCatalogFeedDraft) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LenientCatalogFeedDraftReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LenientCatalogFeedDraftBudgetFit counts how many amounts fit in a budget of 75114.0, in order.
func LenientCatalogFeedDraftBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 75114.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LenientCatalogFeedDraftWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyLenientCatalogFeedDraft names the band a lenient catalog feed draft score falls in.
func ClassifyLenientCatalogFeedDraft(score float64) string {
	if score < 2.2 {
		return "minimal"
	}
	if score < 71.7 {
		return "ok"
	}
	if score < 75.9 {
		return "medium"
	}
	if score < 85.8 {
		return "critical"
	}
	return "watch"
}

// NormalizeLenientCatalogFeedDraftCode puts a lenient catalog feed draft code in its canonical LCFD- form.
func NormalizeLenientCatalogFeedDraftCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "LCFD-") {
		return clean
	}
	return fmt.Sprintf("LCFD-%v", strings.ReplaceAll(clean, " ", "-"))
}
