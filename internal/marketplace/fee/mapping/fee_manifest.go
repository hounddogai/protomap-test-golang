package mapping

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeManifestStatus where a fee manifest is in its life cycle.
type FeeManifestStatus string

const (
	FeeManifestStatusProposed  FeeManifestStatus = "proposed"
	FeeManifestStatusApproved  FeeManifestStatus = "approved"
	FeeManifestStatusRejected  FeeManifestStatus = "rejected"
	FeeManifestStatusWithdrawn FeeManifestStatus = "withdrawn"
)

// FeeManifest is a fee manifest. Its code is unique within a tenant.
type FeeManifest struct {
	Code     string
	Label    string
	Locale   string
	Attempts int
	Discount float64
	Status   FeeManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeManifest) IsTerminal() bool {
	switch f.Status {
	case FeeManifestStatusWithdrawn:
		return true
	}
	return false
}

func (f *FeeManifest) CanMoveTo(next FeeManifestStatus) bool {
	switch f.Status {
	case FeeManifestStatusProposed:
		switch next {
		case FeeManifestStatusApproved, FeeManifestStatusWithdrawn:
			return true
		}
		return false
	case FeeManifestStatusApproved:
		return next == FeeManifestStatusRejected || next == FeeManifestStatusWithdrawn
	case FeeManifestStatusRejected:
		switch next {
		case FeeManifestStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (f *FeeManifest) MoveTo(next FeeManifestStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee manifest %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeManifest) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", f.Code, f.Label)
}

func (f *FeeManifest) EffectiveTotal() float64 {
	return math.Round(f.Discount*float64(f.Attempts)*100) / 100
}

func (f *FeeManifest) Copy() *FeeManifest {
	return &FeeManifest{
		Code:     f.Code,
		Label:    f.Label,
		Locale:   f.Locale,
		Attempts: f.Attempts,
		Discount: f.Discount,
		Status:   f.Status,
	}
}

func (f *FeeManifest) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFeeManifest starts a fee manifest in status proposed.
func NewFeeManifest(code string, label string) *FeeManifest {
	return &FeeManifest{
		Code:     code,
		Label:    label,
		Locale:   "",
		Attempts: 0,
		Discount: 0.0,
		Status:   FeeManifestStatusProposed,
	}
}

// FeeManifestRule is a rule a fee manifest must pass. Check returns its problems, or none.
type FeeManifestRule interface {
	Check(item *FeeManifest) []string
}

type FeeManifestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ FeeManifestRule = (*FeeManifestAttemptsRangeRule)(nil)

func (f *FeeManifestAttemptsRangeRule) Check(item *FeeManifest) []string {
	value := item.Attempts
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, f.Max))
	}
	return problems
}

type FeeManifestCodeLengthRule struct {
	MaxLength int
}

var _ FeeManifestRule = (*FeeManifestCodeLengthRule)(nil)

func (f *FeeManifestCodeLengthRule) Check(item *FeeManifest) []string {
	size := len(item.Code)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FeeManifestRequiredCodeRule struct {
	Message string
}

var _ FeeManifestRule = (*FeeManifestRequiredCodeRule)(nil)

func (f *FeeManifestRequiredCodeRule) Check(item *FeeManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeManifestRequiredLabelRule struct {
	Message string
}

var _ FeeManifestRule = (*FeeManifestRequiredLabelRule)(nil)

func (f *FeeManifestRequiredLabelRule) Check(item *FeeManifest) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FeeManifestAllowedLabelRule struct {
	Allowed []string
}

var _ FeeManifestRule = (*FeeManifestAllowedLabelRule)(nil)

func (f *FeeManifestAllowedLabelRule) Check(item *FeeManifest) []string {
	if len(f.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(f.Allowed, text.Normalize(item.Label)) {
		return []string{fmt.Sprintf("label %v is too long", item.Label)}
	}
	return []string{}
}

// FeeManifestValidator runs every rule of a fee manifest.
type FeeManifestValidator struct {
	Rules []FeeManifestRule
}

func (f *FeeManifestValidator) Validate(item *FeeManifest) []string {
	problems := []string{}
	for _, rule := range f.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (f *FeeManifestValidator) RequireValid(item *FeeManifest) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FeeManifestValidator) ValidateAll(items []*FeeManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFeeManifestValidator() *FeeManifestValidator {
	return &FeeManifestValidator{
		Rules: []FeeManifestRule{
			&FeeManifestAttemptsRangeRule{Min: 32, Max: 255},
			&FeeManifestCodeLengthRule{MaxLength: 86400},
			&FeeManifestRequiredCodeRule{Message: "fee manifest needs this field"},
			&FeeManifestRequiredLabelRule{Message: "fee manifest needs this field"},
			&FeeManifestAllowedLabelRule{Allowed: []string{"fallback"}},
		},
	}
}

// FeeManifestStore keeps fee manifests by code.
type FeeManifestStore interface {
	Find(code string) (*FeeManifest, bool)
	Save(item *FeeManifest)
	Remove(code string) bool
	List() []*FeeManifest
}

// MemoryFeeManifestStore keeps records in memory, in the order they were first saved.
type MemoryFeeManifestStore struct {
	Items map[string]*FeeManifest
	Order []string
}

var _ FeeManifestStore = (*MemoryFeeManifestStore)(nil)

func (m *MemoryFeeManifestStore) Find(code string) (*FeeManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeManifestStore) Save(item *FeeManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeManifestStore) Remove(code string) bool {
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

func (m *MemoryFeeManifestStore) List() []*FeeManifest {
	out := []*FeeManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeManifestStore() FeeManifestStore {
	return &MemoryFeeManifestStore{Items: map[string]*FeeManifest{}, Order: []string{}}
}

// CachedFeeManifestStore serves reads from a short-lived cache in front of another store.
type CachedFeeManifestStore struct {
	Inner  FeeManifestStore
	Cache  *cache.TTLCache[*FeeManifest]
	Hits   int
	Misses int
}

var _ FeeManifestStore = (*CachedFeeManifestStore)(nil)

func (c *CachedFeeManifestStore) Find(code string) (*FeeManifest, bool) {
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

func (c *CachedFeeManifestStore) Save(item *FeeManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeManifestStore) List() []*FeeManifest {
	return c.Inner.List()
}

func NewCachedFeeManifestStore(inner FeeManifestStore, ttl int, clockValue clock.Clock) FeeManifestStore {
	return &CachedFeeManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeManifest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeManifestQuery selects fee manifests. Empty fields match all.
type FeeManifestQuery struct {
	Locale      string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (f *FeeManifestQuery) Matches(item *FeeManifest) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Discount < f.MinDiscount {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeManifestQuery) Apply(items []*FeeManifest) []*FeeManifest {
	matched := collections.Filter(items, func(candidate *FeeManifest) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeManifests(store FeeManifestStore, query *FeeManifestQuery) []*FeeManifest {
	return query.Apply(store.List())
}

// FeeManifestView how screens and exports show a fee manifest.
type FeeManifestView struct {
	Code         string
	LabelText    string
	LocaleText   string
	AttemptsText string
	Discount     string
	StatusLabel  string
}

func ToFeeManifestView(item *FeeManifest) *FeeManifestView {
	return &FeeManifestView{
		Code:         item.Code,
		LabelText:    item.Label,
		LocaleText:   item.Locale,
		AttemptsText: strconv.Itoa(item.Attempts),
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToFeeManifestViews(items []*FeeManifest) []*FeeManifestView {
	views := []*FeeManifestView{}
	for _, item := range items {
		views = append(views, ToFeeManifestView(item))
	}
	return views
}

func SumFeeManifestView(view *FeeManifestView) (float64, error) {
	parsedAttempts, err := strconv.Atoi(view.AttemptsText)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedAttempts) + parsedDiscount, nil
}

// FeeManifestReport totals of fee manifests by locale.
type FeeManifestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (f *FeeManifestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(f.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return f.Totals[key] })
	return collections.Take(ranked, count)
}

func (f *FeeManifestReport) Render() string {
	tableValue := table.NewTable(f.Title, []string{"locale", "count", "total", "share"})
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

func BuildFeeManifestReport(title string, items []*FeeManifest, clockValue clock.Clock) *FeeManifestReport {
	groups := collections.GroupBy(items, func(entry *FeeManifest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *FeeManifest) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &FeeManifestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// ProbeFeeManifest runs the default retry policy against a probe that succeeds late.
func ProbeFeeManifest() int {
	policy := retry.DefaultPolicy("fee-manifest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyFeeManifest names the band a fee manifest score falls in.
func ClassifyFeeManifest(score float64) string {
	if score < 36.3 {
		return "elevated"
	}
	if score < 47.3 {
		return "watch"
	}
	if score < 95.2 {
		return "ok"
	}
	return "high"
}

func FeeManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}

func FeeManifestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
