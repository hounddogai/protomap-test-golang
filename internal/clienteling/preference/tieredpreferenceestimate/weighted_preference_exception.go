package tieredpreferenceestimate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// WeightedPreferenceExceptionStatus where a weighted preference exception is in its life cycle.
type WeightedPreferenceExceptionStatus string

const (
	WeightedPreferenceExceptionStatusOpen     WeightedPreferenceExceptionStatus = "open"
	WeightedPreferenceExceptionStatusInReview WeightedPreferenceExceptionStatus = "in_review"
	WeightedPreferenceExceptionStatusResolved WeightedPreferenceExceptionStatus = "resolved"
	WeightedPreferenceExceptionStatusReopened WeightedPreferenceExceptionStatus = "reopened"
	WeightedPreferenceExceptionStatusArchived WeightedPreferenceExceptionStatus = "archived"
)

// WeightedPreferenceException is a weighted preference exception as the preference team keeps it.
type WeightedPreferenceException struct {
	Code         string
	Title        string
	Aisle        string
	Name         string
	Discount     float64
	Approved     bool
	ContactEmail string
	Status       WeightedPreferenceExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (w *WeightedPreferenceException) IsTerminal() bool {
	switch w.Status {
	case WeightedPreferenceExceptionStatusArchived:
		return true
	}
	return false
}

func (w *WeightedPreferenceException) CanMoveTo(next WeightedPreferenceExceptionStatus) bool {
	switch w.Status {
	case WeightedPreferenceExceptionStatusOpen:
		switch next {
		case WeightedPreferenceExceptionStatusResolved, WeightedPreferenceExceptionStatusArchived:
			return true
		}
		return false
	case WeightedPreferenceExceptionStatusInReview:
		switch next {
		case WeightedPreferenceExceptionStatusArchived:
			return true
		}
		return false
	case WeightedPreferenceExceptionStatusResolved:
		return next == WeightedPreferenceExceptionStatusReopened
	case WeightedPreferenceExceptionStatusReopened:
		return next == WeightedPreferenceExceptionStatusArchived
	}
	return false
}

func (w *WeightedPreferenceException) MoveTo(next WeightedPreferenceExceptionStatus) error {
	if !w.CanMoveTo(next) {
		return fmt.Errorf("weighted preference exception %v cannot move from %v to %v", w.Code, w.Status, next)
	}
	w.Status = next
	return nil
}

func (w *WeightedPreferenceException) Label() string {
	return fmt.Sprintf("%v %v", "weighted preference exception", w.Code)
}

func (w *WeightedPreferenceException) MeasuredValue() float64 {
	return w.Discount
}

func (w *WeightedPreferenceException) Copy() *WeightedPreferenceException {
	return &WeightedPreferenceException{
		Code:         w.Code,
		Title:        w.Title,
		Aisle:        w.Aisle,
		Name:         w.Name,
		Discount:     w.Discount,
		Approved:     w.Approved,
		ContactEmail: w.ContactEmail,
		Status:       w.Status,
	}
}

func (w *WeightedPreferenceException) GroupKey() string {
	return text.Normalize(w.Title)
}

// NewWeightedPreferenceException starts a weighted preference exception in status open.
func NewWeightedPreferenceException(code string, title string) *WeightedPreferenceException {
	return &WeightedPreferenceException{
		Code:         code,
		Title:        title,
		Aisle:        "",
		Name:         "",
		Discount:     0.0,
		Approved:     false,
		ContactEmail: "",
		Status:       WeightedPreferenceExceptionStatusOpen,
	}
}

// WeightedPreferenceExceptionStore keeps weighted preference exceptions by code.
type WeightedPreferenceExceptionStore interface {
	Find(code string) (*WeightedPreferenceException, bool)
	Save(item *WeightedPreferenceException)
	Remove(code string) bool
	List() []*WeightedPreferenceException
}

// MemoryWeightedPreferenceExceptionStore keeps records in memory, in the order they were first saved.
type MemoryWeightedPreferenceExceptionStore struct {
	Items map[string]*WeightedPreferenceException
	Order []string
}

var _ WeightedPreferenceExceptionStore = (*MemoryWeightedPreferenceExceptionStore)(nil)

func (m *MemoryWeightedPreferenceExceptionStore) Find(code string) (*WeightedPreferenceException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryWeightedPreferenceExceptionStore) Save(item *WeightedPreferenceException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryWeightedPreferenceExceptionStore) Remove(code string) bool {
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

func (m *MemoryWeightedPreferenceExceptionStore) List() []*WeightedPreferenceException {
	out := []*WeightedPreferenceException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryWeightedPreferenceExceptionStore() WeightedPreferenceExceptionStore {
	return &MemoryWeightedPreferenceExceptionStore{
		Items: map[string]*WeightedPreferenceException{},
		Order: []string{},
	}
}

// CachedWeightedPreferenceExceptionStore serves reads from a short-lived cache in front of another store.
type CachedWeightedPreferenceExceptionStore struct {
	Inner  WeightedPreferenceExceptionStore
	Cache  *cache.TTLCache[*WeightedPreferenceException]
	Hits   int
	Misses int
}

var _ WeightedPreferenceExceptionStore = (*CachedWeightedPreferenceExceptionStore)(nil)

func (c *CachedWeightedPreferenceExceptionStore) Find(code string) (*WeightedPreferenceException, bool) {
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

func (c *CachedWeightedPreferenceExceptionStore) Save(item *WeightedPreferenceException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedWeightedPreferenceExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedWeightedPreferenceExceptionStore) List() []*WeightedPreferenceException {
	return c.Inner.List()
}

func NewCachedWeightedPreferenceExceptionStore(inner WeightedPreferenceExceptionStore, ttl int, clockValue clock.Clock) WeightedPreferenceExceptionStore {
	return &CachedWeightedPreferenceExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*WeightedPreferenceException](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// WeightedPreferenceExceptionQuery selects weighted preference exceptions. Empty fields match all.
type WeightedPreferenceExceptionQuery struct {
	Title       string
	MinDiscount float64
	Statuses    []string
	Limit       int
}

func (w *WeightedPreferenceExceptionQuery) Matches(item *WeightedPreferenceException) bool {
	if w.Title != "" && text.Normalize(item.Title) != text.Normalize(w.Title) {
		return false
	}
	if item.Discount < w.MinDiscount {
		return false
	}
	if len(w.Statuses) > 0 && !slices.Contains(w.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (w *WeightedPreferenceExceptionQuery) Apply(items []*WeightedPreferenceException) []*WeightedPreferenceException {
	matched := collections.Filter(items, func(candidate *WeightedPreferenceException) bool { return w.Matches(candidate) })
	if w.Limit > 0 && len(matched) > w.Limit {
		return collections.Take(matched, w.Limit)
	}
	return matched
}

func FindWeightedPreferenceExceptions(store WeightedPreferenceExceptionStore, query *WeightedPreferenceExceptionQuery) []*WeightedPreferenceException {
	return query.Apply(store.List())
}

// WeightedPreferenceExceptionFactor is one step of the weighted preference exception calculation.
type WeightedPreferenceExceptionFactor interface {
	Describe() string
	Adjust(item *WeightedPreferenceException, value float64) float64
}

type PercentWeightedPreferenceExceptionAdjuster struct {
	Percent float64
}

var _ WeightedPreferenceExceptionFactor = (*PercentWeightedPreferenceExceptionAdjuster)(nil)

func (p *PercentWeightedPreferenceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentWeightedPreferenceExceptionAdjuster) Adjust(item *WeightedPreferenceException, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumWeightedPreferenceExceptionAdjuster struct {
	Minimum float64
}

var _ WeightedPreferenceExceptionFactor = (*MinimumWeightedPreferenceExceptionAdjuster)(nil)

func (m *MinimumWeightedPreferenceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumWeightedPreferenceExceptionAdjuster) Adjust(item *WeightedPreferenceException, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedWeightedPreferenceExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ WeightedPreferenceExceptionFactor = (*FlaggedWeightedPreferenceExceptionAdjuster)(nil)

func (f *FlaggedWeightedPreferenceExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedWeightedPreferenceExceptionAdjuster) Adjust(item *WeightedPreferenceException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleWeightedPreferenceExceptionAdjuster struct {
	Factors map[string]float64
}

var _ WeightedPreferenceExceptionFactor = (*TitleWeightedPreferenceExceptionAdjuster)(nil)

func (twpea *TitleWeightedPreferenceExceptionAdjuster) Describe() string {
	return "by title"
}

func (twpea *TitleWeightedPreferenceExceptionAdjuster) Adjust(item *WeightedPreferenceException, value float64) float64 {
	factor, ok := twpea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// WeightedPreferenceExceptionEngine runs the weighted preference exception steps in order and keeps a trace
// of each.
type WeightedPreferenceExceptionEngine struct {
	Steps   []WeightedPreferenceExceptionFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (w *WeightedPreferenceExceptionEngine) Compute(item *WeightedPreferenceException) float64 {
	current := item.MeasuredValue()
	w.Trace = []string{}
	for index := range len(w.Steps) {
		step := w.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			w.Trace = append(w.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < w.Floor {
		return w.Floor
	}
	if current > w.Ceiling {
		return w.Ceiling
	}
	return current
}

func (w *WeightedPreferenceExceptionEngine) Explain() string {
	return strings.Join(w.Trace, "\n")
}

func (w *WeightedPreferenceExceptionEngine) EvaluateAll(items []*WeightedPreferenceException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = w.Compute(item)
	}
	return results
}

func DefaultWeightedPreferenceExceptionEngine(flagsValue *flags.Registry) *WeightedPreferenceExceptionEngine {
	return &WeightedPreferenceExceptionEngine{
		Steps: []WeightedPreferenceExceptionFactor{
			&PercentWeightedPreferenceExceptionAdjuster{Percent: -5.9},
			&MinimumWeightedPreferenceExceptionAdjuster{Minimum: 12.4},
			&FlaggedWeightedPreferenceExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "weighted-preference-exception-seasonal",
				Percent: 8.8,
			},
			&TitleWeightedPreferenceExceptionAdjuster{Factors: map[string]float64{"north": 1.0}},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 62504.6,
	}
}

// WeightedPreferenceExceptionBudgetFit counts how many amounts fit in a budget of 1066.0, in order.
func WeightedPreferenceExceptionBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1066.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeWeightedPreferenceException runs the default retry policy against a probe that succeeds late.
func ProbeWeightedPreferenceException() int {
	policy := retry.DefaultPolicy("weighted-preference-exception")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeWeightedPreferenceExceptionCode puts a weighted preference exception code in its canonical WPE-
// form.
func NormalizeWeightedPreferenceExceptionCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "WPE-") {
		return clean
	}
	return fmt.Sprintf("WPE-%v", strings.ReplaceAll(clean, " ", "-"))
}
