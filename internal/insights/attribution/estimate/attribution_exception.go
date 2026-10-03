package estimate

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// AttributionExceptionStatus where a attribution exception is in its life cycle.
type AttributionExceptionStatus string

const (
	AttributionExceptionStatusPlanned    AttributionExceptionStatus = "planned"
	AttributionExceptionStatusScheduled  AttributionExceptionStatus = "scheduled"
	AttributionExceptionStatusInProgress AttributionExceptionStatus = "in_progress"
	AttributionExceptionStatusCompleted  AttributionExceptionStatus = "completed"
	AttributionExceptionStatusCancelled  AttributionExceptionStatus = "cancelled"
)

// AttributionException is one attribution exception, with what the planners need to act on it.
type AttributionException struct {
	Code       string
	Label      string
	Name       string
	FloorValue float64
	TaxCode    string
	Status     AttributionExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AttributionException) IsTerminal() bool {
	switch a.Status {
	case AttributionExceptionStatusCancelled:
		return true
	}
	return false
}

func (a *AttributionException) CanMoveTo(next AttributionExceptionStatus) bool {
	switch a.Status {
	case AttributionExceptionStatusPlanned:
		return next == AttributionExceptionStatusCompleted
	case AttributionExceptionStatusScheduled:
		switch next {
		case AttributionExceptionStatusCompleted:
			return true
		}
		return false
	case AttributionExceptionStatusInProgress:
		switch next {
		case AttributionExceptionStatusCompleted, AttributionExceptionStatusCancelled:
			return true
		}
		return false
	case AttributionExceptionStatusCompleted:
		switch next {
		case AttributionExceptionStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (a *AttributionException) MoveTo(next AttributionExceptionStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("attribution exception %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AttributionException) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "attribution exception", a.Code)
}

func (a *AttributionException) MeasuredValue() float64 {
	return a.FloorValue
}

func (a *AttributionException) Copy() *AttributionException {
	return &AttributionException{
		Code:       a.Code,
		Label:      a.Label,
		Name:       a.Name,
		FloorValue: a.FloorValue,
		TaxCode:    a.TaxCode,
		Status:     a.Status,
	}
}

func (a *AttributionException) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAttributionException starts a attribution exception in status planned.
func NewAttributionException(code string, label string) *AttributionException {
	return &AttributionException{
		Code:       code,
		Label:      label,
		Name:       "",
		FloorValue: 0.0,
		TaxCode:    "",
		Status:     AttributionExceptionStatusPlanned,
	}
}

// AttributionExceptionRule is a rule a attribution exception must pass. Check returns its problems, or none.
type AttributionExceptionRule interface {
	Check(item *AttributionException) []string
}

type AttributionExceptionRequiredTaxCodeRule struct {
	Message string
}

var _ AttributionExceptionRule = (*AttributionExceptionRequiredTaxCodeRule)(nil)

func (a *AttributionExceptionRequiredTaxCodeRule) Check(item *AttributionException) []string {
	if strings.TrimSpace(item.TaxCode) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionExceptionAllowedLabelRule struct {
	Allowed []string
}

var _ AttributionExceptionRule = (*AttributionExceptionAllowedLabelRule)(nil)

func (a *AttributionExceptionAllowedLabelRule) Check(item *AttributionException) []string {
	if len(a.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(a.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is above maximum", item.Label)}
	}
	return []string{}
}

type AttributionExceptionRequiredNameRule struct {
	Message string
}

var _ AttributionExceptionRule = (*AttributionExceptionRequiredNameRule)(nil)

func (a *AttributionExceptionRequiredNameRule) Check(item *AttributionException) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{a.Message}
	}
	return []string{}
}

type AttributionExceptionTaxCodeLengthRule struct {
	MaxLength int
}

var _ AttributionExceptionRule = (*AttributionExceptionTaxCodeLengthRule)(nil)

func (a *AttributionExceptionTaxCodeLengthRule) Check(item *AttributionException) []string {
	size := len(item.TaxCode)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("tax code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AttributionExceptionRequiredLabelRule struct {
	Message string
}

var _ AttributionExceptionRule = (*AttributionExceptionRequiredLabelRule)(nil)

func (a *AttributionExceptionRequiredLabelRule) Check(item *AttributionException) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{a.Message}
	}
	return []string{}
}

// AttributionExceptionValidator runs every rule of a attribution exception.
type AttributionExceptionValidator struct {
	Rules []AttributionExceptionRule
}

func (a *AttributionExceptionValidator) Validate(item *AttributionException) []string {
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

func (a *AttributionExceptionValidator) RequireValid(item *AttributionException) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AttributionExceptionValidator) ValidateAll(items []*AttributionException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAttributionExceptionValidator() *AttributionExceptionValidator {
	return &AttributionExceptionValidator{
		Rules: []AttributionExceptionRule{
			&AttributionExceptionRequiredTaxCodeRule{Message: "attribution exception needs an entry"},
			&AttributionExceptionAllowedLabelRule{Allowed: []string{"rolling"}},
			&AttributionExceptionRequiredNameRule{Message: "attribution exception needs an entry"},
			&AttributionExceptionTaxCodeLengthRule{MaxLength: 32},
			&AttributionExceptionRequiredLabelRule{Message: "attribution exception needs this field"},
		},
	}
}

// AttributionExceptionStore keeps attribution exceptions by code.
type AttributionExceptionStore interface {
	Find(code string) (*AttributionException, bool)
	Save(item *AttributionException)
	Remove(code string) bool
	List() []*AttributionException
}

// MemoryAttributionExceptionStore keeps records in memory, in the order they were first saved.
type MemoryAttributionExceptionStore struct {
	Items map[string]*AttributionException
	Order []string
}

var _ AttributionExceptionStore = (*MemoryAttributionExceptionStore)(nil)

func (m *MemoryAttributionExceptionStore) Find(code string) (*AttributionException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAttributionExceptionStore) Save(item *AttributionException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAttributionExceptionStore) Remove(code string) bool {
	if _, ok := m.Items[code]; !ok {
		return false
	}
	delete(m.Items, code)
	kept := []string{}
	for _, existing := range m.Order {
		if existing != code {
			kept = append(kept, existing)
		}
	}
	m.Order = kept
	return true
}

func (m *MemoryAttributionExceptionStore) List() []*AttributionException {
	out := []*AttributionException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAttributionExceptionStore() AttributionExceptionStore {
	return &MemoryAttributionExceptionStore{Items: map[string]*AttributionException{}, Order: []string{}}
}

// CachedAttributionExceptionStore serves reads from a short-lived cache in front of another store.
type CachedAttributionExceptionStore struct {
	Inner  AttributionExceptionStore
	Cache  *cache.TTLCache[*AttributionException]
	Hits   int
	Misses int
}

var _ AttributionExceptionStore = (*CachedAttributionExceptionStore)(nil)

func (c *CachedAttributionExceptionStore) Find(code string) (*AttributionException, bool) {
	hit, ok := c.Cache.Get(code)
	if !ok {
		c.Misses += 1
		found, ok := c.Inner.Find(code)
		if !ok {
			return nil, false
		}
		c.Cache.Put(code, found)
		return found, true
	}
	c.Hits += 1
	return hit, true
}

func (c *CachedAttributionExceptionStore) Save(item *AttributionException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAttributionExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAttributionExceptionStore) List() []*AttributionException {
	return c.Inner.List()
}

func NewCachedAttributionExceptionStore(inner AttributionExceptionStore, ttl int, clockValue clock.Clock) AttributionExceptionStore {
	return &CachedAttributionExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AttributionException](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AttributionExceptionQuery selects attribution exceptions. Empty fields match all.
type AttributionExceptionQuery struct {
	Label         string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (a *AttributionExceptionQuery) Matches(item *AttributionException) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.FloorValue < a.MinFloorValue {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AttributionExceptionQuery) Apply(items []*AttributionException) []*AttributionException {
	matched := collections.Filter(items, func(candidate *AttributionException) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAttributionExceptions(store AttributionExceptionStore, query *AttributionExceptionQuery) []*AttributionException {
	return query.Apply(store.List())
}

// AttributionExceptionModifier is one step of the attribution exception calculation.
type AttributionExceptionModifier interface {
	Describe() string
	Adjust(item *AttributionException, value float64) float64
}

type LabelAttributionExceptionAdjuster struct {
	Factors map[string]float64
}

var _ AttributionExceptionModifier = (*LabelAttributionExceptionAdjuster)(nil)

func (l *LabelAttributionExceptionAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAttributionExceptionAdjuster) Adjust(item *AttributionException, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentAttributionExceptionAdjuster struct {
	Percent float64
}

var _ AttributionExceptionModifier = (*PercentAttributionExceptionAdjuster)(nil)

func (p *PercentAttributionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAttributionExceptionAdjuster) Adjust(item *AttributionException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingAttributionExceptionAdjuster struct {
	Step float64
}

var _ AttributionExceptionModifier = (*RoundingAttributionExceptionAdjuster)(nil)

func (r *RoundingAttributionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingAttributionExceptionAdjuster) Adjust(item *AttributionException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedAttributionExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ AttributionExceptionModifier = (*FlaggedAttributionExceptionAdjuster)(nil)

func (f *FlaggedAttributionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedAttributionExceptionAdjuster) Adjust(item *AttributionException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumAttributionExceptionAdjuster struct {
	Minimum float64
}

var _ AttributionExceptionModifier = (*MinimumAttributionExceptionAdjuster)(nil)

func (m *MinimumAttributionExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumAttributionExceptionAdjuster) Adjust(item *AttributionException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// AttributionExceptionEngine runs the attribution exception steps in order and keeps a trace of each.
type AttributionExceptionEngine struct {
	Steps   []AttributionExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AttributionExceptionEngine) Evaluate(item *AttributionException) float64 {
	current := item.MeasuredValue()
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

func (a *AttributionExceptionEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AttributionExceptionEngine) EvaluateAll(items []*AttributionException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Evaluate(item)
	}
	return results
}

func DefaultAttributionExceptionEngine(flagsValue *flags.Registry) *AttributionExceptionEngine {
	return &AttributionExceptionEngine{
		Steps: []AttributionExceptionModifier{
			&LabelAttributionExceptionAdjuster{Factors: map[string]float64{"west": 1.24, "online": 1.02}},
			&PercentAttributionExceptionAdjuster{Percent: 14.9},
			&RoundingAttributionExceptionAdjuster{Step: 0.25},
			&FlaggedAttributionExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "attribution-exception-lenient",
				Percent: 3.4,
			},
			&MinimumAttributionExceptionAdjuster{Minimum: 11.6},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 82461.2,
	}
}

// AttributionExceptionReport totals of attribution exceptions by label.
type AttributionExceptionReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (a *AttributionExceptionReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(a.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return a.Totals[key] })
	return collections.Take(ranked, count)
}

func (a *AttributionExceptionReport) Render() string {
	tableValue := table.NewTable(a.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(a.Totals)) {
		total := a.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(a.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildAttributionExceptionReport(title string, items []*AttributionException, clockValue clock.Clock) *AttributionExceptionReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &AttributionExceptionReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ClassifyAttributionException names the band a attribution exception score falls in.
func ClassifyAttributionException(score float64) string {
	if score < 6.1 {
		return "minimal"
	}
	if score < 35.8 {
		return "watch"
	}
	return "high"
}

// NormalizeAttributionExceptionCode puts a attribution exception code in its canonical AE- form.
func NormalizeAttributionExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AE-") {
		return clean
	}
	return fmt.Sprintf("AE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeAttributionExceptionLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func AttributionExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
