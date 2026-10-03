package threshold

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

// RegionalChurnReviewStatus where a regional churn review is in its life cycle.
type RegionalChurnReviewStatus string

const (
	RegionalChurnReviewStatusIdle     RegionalChurnReviewStatus = "idle"
	RegionalChurnReviewStatusWarming  RegionalChurnReviewStatus = "warming"
	RegionalChurnReviewStatusReady    RegionalChurnReviewStatus = "ready"
	RegionalChurnReviewStatusDraining RegionalChurnReviewStatus = "draining"
	RegionalChurnReviewStatusStopped  RegionalChurnReviewStatus = "stopped"
)

// RegionalChurnReview is a regional churn review as the churn team keeps it.
type RegionalChurnReview struct {
	Code      string
	Label     string
	Quantity  int
	Limit     int
	Unit      string
	Ceiling   float64
	OwnerID   string
	PromoCode string
	Status    RegionalChurnReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalChurnReview) IsTerminal() bool {
	switch r.Status {
	case RegionalChurnReviewStatusStopped:
		return true
	}
	return false
}

func (r *RegionalChurnReview) CanMoveTo(next RegionalChurnReviewStatus) bool {
	switch r.Status {
	case RegionalChurnReviewStatusIdle:
		switch next {
		case RegionalChurnReviewStatusReady:
			return true
		}
		return false
	case RegionalChurnReviewStatusWarming:
		return next == RegionalChurnReviewStatusReady || next == RegionalChurnReviewStatusStopped
	case RegionalChurnReviewStatusReady:
		return next == RegionalChurnReviewStatusDraining
	case RegionalChurnReviewStatusDraining:
		return next == RegionalChurnReviewStatusStopped
	}
	return false
}

func (r *RegionalChurnReview) MoveTo(next RegionalChurnReviewStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional churn review %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalChurnReview) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", r.Code, r.Label)
}

func (r *RegionalChurnReview) ProjectedVolume() float64 {
	return math.Round((float64(r.Limit)-r.Ceiling)*100) / 100
}

func (r *RegionalChurnReview) Copy() *RegionalChurnReview {
	return &RegionalChurnReview{
		Code:      r.Code,
		Label:     r.Label,
		Quantity:  r.Quantity,
		Limit:     r.Limit,
		Unit:      r.Unit,
		Ceiling:   r.Ceiling,
		OwnerID:   r.OwnerID,
		PromoCode: r.PromoCode,
		Status:    r.Status,
	}
}

func (r *RegionalChurnReview) GroupKey() string {
	return text.Normalize(r.Unit)
}

// NewRegionalChurnReview starts a regional churn review in status idle.
func NewRegionalChurnReview(code string, label string) *RegionalChurnReview {
	return &RegionalChurnReview{
		Code:      code,
		Label:     label,
		Quantity:  0,
		Limit:     0,
		Unit:      "",
		Ceiling:   0.0,
		OwnerID:   "",
		PromoCode: "",
		Status:    RegionalChurnReviewStatusIdle,
	}
}

// RegionalChurnReviewRule is a rule a regional churn review must pass. Check returns its problems, or none.
type RegionalChurnReviewRule interface {
	Check(item *RegionalChurnReview) []string
}

type RegionalChurnReviewQuantityRangeRule struct {
	Min int
	Max int
}

var _ RegionalChurnReviewRule = (*RegionalChurnReviewQuantityRangeRule)(nil)

func (r *RegionalChurnReviewQuantityRangeRule) Check(item *RegionalChurnReview) []string {
	value := item.Quantity
	problems := []string{}
	if value < r.Min {
		problems = append(problems, fmt.Sprintf("quantity %v is below %v", value, r.Min))
	}
	if value > r.Max {
		problems = append(problems, fmt.Sprintf("quantity %v is above %v", value, r.Max))
	}
	return problems
}

type RegionalChurnReviewRequiredCodeRule struct {
	Message string
}

var _ RegionalChurnReviewRule = (*RegionalChurnReviewRequiredCodeRule)(nil)

func (r *RegionalChurnReviewRequiredCodeRule) Check(item *RegionalChurnReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalChurnReviewOwnerIDLengthRule struct {
	MaxLength int
}

var _ RegionalChurnReviewRule = (*RegionalChurnReviewOwnerIDLengthRule)(nil)

func (r *RegionalChurnReviewOwnerIDLengthRule) Check(item *RegionalChurnReview) []string {
	size := len(item.OwnerID)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalChurnReviewLabelLengthRule struct {
	MaxLength int
}

var _ RegionalChurnReviewRule = (*RegionalChurnReviewLabelLengthRule)(nil)

func (r *RegionalChurnReviewLabelLengthRule) Check(item *RegionalChurnReview) []string {
	size := len(item.Label)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalChurnReviewRequiredLabelRule struct {
	Message string
}

var _ RegionalChurnReviewRule = (*RegionalChurnReviewRequiredLabelRule)(nil)

func (r *RegionalChurnReviewRequiredLabelRule) Check(item *RegionalChurnReview) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{r.Message}
	}
	return []string{}
}

// RegionalChurnReviewValidator runs every rule of a regional churn review.
type RegionalChurnReviewValidator struct {
	Rules []RegionalChurnReviewRule
}

func (r *RegionalChurnReviewValidator) Validate(item *RegionalChurnReview) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalChurnReviewValidator) RequireValid(item *RegionalChurnReview) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalChurnReviewValidator) ValidateAll(items []*RegionalChurnReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalChurnReviewValidator() *RegionalChurnReviewValidator {
	return &RegionalChurnReviewValidator{
		Rules: []RegionalChurnReviewRule{
			&RegionalChurnReviewQuantityRangeRule{Min: 64, Max: 1000},
			&RegionalChurnReviewRequiredCodeRule{Message: "regional churn review needs a value"},
			&RegionalChurnReviewOwnerIDLengthRule{MaxLength: 80},
			&RegionalChurnReviewLabelLengthRule{MaxLength: 86400},
			&RegionalChurnReviewRequiredLabelRule{Message: "regional churn review needs an entry"},
		},
	}
}

// RegionalChurnReviewStore keeps regional churn reviews by code.
type RegionalChurnReviewStore interface {
	Find(code string) (*RegionalChurnReview, bool)
	Save(item *RegionalChurnReview)
	Remove(code string) bool
	List() []*RegionalChurnReview
}

// MemoryRegionalChurnReviewStore keeps records in memory, in the order they were first saved.
type MemoryRegionalChurnReviewStore struct {
	Items map[string]*RegionalChurnReview
	Order []string
}

var _ RegionalChurnReviewStore = (*MemoryRegionalChurnReviewStore)(nil)

func (m *MemoryRegionalChurnReviewStore) Find(code string) (*RegionalChurnReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalChurnReviewStore) Save(item *RegionalChurnReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalChurnReviewStore) Remove(code string) bool {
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

func (m *MemoryRegionalChurnReviewStore) List() []*RegionalChurnReview {
	out := []*RegionalChurnReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalChurnReviewStore() RegionalChurnReviewStore {
	return &MemoryRegionalChurnReviewStore{Items: map[string]*RegionalChurnReview{}, Order: []string{}}
}

// CachedRegionalChurnReviewStore serves reads from a short-lived cache in front of another store.
type CachedRegionalChurnReviewStore struct {
	Inner  RegionalChurnReviewStore
	Cache  *cache.TTLCache[*RegionalChurnReview]
	Hits   int
	Misses int
}

var _ RegionalChurnReviewStore = (*CachedRegionalChurnReviewStore)(nil)

func (c *CachedRegionalChurnReviewStore) Find(code string) (*RegionalChurnReview, bool) {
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

func (c *CachedRegionalChurnReviewStore) Save(item *RegionalChurnReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalChurnReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalChurnReviewStore) List() []*RegionalChurnReview {
	return c.Inner.List()
}

func NewCachedRegionalChurnReviewStore(inner RegionalChurnReviewStore, ttl int, clockValue clock.Clock) RegionalChurnReviewStore {
	return &CachedRegionalChurnReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalChurnReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalChurnReviewQuery selects regional churn reviews. Empty fields match all.
type RegionalChurnReviewQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (r *RegionalChurnReviewQuery) Matches(item *RegionalChurnReview) bool {
	if r.Unit != "" && text.Normalize(item.Unit) != text.Normalize(r.Unit) {
		return false
	}
	if item.Quantity < r.MinQuantity {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalChurnReviewQuery) Apply(items []*RegionalChurnReview) []*RegionalChurnReview {
	matched := collections.Filter(items, func(candidate *RegionalChurnReview) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalChurnReviews(store RegionalChurnReviewStore, query *RegionalChurnReviewQuery) []*RegionalChurnReview {
	return query.Apply(store.List())
}

// RegionalChurnReviewReport totals of regional churn reviews by unit.
type RegionalChurnReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (r *RegionalChurnReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(r.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return r.Totals[key] })
	return collections.Take(ranked, count)
}

func (r *RegionalChurnReviewReport) Render() string {
	tableValue := table.NewTable(r.Title, []string{"unit", "count", "total", "share"})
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

func BuildRegionalChurnReviewReport(title string, items []*RegionalChurnReview, clockValue clock.Clock) *RegionalChurnReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.ProjectedVolume()
		counts[key] += 1
	}
	return &RegionalChurnReviewReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// RegionalChurnReviewWorkflow moves regional churn reviews through their life cycle and keeps a journal of
// what it did.
type RegionalChurnReviewWorkflow struct {
	Store     RegionalChurnReviewStore
	Validator *RegionalChurnReviewValidator
	Clock     clock.Clock
	Journal   []string
}

func (r *RegionalChurnReviewWorkflow) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalChurnReviewWorkflow) Advance(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional churn review %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalChurnReviewStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (r *RegionalChurnReviewWorkflow) Retire(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional churn review %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalChurnReviewStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (r *RegionalChurnReviewWorkflow) Audit(cutoff int) int {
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

func NewRegionalChurnReviewWorkflow(store RegionalChurnReviewStore, clockValue clock.Clock) *RegionalChurnReviewWorkflow {
	return &RegionalChurnReviewWorkflow{
		Store:     store,
		Validator: DefaultRegionalChurnReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyRegionalChurnReview names the band a regional churn review score falls in.
func ClassifyRegionalChurnReview(score float64) string {
	if score < 2.5 {
		return "medium"
	}
	if score < 88.2 {
		return "ok"
	}
	return "high"
}

func RegionalChurnReviewSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 60
}

func RegionalChurnReviewWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.02
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// RegionalChurnReviewBudgetFit counts how many amounts fit in a budget of 36361.0, in order.
func RegionalChurnReviewBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 36361.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
