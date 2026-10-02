package assignment

import (
	"fmt"
	"maps"
	"math"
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

// LegacyRangeReviewDigestStatus where a legacy range review digest is in its life cycle.
type LegacyRangeReviewDigestStatus string

const (
	LegacyRangeReviewDigestStatusProposed  LegacyRangeReviewDigestStatus = "proposed"
	LegacyRangeReviewDigestStatusApproved  LegacyRangeReviewDigestStatus = "approved"
	LegacyRangeReviewDigestStatusRejected  LegacyRangeReviewDigestStatus = "rejected"
	LegacyRangeReviewDigestStatusWithdrawn LegacyRangeReviewDigestStatus = "withdrawn"
)

// LegacyRangeReviewDigest is a legacy range review digest as the range review team keeps it.
type LegacyRangeReviewDigest struct {
	Code    string
	Name    string
	Country string
	Aisle   string
	Title   string
	Amount  float64
	Status  LegacyRangeReviewDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (l *LegacyRangeReviewDigest) IsTerminal() bool {
	switch l.Status {
	case LegacyRangeReviewDigestStatusWithdrawn:
		return true
	}
	return false
}

func (l *LegacyRangeReviewDigest) CanMoveTo(next LegacyRangeReviewDigestStatus) bool {
	switch l.Status {
	case LegacyRangeReviewDigestStatusProposed:
		return next == LegacyRangeReviewDigestStatusApproved || next == LegacyRangeReviewDigestStatusWithdrawn
	case LegacyRangeReviewDigestStatusApproved:
		switch next {
		case LegacyRangeReviewDigestStatusRejected:
			return true
		}
		return false
	case LegacyRangeReviewDigestStatusRejected:
		return next == LegacyRangeReviewDigestStatusWithdrawn
	}
	return false
}

func (l *LegacyRangeReviewDigest) MoveTo(next LegacyRangeReviewDigestStatus) error {
	if !l.CanMoveTo(next) {
		return fmt.Errorf("legacy range review digest %v cannot move from %v to %v", l.Code, l.Status, next)
	}
	l.Status = next
	return nil
}

func (l *LegacyRangeReviewDigest) Label() string {
	return fmt.Sprintf("%v / %v", l.Code, l.Name)
}

func (l *LegacyRangeReviewDigest) MeasuredValue() float64 {
	return l.Amount
}

func (l *LegacyRangeReviewDigest) Copy() *LegacyRangeReviewDigest {
	return &LegacyRangeReviewDigest{
		Code:    l.Code,
		Name:    l.Name,
		Country: l.Country,
		Aisle:   l.Aisle,
		Title:   l.Title,
		Amount:  l.Amount,
		Status:  l.Status,
	}
}

func (l *LegacyRangeReviewDigest) GroupKey() string {
	return text.Normalize(l.Country)
}

// NewLegacyRangeReviewDigest starts a legacy range review digest in status proposed.
func NewLegacyRangeReviewDigest(code string, name string) *LegacyRangeReviewDigest {
	return &LegacyRangeReviewDigest{
		Code:    code,
		Name:    name,
		Country: "",
		Aisle:   "",
		Title:   "",
		Amount:  0.0,
		Status:  LegacyRangeReviewDigestStatusProposed,
	}
}

// LegacyRangeReviewDigestRule is a rule a legacy range review digest must pass. Check returns its problems,
// or none.
type LegacyRangeReviewDigestRule interface {
	Check(item *LegacyRangeReviewDigest) []string
}

type LegacyRangeReviewDigestCodePrefixRule struct {
	Prefix string
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestCodePrefixRule)(nil)

func (l *LegacyRangeReviewDigestCodePrefixRule) Check(item *LegacyRangeReviewDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(l.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", l.Prefix)}
	}
	return []string{}
}

type LegacyRangeReviewDigestNameLengthRule struct {
	MaxLength int
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestNameLengthRule)(nil)

func (l *LegacyRangeReviewDigestNameLengthRule) Check(item *LegacyRangeReviewDigest) []string {
	size := len(item.Name)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyRangeReviewDigestAllowedCodeRule struct {
	Allowed []string
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestAllowedCodeRule)(nil)

func (l *LegacyRangeReviewDigestAllowedCodeRule) Check(item *LegacyRangeReviewDigest) []string {
	if len(l.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(l.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is not allowed", item.Code)}
	}
	return []string{}
}

type LegacyRangeReviewDigestRequiredCodeRule struct {
	Message string
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestRequiredCodeRule)(nil)

func (l *LegacyRangeReviewDigestRequiredCodeRule) Check(item *LegacyRangeReviewDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{l.Message}
	}
	return []string{}
}

type LegacyRangeReviewDigestCountryLengthRule struct {
	MaxLength int
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestCountryLengthRule)(nil)

func (l *LegacyRangeReviewDigestCountryLengthRule) Check(item *LegacyRangeReviewDigest) []string {
	size := len(item.Country)
	if size > l.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, l.MaxLength)}
	}
	return []string{}
}

type LegacyRangeReviewDigestRequiredNameRule struct {
	Message string
}

var _ LegacyRangeReviewDigestRule = (*LegacyRangeReviewDigestRequiredNameRule)(nil)

func (l *LegacyRangeReviewDigestRequiredNameRule) Check(item *LegacyRangeReviewDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{l.Message}
	}
	return []string{}
}

// LegacyRangeReviewDigestValidator runs every rule of a legacy range review digest.
type LegacyRangeReviewDigestValidator struct {
	Rules []LegacyRangeReviewDigestRule
}

func (l *LegacyRangeReviewDigestValidator) Validate(item *LegacyRangeReviewDigest) []string {
	problems := []string{}
	for _, rule := range l.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (l *LegacyRangeReviewDigestValidator) RequireValid(item *LegacyRangeReviewDigest) error {
	problems := l.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (l *LegacyRangeReviewDigestValidator) ValidateAll(items []*LegacyRangeReviewDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := l.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultLegacyRangeReviewDigestValidator() *LegacyRangeReviewDigestValidator {
	return &LegacyRangeReviewDigestValidator{
		Rules: []LegacyRangeReviewDigestRule{
			&LegacyRangeReviewDigestCodePrefixRule{Prefix: "ACM"},
			&LegacyRangeReviewDigestNameLengthRule{MaxLength: 3600},
			&LegacyRangeReviewDigestAllowedCodeRule{Allowed: []string{"fallback", "weighted", "strict"}},
			&LegacyRangeReviewDigestRequiredCodeRule{Message: "legacy range review digest needs a value"},
			&LegacyRangeReviewDigestCountryLengthRule{MaxLength: 16},
			&LegacyRangeReviewDigestRequiredNameRule{Message: "legacy range review digest needs an entry"},
		},
	}
}

// LegacyRangeReviewDigestStore keeps legacy range review digests by code.
type LegacyRangeReviewDigestStore interface {
	Find(code string) (*LegacyRangeReviewDigest, bool)
	Save(item *LegacyRangeReviewDigest)
	Remove(code string) bool
	List() []*LegacyRangeReviewDigest
}

// MemoryLegacyRangeReviewDigestStore keeps records in memory, in the order they were first saved.
type MemoryLegacyRangeReviewDigestStore struct {
	Items map[string]*LegacyRangeReviewDigest
	Order []string
}

var _ LegacyRangeReviewDigestStore = (*MemoryLegacyRangeReviewDigestStore)(nil)

func (m *MemoryLegacyRangeReviewDigestStore) Find(code string) (*LegacyRangeReviewDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryLegacyRangeReviewDigestStore) Save(item *LegacyRangeReviewDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryLegacyRangeReviewDigestStore) Remove(code string) bool {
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

func (m *MemoryLegacyRangeReviewDigestStore) List() []*LegacyRangeReviewDigest {
	out := []*LegacyRangeReviewDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryLegacyRangeReviewDigestStore() LegacyRangeReviewDigestStore {
	return &MemoryLegacyRangeReviewDigestStore{Items: map[string]*LegacyRangeReviewDigest{}, Order: []string{}}
}

// CachedLegacyRangeReviewDigestStore serves reads from a short-lived cache in front of another store.
type CachedLegacyRangeReviewDigestStore struct {
	Inner  LegacyRangeReviewDigestStore
	Cache  *cache.TTLCache[*LegacyRangeReviewDigest]
	Hits   int
	Misses int
}

var _ LegacyRangeReviewDigestStore = (*CachedLegacyRangeReviewDigestStore)(nil)

func (c *CachedLegacyRangeReviewDigestStore) Find(code string) (*LegacyRangeReviewDigest, bool) {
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

func (c *CachedLegacyRangeReviewDigestStore) Save(item *LegacyRangeReviewDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedLegacyRangeReviewDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedLegacyRangeReviewDigestStore) List() []*LegacyRangeReviewDigest {
	return c.Inner.List()
}

func NewCachedLegacyRangeReviewDigestStore(inner LegacyRangeReviewDigestStore, ttl int, clockValue clock.Clock) LegacyRangeReviewDigestStore {
	return &CachedLegacyRangeReviewDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*LegacyRangeReviewDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// LegacyRangeReviewDigestQuery selects legacy range review digests. Empty fields match all.
type LegacyRangeReviewDigestQuery struct {
	Country   string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (l *LegacyRangeReviewDigestQuery) Matches(item *LegacyRangeReviewDigest) bool {
	if l.Country != "" && text.Normalize(item.Country) != text.Normalize(l.Country) {
		return false
	}
	if item.Amount < l.MinAmount {
		return false
	}
	if len(l.Statuses) > 0 && !slices.Contains(l.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (l *LegacyRangeReviewDigestQuery) Apply(items []*LegacyRangeReviewDigest) []*LegacyRangeReviewDigest {
	matched := collections.Filter(items, func(candidate *LegacyRangeReviewDigest) bool { return l.Matches(candidate) })
	if l.Limit > 0 && len(matched) > l.Limit {
		return collections.Take(matched, l.Limit)
	}
	return matched
}

func FindLegacyRangeReviewDigests(store LegacyRangeReviewDigestStore, query *LegacyRangeReviewDigestQuery) []*LegacyRangeReviewDigest {
	return query.Apply(store.List())
}

// LegacyRangeReviewDigestFactor is one step of the legacy range review digest calculation.
type LegacyRangeReviewDigestFactor interface {
	Describe() string
	Adjust(item *LegacyRangeReviewDigest, value float64) float64
}

type CountryLegacyRangeReviewDigestAdjuster struct {
	Factors map[string]float64
}

var _ LegacyRangeReviewDigestFactor = (*CountryLegacyRangeReviewDigestAdjuster)(nil)

func (c *CountryLegacyRangeReviewDigestAdjuster) Describe() string {
	return "by country"
}

func (c *CountryLegacyRangeReviewDigestAdjuster) Adjust(item *LegacyRangeReviewDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredLegacyRangeReviewDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ LegacyRangeReviewDigestFactor = (*TieredLegacyRangeReviewDigestAdjuster)(nil)

func (tlrrda *TieredLegacyRangeReviewDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tlrrda.Bounds))
}

func (tlrrda *TieredLegacyRangeReviewDigestAdjuster) Adjust(item *LegacyRangeReviewDigest, value float64) float64 {
	for index := range len(tlrrda.Bounds) {
		if value <= tlrrda.Bounds[index] && index < len(tlrrda.Rates) {
			return value * tlrrda.Rates[index]
		}
	}
	return value
}

type PercentLegacyRangeReviewDigestAdjuster struct {
	Percent float64
}

var _ LegacyRangeReviewDigestFactor = (*PercentLegacyRangeReviewDigestAdjuster)(nil)

func (p *PercentLegacyRangeReviewDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentLegacyRangeReviewDigestAdjuster) Adjust(item *LegacyRangeReviewDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingLegacyRangeReviewDigestAdjuster struct {
	Step float64
}

var _ LegacyRangeReviewDigestFactor = (*RoundingLegacyRangeReviewDigestAdjuster)(nil)

func (r *RoundingLegacyRangeReviewDigestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingLegacyRangeReviewDigestAdjuster) Adjust(item *LegacyRangeReviewDigest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedLegacyRangeReviewDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ LegacyRangeReviewDigestFactor = (*FlaggedLegacyRangeReviewDigestAdjuster)(nil)

func (f *FlaggedLegacyRangeReviewDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedLegacyRangeReviewDigestAdjuster) Adjust(item *LegacyRangeReviewDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// LegacyRangeReviewDigestEngine runs the legacy range review digest steps in order and keeps a trace of each.
type LegacyRangeReviewDigestEngine struct {
	Steps   []LegacyRangeReviewDigestFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (l *LegacyRangeReviewDigestEngine) Compute(item *LegacyRangeReviewDigest) float64 {
	current := item.MeasuredValue()
	l.Trace = []string{}
	for _, step := range l.Steps {
		next := step.Adjust(item, current)
		l.Trace = append(l.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, l.Floor, l.Ceiling)
}

func (l *LegacyRangeReviewDigestEngine) Explain() string {
	return strings.Join(l.Trace, "\n")
}

func (l *LegacyRangeReviewDigestEngine) EvaluateAll(items []*LegacyRangeReviewDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = l.Compute(item)
	}
	return results
}

func DefaultLegacyRangeReviewDigestEngine(flagsValue *flags.Registry) *LegacyRangeReviewDigestEngine {
	return &LegacyRangeReviewDigestEngine{
		Steps: []LegacyRangeReviewDigestFactor{
			&CountryLegacyRangeReviewDigestAdjuster{
				Factors: map[string]float64{"south": 1.14, "central": 1.38, "north": 0.99},
			},
			&TieredLegacyRangeReviewDigestAdjuster{
				Bounds: []float64{281.0, 640.0, 1767.0, 5368.0},
				Rates:  []float64{1.15, 1.01, 1.15, 1.1},
			},
			&PercentLegacyRangeReviewDigestAdjuster{Percent: 7.0},
			&RoundingLegacyRangeReviewDigestAdjuster{Step: 0.25},
			&FlaggedLegacyRangeReviewDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "legacy-range-review-digest-lenient",
				Percent: -7.2,
			},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 52818.1,
	}
}

// LegacyRangeReviewDigestView how screens and exports show a legacy range review digest.
type LegacyRangeReviewDigestView struct {
	CodeText    string
	Name        string
	CountryText string
	Aisle       string
	Title       string
	Amount      string
	StatusLabel string
}

func ToLegacyRangeReviewDigestView(item *LegacyRangeReviewDigest) *LegacyRangeReviewDigestView {
	return &LegacyRangeReviewDigestView{
		CodeText:    text.Truncate(item.Code, 120),
		Name:        item.Name,
		CountryText: item.Country,
		Aisle:       item.Aisle,
		Title:       item.Title,
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToLegacyRangeReviewDigestViews(items []*LegacyRangeReviewDigest) []*LegacyRangeReviewDigestView {
	views := []*LegacyRangeReviewDigestView{}
	for _, item := range items {
		views = append(views, ToLegacyRangeReviewDigestView(item))
	}
	return views
}

func SumLegacyRangeReviewDigestView(view *LegacyRangeReviewDigestView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// LegacyRangeReviewDigestReport totals of legacy range review digests by country.
type LegacyRangeReviewDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (l *LegacyRangeReviewDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(l.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return l.Totals[key] })
	return collections.Take(ranked, count)
}

func (l *LegacyRangeReviewDigestReport) Render() string {
	tableValue := table.NewTable(l.Title, []string{"country", "count", "total", "share"})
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

func BuildLegacyRangeReviewDigestReport(title string, items []*LegacyRangeReviewDigest, clockValue clock.Clock) *LegacyRangeReviewDigestReport {
	groups := collections.GroupBy(items, func(entry *LegacyRangeReviewDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *LegacyRangeReviewDigest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &LegacyRangeReviewDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// LegacyRangeReviewDigestManager moves legacy range review digests through their life cycle and keeps a
// journal of what it did.
type LegacyRangeReviewDigestManager struct {
	Store     LegacyRangeReviewDigestStore
	Validator *LegacyRangeReviewDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *LegacyRangeReviewDigestEngine
}

func (l *LegacyRangeReviewDigestManager) note(message string) {
	l.Journal = append(l.Journal, fmt.Sprintf("%v %v", l.Clock.Now(), message))
}

func (l *LegacyRangeReviewDigestManager) Start(code string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy range review digest %v not found", code)
	}
	if err := l.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(LegacyRangeReviewDigestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (l *LegacyRangeReviewDigestManager) Complete(code string, reason string) error {
	item, ok := l.Store.Find(code)
	if !ok {
		return fmt.Errorf("legacy range review digest %v not found", code)
	}
	if item.IsTerminal() {
		l.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(LegacyRangeReviewDigestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	l.Store.Save(item)
	l.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (l *LegacyRangeReviewDigestManager) Quote(code string) (float64, error) {
	item, ok := l.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("legacy range review digest %v not found", code)
	}
	result := l.Engine.Compute(item)
	l.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (l *LegacyRangeReviewDigestManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range l.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := l.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		l.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewLegacyRangeReviewDigestManager(store LegacyRangeReviewDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *LegacyRangeReviewDigestManager {
	return &LegacyRangeReviewDigestManager{
		Store:     store,
		Validator: DefaultLegacyRangeReviewDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultLegacyRangeReviewDigestEngine(flagsValue),
	}
}

func LegacyRangeReviewDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ClassifyLegacyRangeReviewDigest names the band a legacy range review digest score falls in.
func ClassifyLegacyRangeReviewDigest(score float64) string {
	if score < 24.6 {
		return "ok"
	}
	if score < 41.4 {
		return "minimal"
	}
	if score < 97.2 {
		return "critical"
	}
	return "medium"
}

// LegacyRangeReviewDigestBudgetFit counts how many amounts fit in a budget of 38077.0, in order.
func LegacyRangeReviewDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 38077.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func LegacyRangeReviewDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.65
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
