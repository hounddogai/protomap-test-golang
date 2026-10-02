package adjustment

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RemittanceVarianceStatus where a remittance variance is in its life cycle.
type RemittanceVarianceStatus string

const (
	RemittanceVarianceStatusIdle     RemittanceVarianceStatus = "idle"
	RemittanceVarianceStatusWarming  RemittanceVarianceStatus = "warming"
	RemittanceVarianceStatusReady    RemittanceVarianceStatus = "ready"
	RemittanceVarianceStatusDraining RemittanceVarianceStatus = "draining"
	RemittanceVarianceStatusStopped  RemittanceVarianceStatus = "stopped"
)

// RemittanceVariance is a remittance variance. Its code is unique within a tenant.
type RemittanceVariance struct {
	Code       string
	Name       string
	PackSize   int
	Label      string
	Category   string
	BasketSize int
	Reviewer   string
	Title      string
	Status     RemittanceVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RemittanceVariance) IsTerminal() bool {
	switch r.Status {
	case RemittanceVarianceStatusStopped:
		return true
	}
	return false
}

func (r *RemittanceVariance) CanMoveTo(next RemittanceVarianceStatus) bool {
	switch r.Status {
	case RemittanceVarianceStatusIdle:
		switch next {
		case RemittanceVarianceStatusWarming, RemittanceVarianceStatusDraining:
			return true
		}
		return false
	case RemittanceVarianceStatusWarming:
		switch next {
		case RemittanceVarianceStatusReady, RemittanceVarianceStatusStopped:
			return true
		}
		return false
	case RemittanceVarianceStatusReady:
		switch next {
		case RemittanceVarianceStatusDraining, RemittanceVarianceStatusStopped:
			return true
		}
		return false
	case RemittanceVarianceStatusDraining:
		switch next {
		case RemittanceVarianceStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (r *RemittanceVariance) MoveTo(next RemittanceVarianceStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("remittance variance %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RemittanceVariance) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "remittance variance", r.Code)
}

func (r *RemittanceVariance) EffectiveExposure() float64 {
	return math.Round(float64(r.BasketSize)*float64(r.PackSize)*100) / 100
}

func (r *RemittanceVariance) Copy() *RemittanceVariance {
	return &RemittanceVariance{
		Code:       r.Code,
		Name:       r.Name,
		PackSize:   r.PackSize,
		Label:      r.Label,
		Category:   r.Category,
		BasketSize: r.BasketSize,
		Reviewer:   r.Reviewer,
		Title:      r.Title,
		Status:     r.Status,
	}
}

func (r *RemittanceVariance) GroupKey() string {
	return text.Normalize(r.Category)
}

// NewRemittanceVariance starts a remittance variance in status idle.
func NewRemittanceVariance(code string, name string) *RemittanceVariance {
	return &RemittanceVariance{
		Code:       code,
		Name:       name,
		PackSize:   0,
		Label:      "",
		Category:   "",
		BasketSize: 0,
		Reviewer:   "",
		Title:      "",
		Status:     RemittanceVarianceStatusIdle,
	}
}

// RemittanceVarianceRule is a rule a remittance variance must pass. Check returns its problems, or none.
type RemittanceVarianceRule interface {
	Check(item *RemittanceVariance) []string
}

type RemittanceVariancePackSizeRangeRule struct {
	Min int
	Max int
}

var _ RemittanceVarianceRule = (*RemittanceVariancePackSizeRangeRule)(nil)

func (r *RemittanceVariancePackSizeRangeRule) Check(item *RemittanceVariance) []string {
	value := item.PackSize
	if value < r.Min || value > r.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, r.Min, r.Max)}
	}
	return []string{}
}

type RemittanceVarianceBasketSizeRangeRule struct {
	Min int
	Max int
}

var _ RemittanceVarianceRule = (*RemittanceVarianceBasketSizeRangeRule)(nil)

func (r *RemittanceVarianceBasketSizeRangeRule) Check(item *RemittanceVariance) []string {
	value := item.BasketSize
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("basket size %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("basket size %v is above %v", value, r.Max))
	}
	return problems
}

type RemittanceVarianceNameLengthRule struct {
	MaxLength int
}

var _ RemittanceVarianceRule = (*RemittanceVarianceNameLengthRule)(nil)

func (r *RemittanceVarianceNameLengthRule) Check(item *RemittanceVariance) []string {
	size := len(item.Name)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceVarianceCodeLengthRule struct {
	MaxLength int
}

var _ RemittanceVarianceRule = (*RemittanceVarianceCodeLengthRule)(nil)

func (r *RemittanceVarianceCodeLengthRule) Check(item *RemittanceVariance) []string {
	size := len(item.Code)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RemittanceVarianceRequiredCategoryRule struct {
	Message string
}

var _ RemittanceVarianceRule = (*RemittanceVarianceRequiredCategoryRule)(nil)

func (r *RemittanceVarianceRequiredCategoryRule) Check(item *RemittanceVariance) []string {
	if strings.TrimSpace(item.Category) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RemittanceVarianceRequiredCodeRule struct {
	Message string
}

var _ RemittanceVarianceRule = (*RemittanceVarianceRequiredCodeRule)(nil)

func (r *RemittanceVarianceRequiredCodeRule) Check(item *RemittanceVariance) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RemittanceVarianceValidator runs every rule of a remittance variance.
type RemittanceVarianceValidator struct {
	Rules []RemittanceVarianceRule
}

func (r *RemittanceVarianceValidator) Validate(item *RemittanceVariance) []string {
	problems := []string{}
	for _, rule := range r.Rules {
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

func (r *RemittanceVarianceValidator) RequireValid(item *RemittanceVariance) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RemittanceVarianceValidator) ValidateAll(items []*RemittanceVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRemittanceVarianceValidator() *RemittanceVarianceValidator {
	return &RemittanceVarianceValidator{
		Rules: []RemittanceVarianceRule{
			&RemittanceVariancePackSizeRangeRule{Min: 16, Max: 80},
			&RemittanceVarianceBasketSizeRangeRule{Min: 32, Max: 255},
			&RemittanceVarianceNameLengthRule{MaxLength: 255},
			&RemittanceVarianceCodeLengthRule{MaxLength: 1000},
			&RemittanceVarianceRequiredCategoryRule{Message: "remittance variance needs this field"},
			&RemittanceVarianceRequiredCodeRule{Message: "remittance variance needs this field"},
		},
	}
}

// RemittanceVarianceStore keeps remittance variances by code.
type RemittanceVarianceStore interface {
	Find(code string) (*RemittanceVariance, bool)
	Save(item *RemittanceVariance)
	Remove(code string) bool
	List() []*RemittanceVariance
}

// MemoryRemittanceVarianceStore keeps records in memory, in the order they were first saved.
type MemoryRemittanceVarianceStore struct {
	Items map[string]*RemittanceVariance
	Order []string
}

var _ RemittanceVarianceStore = (*MemoryRemittanceVarianceStore)(nil)

func (m *MemoryRemittanceVarianceStore) Find(code string) (*RemittanceVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRemittanceVarianceStore) Save(item *RemittanceVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRemittanceVarianceStore) Remove(code string) bool {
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

func (m *MemoryRemittanceVarianceStore) List() []*RemittanceVariance {
	out := []*RemittanceVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRemittanceVarianceStore() RemittanceVarianceStore {
	return &MemoryRemittanceVarianceStore{Items: map[string]*RemittanceVariance{}, Order: []string{}}
}

// CachedRemittanceVarianceStore serves reads from a short-lived cache in front of another store.
type CachedRemittanceVarianceStore struct {
	Inner  RemittanceVarianceStore
	Cache  *cache.TTLCache[*RemittanceVariance]
	Hits   int
	Misses int
}

var _ RemittanceVarianceStore = (*CachedRemittanceVarianceStore)(nil)

func (c *CachedRemittanceVarianceStore) Find(code string) (*RemittanceVariance, bool) {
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

func (c *CachedRemittanceVarianceStore) Save(item *RemittanceVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRemittanceVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRemittanceVarianceStore) List() []*RemittanceVariance {
	return c.Inner.List()
}

func NewCachedRemittanceVarianceStore(inner RemittanceVarianceStore, ttl int, clockValue clock.Clock) RemittanceVarianceStore {
	return &CachedRemittanceVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RemittanceVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RemittanceVarianceQuery selects remittance variances. Empty fields match all.
type RemittanceVarianceQuery struct {
	Category    string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (r *RemittanceVarianceQuery) Matches(item *RemittanceVariance) bool {
	if r.Category != "" && text.Normalize(item.Category) != text.Normalize(r.Category) {
		return false
	}
	if item.PackSize < r.MinPackSize {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RemittanceVarianceQuery) Apply(items []*RemittanceVariance) []*RemittanceVariance {
	matched := collections.Filter(items, func(candidate *RemittanceVariance) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRemittanceVariances(store RemittanceVarianceStore, query *RemittanceVarianceQuery) []*RemittanceVariance {
	return query.Apply(store.List())
}

// RemittanceVarianceReport totals of remittance variances by category.
type RemittanceVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RemittanceVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RemittanceVarianceReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"category", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(r.Totals)) {
		total := r.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(r.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildRemittanceVarianceReport(title string, items []*RemittanceVariance, clockValue clock.Clock) *RemittanceVarianceReport {
	groups := collections.GroupBy(items, func(entry *RemittanceVariance) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *RemittanceVariance) float64 { return entry.EffectiveExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &RemittanceVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RemittanceVarianceCoordinator moves remittance variances through their life cycle and keeps a journal of
// what it did.
type RemittanceVarianceCoordinator struct {
	Store     RemittanceVarianceStore
	Validator *RemittanceVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RemittanceVarianceCoordinator) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RemittanceVarianceCoordinator) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance variance %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RemittanceVarianceStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RemittanceVarianceCoordinator) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("remittance variance %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RemittanceVarianceStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RemittanceVarianceCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range r.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := r.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		r.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewRemittanceVarianceCoordinator(store RemittanceVarianceStore, clockValue clock.Clock) *RemittanceVarianceCoordinator {
	return &RemittanceVarianceCoordinator{
		Store:     store,
		Validator: DefaultRemittanceVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizeRemittanceVarianceCode puts a remittance variance code in its canonical RV- form.
func NormalizeRemittanceVarianceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RV-") {
		return clean
	}
	return fmt.Sprintf("RV-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyRemittanceVariance names the band a remittance variance score falls in.
func ClassifyRemittanceVariance(score float64) string {
	if score < 54.7 {
		return "medium"
	}
	if score < 72.9 {
		return "ok"
	}
	if score < 79.5 {
		return "high"
	}
	return "low"
}

func RemittanceVarianceBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func RemittanceVarianceSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}
