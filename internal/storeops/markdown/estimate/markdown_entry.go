package estimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownEntryStatus where a markdown entry is in its life cycle.
type MarkdownEntryStatus string

const (
	MarkdownEntryStatusOpen     MarkdownEntryStatus = "open"
	MarkdownEntryStatusInReview MarkdownEntryStatus = "in_review"
	MarkdownEntryStatusResolved MarkdownEntryStatus = "resolved"
	MarkdownEntryStatusReopened MarkdownEntryStatus = "reopened"
	MarkdownEntryStatusArchived MarkdownEntryStatus = "archived"
)

// MarkdownEntry is a markdown entry. Its code is unique within a tenant.
type MarkdownEntry struct {
	Code      string
	Label     string
	Revision  int
	UnitPrice float64
	Attempts  int
	Pinned    bool
	UpdatedAt int
	Checksum  string
	Status    MarkdownEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownEntry) IsTerminal() bool {
	switch m.Status {
	case MarkdownEntryStatusArchived:
		return true
	}
	return false
}

func (m *MarkdownEntry) CanMoveTo(next MarkdownEntryStatus) bool {
	switch m.Status {
	case MarkdownEntryStatusOpen:
		switch next {
		case MarkdownEntryStatusArchived:
			return true
		}
		return false
	case MarkdownEntryStatusInReview:
		switch next {
		case MarkdownEntryStatusReopened:
			return true
		}
		return false
	case MarkdownEntryStatusResolved:
		return next == MarkdownEntryStatusArchived
	case MarkdownEntryStatusReopened:
		switch next {
		case MarkdownEntryStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownEntry) MoveTo(next MarkdownEntryStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown entry %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.UpdatedAt = int(time.Now().Unix())
	m.Revision += 1
	return nil
}

func (m *MarkdownEntry) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", m.Code, m.Label)
}

func (m *MarkdownEntry) NetLoad() float64 {
	return math.Round(float64(m.Revision)*float64(m.Attempts)*100) / 100
}

func (m *MarkdownEntry) Copy() *MarkdownEntry {
	return &MarkdownEntry{
		Code:      m.Code,
		Label:     m.Label,
		Revision:  m.Revision,
		UnitPrice: m.UnitPrice,
		Attempts:  m.Attempts,
		Pinned:    m.Pinned,
		UpdatedAt: m.UpdatedAt,
		Checksum:  m.Checksum,
		Status:    m.Status,
	}
}

func (m *MarkdownEntry) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewMarkdownEntry starts a markdown entry in status open.
func NewMarkdownEntry(code string, label string) *MarkdownEntry {
	return &MarkdownEntry{
		Code:      code,
		Label:     label,
		Revision:  0,
		UnitPrice: 0.0,
		Attempts:  0,
		Pinned:    false,
		UpdatedAt: 0,
		Checksum:  "",
		Status:    MarkdownEntryStatusOpen,
	}
}

// MarkdownEntryRule is a rule a markdown entry must pass. Check returns its problems, or none.
type MarkdownEntryRule interface {
	Check(item *MarkdownEntry) []string
}

type MarkdownEntryUpdatedAtRangeRule struct {
	Min int
	Max int
}

var _ MarkdownEntryRule = (*MarkdownEntryUpdatedAtRangeRule)(nil)

func (m *MarkdownEntryUpdatedAtRangeRule) Check(item *MarkdownEntry) []string {
	value := item.UpdatedAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("updated at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("updated at %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownEntryCodePrefixRule struct {
	Prefix string
}

var _ MarkdownEntryRule = (*MarkdownEntryCodePrefixRule)(nil)

func (m *MarkdownEntryCodePrefixRule) Check(item *MarkdownEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownEntryRequiredCodeRule struct {
	Message string
}

var _ MarkdownEntryRule = (*MarkdownEntryRequiredCodeRule)(nil)

func (m *MarkdownEntryRequiredCodeRule) Check(item *MarkdownEntry) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{m.Message}
	}
	return []string{}
}

// MarkdownEntryValidator runs every rule of a markdown entry.
type MarkdownEntryValidator struct {
	Rules []MarkdownEntryRule
}

func (m *MarkdownEntryValidator) Validate(item *MarkdownEntry) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *MarkdownEntryValidator) RequireValid(item *MarkdownEntry) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownEntryValidator) ValidateAll(items []*MarkdownEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownEntryValidator() *MarkdownEntryValidator {
	return &MarkdownEntryValidator{
		Rules: []MarkdownEntryRule{
			&MarkdownEntryUpdatedAtRangeRule{Min: 120, Max: 1000},
			&MarkdownEntryCodePrefixRule{Prefix: "REF"},
			&MarkdownEntryRequiredCodeRule{Message: "markdown entry needs this field"},
		},
	}
}

// MarkdownEntryModifier is one step of the markdown entry calculation.
type MarkdownEntryModifier interface {
	Describe() string
	Adjust(item *MarkdownEntry, value float64) float64
}

type RoundingMarkdownEntryAdjuster struct {
	Step float64
}

var _ MarkdownEntryModifier = (*RoundingMarkdownEntryAdjuster)(nil)

func (r *RoundingMarkdownEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownEntryAdjuster) Adjust(item *MarkdownEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedMarkdownEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownEntryModifier = (*FlaggedMarkdownEntryAdjuster)(nil)

func (f *FlaggedMarkdownEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownEntryAdjuster) Adjust(item *MarkdownEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MarkdownEntryRevisionOffsetAdjuster struct {
	Weight float64
}

var _ MarkdownEntryModifier = (*MarkdownEntryRevisionOffsetAdjuster)(nil)

func (m *MarkdownEntryRevisionOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus revision times %v", m.Weight)
}

func (m *MarkdownEntryRevisionOffsetAdjuster) Adjust(item *MarkdownEntry, value float64) float64 {
	return value + float64(item.Revision)*m.Weight
}

type CapMarkdownEntryAdjuster struct {
	Cap float64
}

var _ MarkdownEntryModifier = (*CapMarkdownEntryAdjuster)(nil)

func (c *CapMarkdownEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownEntryAdjuster) Adjust(item *MarkdownEntry, value float64) float64 {
	return min(value, c.Cap)
}

type PercentMarkdownEntryAdjuster struct {
	Percent float64
}

var _ MarkdownEntryModifier = (*PercentMarkdownEntryAdjuster)(nil)

func (p *PercentMarkdownEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownEntryAdjuster) Adjust(item *MarkdownEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// MarkdownEntryEngine runs the markdown entry steps in order and keeps a trace of each.
type MarkdownEntryEngine struct {
	Steps   []MarkdownEntryModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownEntryEngine) Run(item *MarkdownEntry) float64 {
	current := item.NetLoad()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *MarkdownEntryEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownEntryEngine) EvaluateAll(items []*MarkdownEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownEntryEngine(flagsValue *flags.Registry) *MarkdownEntryEngine {
	return &MarkdownEntryEngine{
		Steps: []MarkdownEntryModifier{
			&RoundingMarkdownEntryAdjuster{Step: 0.1},
			&FlaggedMarkdownEntryAdjuster{Flags: flagsValue, Flag: "markdown-entry-batched", Percent: 1.2},
			&MarkdownEntryRevisionOffsetAdjuster{Weight: 0.53},
			&CapMarkdownEntryAdjuster{Cap: 37249.0},
			&PercentMarkdownEntryAdjuster{Percent: 4.7},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 38578.0,
	}
}

// MarkdownEntryView how screens and exports show a markdown entry.
type MarkdownEntryView struct {
	Code          string
	LabelText     string
	Revision      string
	UnitPriceText string
	AttemptsText  string
	Pinned        string
	UpdatedAt     string
	Checksum      string
	StatusLabel   string
}

func ToMarkdownEntryView(item *MarkdownEntry) *MarkdownEntryView {
	return &MarkdownEntryView{
		Code:          text.Truncate(item.Code, 40),
		LabelText:     text.Truncate(item.Label, 40),
		Revision:      strconv.Itoa(item.Revision),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		AttemptsText:  strconv.Itoa(item.Attempts),
		Pinned:        fmt.Sprintf("%v", item.Pinned),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		Checksum:      item.Checksum,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToMarkdownEntryViews(items []*MarkdownEntry) []*MarkdownEntryView {
	views := []*MarkdownEntryView{}
	for _, item := range items {
		views = append(views, ToMarkdownEntryView(item))
	}
	return views
}

func SumMarkdownEntryView(view *MarkdownEntryView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.Revision)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPriceText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return float64(parsedRevision) + parsedUnitPrice + float64(parsedAttempts), nil
}

// MarkdownEntryReport totals of markdown entries by label.
type MarkdownEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *MarkdownEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *MarkdownEntryReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildMarkdownEntryReport(title string, items []*MarkdownEntry, clockValue clock.Clock) *MarkdownEntryReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetLoad()
		counts[key] += 1
	}
	return &MarkdownEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// NormalizeMarkdownEntryCode puts a markdown entry code in its canonical ME- form.
func NormalizeMarkdownEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "ME-") {
		return clean
	}
	return fmt.Sprintf("ME-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeMarkdownEntry runs the default retry policy against a probe that succeeds late.
func ProbeMarkdownEntry() int {
	policy := retry.DefaultPolicy("markdown-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeMarkdownEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
