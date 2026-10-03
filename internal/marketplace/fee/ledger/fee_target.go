package ledger

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeTargetStatus where a fee target is in its life cycle.
type FeeTargetStatus string

const (
	FeeTargetStatusRequested FeeTargetStatus = "requested"
	FeeTargetStatusGranted   FeeTargetStatus = "granted"
	FeeTargetStatusRevoked   FeeTargetStatus = "revoked"
	FeeTargetStatusExpired   FeeTargetStatus = "expired"
)

// FeeTarget is one fee target, with what the planners need to act on it.
type FeeTarget struct {
	Code    string
	Label   string
	EndsAt  int
	Ceiling float64
	Budget  float64
	Status  FeeTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeTarget) IsTerminal() bool {
	switch f.Status {
	case FeeTargetStatusExpired:
		return true
	}
	return false
}

func (f *FeeTarget) CanMoveTo(next FeeTargetStatus) bool {
	switch f.Status {
	case FeeTargetStatusRequested:
		return next == FeeTargetStatusRevoked || next == FeeTargetStatusExpired
	case FeeTargetStatusGranted:
		return next == FeeTargetStatusExpired
	case FeeTargetStatusRevoked:
		return next == FeeTargetStatusExpired
	}
	return false
}

func (f *FeeTarget) MoveTo(next FeeTargetStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee target %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.EndsAt = int(time.Now().Unix())
	return nil
}

func (f *FeeTarget) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Label)
}

func (f *FeeTarget) NetLoad() float64 {
	return math.Round((f.Ceiling-f.Budget)*100) / 100
}

func (f *FeeTarget) Copy() *FeeTarget {
	return &FeeTarget{
		Code:    f.Code,
		Label:   f.Label,
		EndsAt:  f.EndsAt,
		Ceiling: f.Ceiling,
		Budget:  f.Budget,
		Status:  f.Status,
	}
}

func (f *FeeTarget) GroupKey() string {
	return text.Normalize(f.Label)
}

// NewFeeTarget starts a fee target in status requested.
func NewFeeTarget(code string, label string) *FeeTarget {
	return &FeeTarget{
		Code:    code,
		Label:   label,
		EndsAt:  0,
		Ceiling: 0.0,
		Budget:  0.0,
		Status:  FeeTargetStatusRequested,
	}
}

// FeeTargetRule is a rule a fee target must pass. Check returns its problems, or none.
type FeeTargetRule interface {
	Check(item *FeeTarget) []string
}

type FeeTargetEndsAtRangeRule struct {
	Min int
	Max int
}

var _ FeeTargetRule = (*FeeTargetEndsAtRangeRule)(nil)

func (f *FeeTargetEndsAtRangeRule) Check(item *FeeTarget) []string {
	value := item.EndsAt
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, f.Max))
	}
	return problems
}

type FeeTargetRequiredCodeRule struct {
	Message string
}

var _ FeeTargetRule = (*FeeTargetRequiredCodeRule)(nil)

func (f *FeeTargetRequiredCodeRule) Check(item *FeeTarget) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeTargetCodePrefixRule struct {
	Prefix string
}

var _ FeeTargetRule = (*FeeTargetCodePrefixRule)(nil)

func (f *FeeTargetCodePrefixRule) Check(item *FeeTarget) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FeeTargetRequiredLabelRule struct {
	Message string
}

var _ FeeTargetRule = (*FeeTargetRequiredLabelRule)(nil)

func (f *FeeTargetRequiredLabelRule) Check(item *FeeTarget) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeTargetCodeLengthRule struct {
	MaxLength int
}

var _ FeeTargetRule = (*FeeTargetCodeLengthRule)(nil)

func (f *FeeTargetCodeLengthRule) Check(item *FeeTarget) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeTargetLabelLengthRule struct {
	MaxLength int
}

var _ FeeTargetRule = (*FeeTargetLabelLengthRule)(nil)

func (f *FeeTargetLabelLengthRule) Check(item *FeeTarget) []string {
	size := len(item.Label)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

// FeeTargetValidator runs every rule of a fee target.
type FeeTargetValidator struct {
	Rules []FeeTargetRule
}

func (f *FeeTargetValidator) Validate(item *FeeTarget) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FeeTargetValidator) RequireValid(item *FeeTarget) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeTargetValidator) ValidateAll(items []*FeeTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeTargetValidator() *FeeTargetValidator {
	return &FeeTargetValidator{
		Rules: []FeeTargetRule{
			&FeeTargetEndsAtRangeRule{Min: 64, Max: 80},
			&FeeTargetRequiredCodeRule{Message: "fee target needs this field"},
			&FeeTargetCodePrefixRule{Prefix: "ACM"},
			&FeeTargetRequiredLabelRule{Message: "fee target needs a value"},
			&FeeTargetCodeLengthRule{MaxLength: 120},
			&FeeTargetLabelLengthRule{MaxLength: 3600},
		},
	}
}

// FeeTargetStore keeps fee targets by code.
type FeeTargetStore interface {
	Find(code string) (*FeeTarget, bool)
	Save(item *FeeTarget)
	Remove(code string) bool
	List() []*FeeTarget
}

// MemoryFeeTargetStore keeps records in memory, in the order they were first saved.
type MemoryFeeTargetStore struct {
	Items map[string]*FeeTarget
	Order []string
}

var _ FeeTargetStore = (*MemoryFeeTargetStore)(nil)

func (m *MemoryFeeTargetStore) Find(code string) (*FeeTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeTargetStore) Save(item *FeeTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeTargetStore) Remove(code string) bool {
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

func (m *MemoryFeeTargetStore) List() []*FeeTarget {
	out := []*FeeTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeTargetStore() FeeTargetStore {
	return &MemoryFeeTargetStore{Items: map[string]*FeeTarget{}, Order: []string{}}
}

// CachedFeeTargetStore serves reads from a short-lived cache in front of another store.
type CachedFeeTargetStore struct {
	Inner  FeeTargetStore
	Cache  *cache.TTLCache[*FeeTarget]
	Hits   int
	Misses int
}

var _ FeeTargetStore = (*CachedFeeTargetStore)(nil)

func (c *CachedFeeTargetStore) Find(code string) (*FeeTarget, bool) {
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

func (c *CachedFeeTargetStore) Save(item *FeeTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeTargetStore) List() []*FeeTarget {
	return c.Inner.List()
}

func NewCachedFeeTargetStore(inner FeeTargetStore, ttl int, clockValue clock.Clock) FeeTargetStore {
	return &CachedFeeTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeTarget](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeTargetQuery selects fee targets. Empty fields match all.
type FeeTargetQuery struct {
	Label     string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (f *FeeTargetQuery) Matches(item *FeeTarget) bool {
	if f.Label != "" && text.Normalize(item.Label) != text.Normalize(f.Label) {
		return false
	}
	if item.Budget < f.MinBudget {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeTargetQuery) Apply(items []*FeeTarget) []*FeeTarget {
	matched := collections.Filter(items, func(candidate *FeeTarget) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeTargets(store FeeTargetStore, query *FeeTargetQuery) []*FeeTarget {
	return query.Apply(store.List())
}

// FeeTargetView how screens and exports show a fee target.
type FeeTargetView struct {
	Code        string
	Label       string
	EndsAt      string
	Ceiling     string
	Budget      string
	StatusLabel string
}

func ToFeeTargetView(item *FeeTarget) *FeeTargetView {
	return &FeeTargetView{
		Code:        item.Code,
		Label:       text.Truncate(item.Label, 80),
		EndsAt:      strconv.Itoa(item.EndsAt),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeTargetViews(items []*FeeTarget) []*FeeTargetView {
	views := []*FeeTargetView{}
	for _, item := range items {
		views = append(views, ToFeeTargetView(item))
	}
	return views
}

func SumFeeTargetView(view *FeeTargetView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return float64(parsedEndsAt) + parsedCeiling + parsedBudget, nil
}

// FeeTargetReport totals of fee targets by label.
type FeeTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeTargetReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(f.Totals)) {
		total := f.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(f.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildFeeTargetReport(title string, items []*FeeTarget, clockValue clock.Clock) *FeeTargetReport {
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
	return &FeeTargetReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// FeeTargetBudgetFit counts how many amounts fit in a budget of 60450.0, in order.
func FeeTargetBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 60450.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyFeeTarget names the band a fee target score falls in.
func ClassifyFeeTarget(score float64) string {
	if score < 14.5 {
		return "minimal"
	}
	if score < 64.2 {
		return "elevated"
	}
	if score < 71.7 {
		return "critical"
	}
	return "watch"
}

func FeeTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}
