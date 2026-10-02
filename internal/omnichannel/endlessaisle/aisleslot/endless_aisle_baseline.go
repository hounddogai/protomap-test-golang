package aisleslot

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

// EndlessAisleBaselineStatus where a endless aisle baseline is in its life cycle.
type EndlessAisleBaselineStatus string

const (
	EndlessAisleBaselineStatusNew     EndlessAisleBaselineStatus = "new"
	EndlessAisleBaselineStatusQueued  EndlessAisleBaselineStatus = "queued"
	EndlessAisleBaselineStatusRunning EndlessAisleBaselineStatus = "running"
	EndlessAisleBaselineStatusDone    EndlessAisleBaselineStatus = "done"
	EndlessAisleBaselineStatusFailed  EndlessAisleBaselineStatus = "failed"
)

// EndlessAisleBaseline is the record of a endless aisle baseline and its current status.
type EndlessAisleBaseline struct {
	Code        string
	Title       string
	Attempts    int
	PromoCode   string
	ExternalRef string
	Status      EndlessAisleBaselineStatus
}

// IsTerminal reports whether the record can no longer change status.
func (e *EndlessAisleBaseline) IsTerminal() bool {
	switch e.Status {
	case EndlessAisleBaselineStatusFailed:
		return true
	}
	return false
}

func (e *EndlessAisleBaseline) CanMoveTo(next EndlessAisleBaselineStatus) bool {
	switch e.Status {
	case EndlessAisleBaselineStatusNew:
		switch next {
		case EndlessAisleBaselineStatusQueued:
			return true
		}
		return false
	case EndlessAisleBaselineStatusQueued:
		return next == EndlessAisleBaselineStatusRunning || next == EndlessAisleBaselineStatusDone
	case EndlessAisleBaselineStatusRunning:
		return next == EndlessAisleBaselineStatusDone || next == EndlessAisleBaselineStatusFailed
	case EndlessAisleBaselineStatusDone:
		switch next {
		case EndlessAisleBaselineStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (e *EndlessAisleBaseline) MoveTo(next EndlessAisleBaselineStatus) error {
	if !e.CanMoveTo(next) {
		return fmt.Errorf("endless aisle baseline %v cannot move from %v to %v", e.Code, e.Status, next)
	}
	e.Status = next
	return nil
}

func (e *EndlessAisleBaseline) Label() string {
	return fmt.Sprintf("%v (%v)", e.Code, e.Title)
}

func (e *EndlessAisleBaseline) MeasuredValue() float64 {
	return float64(e.Attempts)
}

func (e *EndlessAisleBaseline) Copy() *EndlessAisleBaseline {
	return &EndlessAisleBaseline{
		Code:        e.Code,
		Title:       e.Title,
		Attempts:    e.Attempts,
		PromoCode:   e.PromoCode,
		ExternalRef: e.ExternalRef,
		Status:      e.Status,
	}
}

func (e *EndlessAisleBaseline) GroupKey() string {
	return text.Normalize(e.Title)
}

// NewEndlessAisleBaseline starts a endless aisle baseline in status new.
func NewEndlessAisleBaseline(code string, title string) *EndlessAisleBaseline {
	return &EndlessAisleBaseline{
		Code:        code,
		Title:       title,
		Attempts:    0,
		PromoCode:   "",
		ExternalRef: "",
		Status:      EndlessAisleBaselineStatusNew,
	}
}

// EndlessAisleBaselineRule is a rule a endless aisle baseline must pass. Check returns its problems, or none.
type EndlessAisleBaselineRule interface {
	Check(item *EndlessAisleBaseline) []string
}

type EndlessAisleBaselineRequiredPromoCodeRule struct {
	Message string
}

var _ EndlessAisleBaselineRule = (*EndlessAisleBaselineRequiredPromoCodeRule)(nil)

func (e *EndlessAisleBaselineRequiredPromoCodeRule) Check(item *EndlessAisleBaseline) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{e.Message}
	}
	return []string{}
}

type EndlessAisleBaselineTitleLengthRule struct {
	MaxLength int
}

var _ EndlessAisleBaselineRule = (*EndlessAisleBaselineTitleLengthRule)(nil)

func (e *EndlessAisleBaselineTitleLengthRule) Check(item *EndlessAisleBaseline) []string {
	size := len(item.Title)
	if size > e.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, e.MaxLength)}
	}
	return []string{}
}

type EndlessAisleBaselineCodePrefixRule struct {
	Prefix string
}

var _ EndlessAisleBaselineRule = (*EndlessAisleBaselineCodePrefixRule)(nil)

func (e *EndlessAisleBaselineCodePrefixRule) Check(item *EndlessAisleBaseline) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(e.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", e.Prefix)}
	}
	return []string{}
}

// EndlessAisleBaselineValidator runs every rule of a endless aisle baseline.
type EndlessAisleBaselineValidator struct {
	Rules []EndlessAisleBaselineRule
}

func (e *EndlessAisleBaselineValidator) Validate(item *EndlessAisleBaseline) []string {
	problems := []string{}
	for _, rule := range e.Rules {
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

func (e *EndlessAisleBaselineValidator) RequireValid(item *EndlessAisleBaseline) error {
	problems := e.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (e *EndlessAisleBaselineValidator) ValidateAll(items []*EndlessAisleBaseline) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := e.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultEndlessAisleBaselineValidator() *EndlessAisleBaselineValidator {
	return &EndlessAisleBaselineValidator{
		Rules: []EndlessAisleBaselineRule{
			&EndlessAisleBaselineRequiredPromoCodeRule{Message: "endless aisle baseline needs this field"},
			&EndlessAisleBaselineTitleLengthRule{MaxLength: 3600},
			&EndlessAisleBaselineCodePrefixRule{Prefix: "Q"},
		},
	}
}

// EndlessAisleBaselineStore keeps endless aisle baselines by code.
type EndlessAisleBaselineStore interface {
	Find(code string) (*EndlessAisleBaseline, bool)
	Save(item *EndlessAisleBaseline)
	Remove(code string) bool
	List() []*EndlessAisleBaseline
}

// MemoryEndlessAisleBaselineStore keeps records in memory, in the order they were first saved.
type MemoryEndlessAisleBaselineStore struct {
	Items map[string]*EndlessAisleBaseline
	Order []string
}

var _ EndlessAisleBaselineStore = (*MemoryEndlessAisleBaselineStore)(nil)

func (m *MemoryEndlessAisleBaselineStore) Find(code string) (*EndlessAisleBaseline, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryEndlessAisleBaselineStore) Save(item *EndlessAisleBaseline) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryEndlessAisleBaselineStore) Remove(code string) bool {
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

func (m *MemoryEndlessAisleBaselineStore) List() []*EndlessAisleBaseline {
	out := []*EndlessAisleBaseline{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryEndlessAisleBaselineStore() EndlessAisleBaselineStore {
	return &MemoryEndlessAisleBaselineStore{Items: map[string]*EndlessAisleBaseline{}, Order: []string{}}
}

// CachedEndlessAisleBaselineStore serves reads from a short-lived cache in front of another store.
type CachedEndlessAisleBaselineStore struct {
	Inner  EndlessAisleBaselineStore
	Cache  *cache.TTLCache[*EndlessAisleBaseline]
	Hits   int
	Misses int
}

var _ EndlessAisleBaselineStore = (*CachedEndlessAisleBaselineStore)(nil)

func (c *CachedEndlessAisleBaselineStore) Find(code string) (*EndlessAisleBaseline, bool) {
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

func (c *CachedEndlessAisleBaselineStore) Save(item *EndlessAisleBaseline) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedEndlessAisleBaselineStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedEndlessAisleBaselineStore) List() []*EndlessAisleBaseline {
	return c.Inner.List()
}

func NewCachedEndlessAisleBaselineStore(inner EndlessAisleBaselineStore, ttl int, clockValue clock.Clock) EndlessAisleBaselineStore {
	return &CachedEndlessAisleBaselineStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*EndlessAisleBaseline](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// EndlessAisleBaselineQuery selects endless aisle baselines. Empty fields match all.
type EndlessAisleBaselineQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (e *EndlessAisleBaselineQuery) Matches(item *EndlessAisleBaseline) bool {
	if e.Title != "" && text.Normalize(item.Title) != text.Normalize(e.Title) {
		return false
	}
	if item.Attempts < e.MinAttempts {
		return false
	}
	if len(e.Statuses) > 0 && !slices.Contains(e.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (e *EndlessAisleBaselineQuery) Apply(items []*EndlessAisleBaseline) []*EndlessAisleBaseline {
	matched := collections.Filter(items, func(candidate *EndlessAisleBaseline) bool { return e.Matches(candidate) })
	if e.Limit > 0 && len(matched) > e.Limit {
		return collections.Take(matched, e.Limit)
	}
	return matched
}

func FindEndlessAisleBaselines(store EndlessAisleBaselineStore, query *EndlessAisleBaselineQuery) []*EndlessAisleBaseline {
	return query.Apply(store.List())
}

// EndlessAisleBaselineReport totals of endless aisle baselines by title.
type EndlessAisleBaselineReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (e *EndlessAisleBaselineReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(e.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return e.Totals[key] })
	return collections.Take(ranked, count)
}

func (e *EndlessAisleBaselineReport) Render() string {
	tableValue := table.NewTable(e.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(e.Totals)) {
		total := e.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(e.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildEndlessAisleBaselineReport(title string, items []*EndlessAisleBaseline, clockValue clock.Clock) *EndlessAisleBaselineReport {
	groups := collections.GroupBy(items, func(entry *EndlessAisleBaseline) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *EndlessAisleBaseline) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &EndlessAisleBaselineReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// EndlessAisleBaselineManager moves endless aisle baselines through their life cycle and keeps a journal of
// what it did.
type EndlessAisleBaselineManager struct {
	Store     EndlessAisleBaselineStore
	Validator *EndlessAisleBaselineValidator
	Clock     clock.Clock
	Journal   []string
}

func (e *EndlessAisleBaselineManager) note(message string) {
	e.Journal = append(e.Journal, fmt.Sprintf("%v %v", e.Clock.Now(), message))
}

func (e *EndlessAisleBaselineManager) Start(code string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle baseline %v not found", code)
	}
	if err := e.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(EndlessAisleBaselineStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (e *EndlessAisleBaselineManager) Retire(code string, reason string) error {
	item, ok := e.Store.Find(code)
	if !ok {
		return fmt.Errorf("endless aisle baseline %v not found", code)
	}
	if item.IsTerminal() {
		e.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(EndlessAisleBaselineStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	e.Store.Save(item)
	e.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (e *EndlessAisleBaselineManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range e.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := e.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		e.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewEndlessAisleBaselineManager(store EndlessAisleBaselineStore, clockValue clock.Clock) *EndlessAisleBaselineManager {
	return &EndlessAisleBaselineManager{
		Store:     store,
		Validator: DefaultEndlessAisleBaselineValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func EndlessAisleBaselineSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 3600
}

// ProbeEndlessAisleBaseline runs the default retry policy against a probe that succeeds late.
func ProbeEndlessAisleBaseline() int {
	policy := retry.DefaultPolicy("endless-aisle-baseline")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeEndlessAisleBaselineCode puts a endless aisle baseline code in its canonical EAB- form.
func NormalizeEndlessAisleBaselineCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "EAB-") {
		return clean
	}
	return fmt.Sprintf("EAB-%v", strings.ReplaceAll(clean, " ", "-"))
}
