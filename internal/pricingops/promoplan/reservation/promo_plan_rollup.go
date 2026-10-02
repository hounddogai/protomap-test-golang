package reservation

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

// PromoPlanRollupStatus where a promo plan rollup is in its life cycle.
type PromoPlanRollupStatus string

const (
	PromoPlanRollupStatusOpen     PromoPlanRollupStatus = "open"
	PromoPlanRollupStatusInReview PromoPlanRollupStatus = "in_review"
	PromoPlanRollupStatusResolved PromoPlanRollupStatus = "resolved"
	PromoPlanRollupStatusReopened PromoPlanRollupStatus = "reopened"
	PromoPlanRollupStatusArchived PromoPlanRollupStatus = "archived"
)

// PromoPlanRollup is one promo plan rollup, with what the planners need to act on it.
type PromoPlanRollup struct {
	Code        string
	Name        string
	ExternalRef string
	Quantity    int
	VendorID    string
	BasketSize  int
	Ratio       float64
	Discount    float64
	Status      PromoPlanRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PromoPlanRollup) IsTerminal() bool {
	switch p.Status {
	case PromoPlanRollupStatusArchived:
		return true
	}
	return false
}

func (p *PromoPlanRollup) CanMoveTo(next PromoPlanRollupStatus) bool {
	switch p.Status {
	case PromoPlanRollupStatusOpen:
		switch next {
		case PromoPlanRollupStatusArchived:
			return true
		}
		return false
	case PromoPlanRollupStatusInReview:
		return next == PromoPlanRollupStatusArchived
	case PromoPlanRollupStatusResolved:
		return next == PromoPlanRollupStatusReopened || next == PromoPlanRollupStatusArchived
	case PromoPlanRollupStatusReopened:
		return next == PromoPlanRollupStatusArchived
	}
	return false
}

func (p *PromoPlanRollup) MoveTo(next PromoPlanRollupStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("promo plan rollup %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PromoPlanRollup) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Name)
}

func (p *PromoPlanRollup) AdjustedExposure() float64 {
	return math.Round((float64(p.Quantity)-float64(p.BasketSize))*100) / 100
}

func (p *PromoPlanRollup) Copy() *PromoPlanRollup {
	return &PromoPlanRollup{
		Code:        p.Code,
		Name:        p.Name,
		ExternalRef: p.ExternalRef,
		Quantity:    p.Quantity,
		VendorID:    p.VendorID,
		BasketSize:  p.BasketSize,
		Ratio:       p.Ratio,
		Discount:    p.Discount,
		Status:      p.Status,
	}
}

func (p *PromoPlanRollup) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPromoPlanRollup starts a promo plan rollup in status open.
func NewPromoPlanRollup(code string, name string) *PromoPlanRollup {
	return &PromoPlanRollup{
		Code:        code,
		Name:        name,
		ExternalRef: "",
		Quantity:    0,
		VendorID:    "",
		BasketSize:  0,
		Ratio:       0.0,
		Discount:    0.0,
		Status:      PromoPlanRollupStatusOpen,
	}
}

// PromoPlanRollupRule is a rule a promo plan rollup must pass. Check returns its problems, or none.
type PromoPlanRollupRule interface {
	Check(item *PromoPlanRollup) []string
}

type PromoPlanRollupCodeLengthRule struct {
	MaxLength int
}

var _ PromoPlanRollupRule = (*PromoPlanRollupCodeLengthRule)(nil)

func (p *PromoPlanRollupCodeLengthRule) Check(item *PromoPlanRollup) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PromoPlanRollupRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PromoPlanRollupRule = (*PromoPlanRollupRatioRangeRule)(nil)

func (p *PromoPlanRollupRatioRangeRule) Check(item *PromoPlanRollup) []string {
	value := item.Ratio
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ratio %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ratio %v is above %v", value, p.Max))
	}
	return problems
}

type PromoPlanRollupRequiredVendorIDRule struct {
	Message string
}

var _ PromoPlanRollupRule = (*PromoPlanRollupRequiredVendorIDRule)(nil)

func (p *PromoPlanRollupRequiredVendorIDRule) Check(item *PromoPlanRollup) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanRollupRequiredNameRule struct {
	Message string
}

var _ PromoPlanRollupRule = (*PromoPlanRollupRequiredNameRule)(nil)

func (p *PromoPlanRollupRequiredNameRule) Check(item *PromoPlanRollup) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PromoPlanRollupVendorIDLengthRule struct {
	MaxLength int
}

var _ PromoPlanRollupRule = (*PromoPlanRollupVendorIDLengthRule)(nil)

func (p *PromoPlanRollupVendorIDLengthRule) Check(item *PromoPlanRollup) []string {
	size := len(item.VendorID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PromoPlanRollupValidator runs every rule of a promo plan rollup.
type PromoPlanRollupValidator struct {
	Rules []PromoPlanRollupRule
}

func (p *PromoPlanRollupValidator) Validate(item *PromoPlanRollup) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PromoPlanRollupValidator) RequireValid(item *PromoPlanRollup) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PromoPlanRollupValidator) ValidateAll(items []*PromoPlanRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPromoPlanRollupValidator() *PromoPlanRollupValidator {
	return &PromoPlanRollupValidator{
		Rules: []PromoPlanRollupRule{
			&PromoPlanRollupCodeLengthRule{MaxLength: 1000},
			&PromoPlanRollupRatioRangeRule{Min: 7.0, Max: 1104.5},
			&PromoPlanRollupRequiredVendorIDRule{Message: "promo plan rollup needs an entry"},
			&PromoPlanRollupRequiredNameRule{Message: "promo plan rollup needs this field"},
			&PromoPlanRollupVendorIDLengthRule{MaxLength: 255},
		},
	}
}

// PromoPlanRollupStore keeps promo plan rollups by code.
type PromoPlanRollupStore interface {
	Find(code string) (*PromoPlanRollup, bool)
	Save(item *PromoPlanRollup)
	Remove(code string) bool
	List() []*PromoPlanRollup
}

// MemoryPromoPlanRollupStore keeps records in memory, in the order they were first saved.
type MemoryPromoPlanRollupStore struct {
	Items map[string]*PromoPlanRollup
	Order []string
}

var _ PromoPlanRollupStore = (*MemoryPromoPlanRollupStore)(nil)

func (m *MemoryPromoPlanRollupStore) Find(code string) (*PromoPlanRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPromoPlanRollupStore) Save(item *PromoPlanRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPromoPlanRollupStore) Remove(code string) bool {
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

func (m *MemoryPromoPlanRollupStore) List() []*PromoPlanRollup {
	out := []*PromoPlanRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPromoPlanRollupStore() PromoPlanRollupStore {
	return &MemoryPromoPlanRollupStore{Items: map[string]*PromoPlanRollup{}, Order: []string{}}
}

// CachedPromoPlanRollupStore serves reads from a short-lived cache in front of another store.
type CachedPromoPlanRollupStore struct {
	Inner  PromoPlanRollupStore
	Cache  *cache.TTLCache[*PromoPlanRollup]
	Hits   int
	Misses int
}

var _ PromoPlanRollupStore = (*CachedPromoPlanRollupStore)(nil)

func (c *CachedPromoPlanRollupStore) Find(code string) (*PromoPlanRollup, bool) {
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

func (c *CachedPromoPlanRollupStore) Save(item *PromoPlanRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPromoPlanRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPromoPlanRollupStore) List() []*PromoPlanRollup {
	return c.Inner.List()
}

func NewCachedPromoPlanRollupStore(inner PromoPlanRollupStore, ttl int, clockValue clock.Clock) PromoPlanRollupStore {
	return &CachedPromoPlanRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PromoPlanRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PromoPlanRollupQuery selects promo plan rollups. Empty fields match all.
type PromoPlanRollupQuery struct {
	Name     string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (p *PromoPlanRollupQuery) Matches(item *PromoPlanRollup) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.Ratio < p.MinRatio {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PromoPlanRollupQuery) Apply(items []*PromoPlanRollup) []*PromoPlanRollup {
	matched := collections.Filter(items, func(candidate *PromoPlanRollup) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPromoPlanRollups(store PromoPlanRollupStore, query *PromoPlanRollupQuery) []*PromoPlanRollup {
	return query.Apply(store.List())
}

// PromoPlanRollupView how screens and exports show a promo plan rollup.
type PromoPlanRollupView struct {
	Code        string
	NameText    string
	ExternalRef string
	Quantity    string
	VendorID    string
	BasketSize  string
	RatioText   string
	Discount    string
	StatusLabel string
}

func ToPromoPlanRollupView(item *PromoPlanRollup) *PromoPlanRollupView {
	return &PromoPlanRollupView{
		Code:        item.Code,
		NameText:    item.Name,
		ExternalRef: text.Truncate(item.ExternalRef, 64),
		Quantity:    strconv.Itoa(item.Quantity),
		VendorID:    item.VendorID,
		BasketSize:  strconv.Itoa(item.BasketSize),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Discount:    strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPromoPlanRollupViews(items []*PromoPlanRollup) []*PromoPlanRollupView {
	views := []*PromoPlanRollupView{}
	for _, item := range items {
		views = append(views, ToPromoPlanRollupView(item))
	}
	return views
}

func SumPromoPlanRollupView(view *PromoPlanRollupView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedBasketSize, err := strconv.Atoi(view.BasketSize)
	if err != nil {
		return 0, fmt.Errorf("parse basket size: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	return float64(parsedQuantity) + float64(parsedBasketSize) + parsedRatio, nil
}

// PromoPlanRollupReport totals of promo plan rollups by name.
type PromoPlanRollupReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PromoPlanRollupReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PromoPlanRollupReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"name", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPromoPlanRollupReport(title string, items []*PromoPlanRollup, clockValue clock.Clock) *PromoPlanRollupReport {
	groups := collections.GroupBy(items, func(entry *PromoPlanRollup) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PromoPlanRollup) float64 { return entry.AdjustedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PromoPlanRollupReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PromoPlanRollupWorkflow moves promo plan rollups through their life cycle and keeps a journal of what it
// did.
type PromoPlanRollupWorkflow struct {
	Store     PromoPlanRollupStore
	Validator *PromoPlanRollupValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PromoPlanRollupWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PromoPlanRollupWorkflow) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan rollup %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PromoPlanRollupStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (p *PromoPlanRollupWorkflow) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("promo plan rollup %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PromoPlanRollupStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (p *PromoPlanRollupWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPromoPlanRollupWorkflow(store PromoPlanRollupStore, clockValue clock.Clock) *PromoPlanRollupWorkflow {
	return &PromoPlanRollupWorkflow{
		Store:     store,
		Validator: DefaultPromoPlanRollupValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyPromoPlanRollup names the band a promo plan rollup score falls in.
func ClassifyPromoPlanRollup(score float64) string {
	if score < 70.9 {
		return "high"
	}
	if score < 80.8 {
		return "minimal"
	}
	return "low"
}

// ProbePromoPlanRollup runs the default retry policy against a probe that succeeds late.
func ProbePromoPlanRollup() int {
	policy := retry.DefaultPolicy("promo-plan-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// PromoPlanRollupBudgetFit counts how many amounts fit in a budget of 81145.0, in order.
func PromoPlanRollupBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81145.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
