package proposal

import (
	"fmt"
	"maps"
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

// PrimaryEndlessAisleForecastStatus where a primary endless aisle forecast is in its life cycle.
type PrimaryEndlessAisleForecastStatus string

const (
	PrimaryEndlessAisleForecastStatusIdle     PrimaryEndlessAisleForecastStatus = "idle"
	PrimaryEndlessAisleForecastStatusWarming  PrimaryEndlessAisleForecastStatus = "warming"
	PrimaryEndlessAisleForecastStatusReady    PrimaryEndlessAisleForecastStatus = "ready"
	PrimaryEndlessAisleForecastStatusDraining PrimaryEndlessAisleForecastStatus = "draining"
	PrimaryEndlessAisleForecastStatusStopped  PrimaryEndlessAisleForecastStatus = "stopped"
)

// PrimaryEndlessAisleForecast is one primary endless aisle forecast, with what the planners need to act on
// it.
type PrimaryEndlessAisleForecast struct {
	Code         string
	Title        string
	Pinned       bool
	ReorderPoint int
	SKU          string
	Tags         []string
	Active       bool
	Description  string
	Status       PrimaryEndlessAisleForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryEndlessAisleForecast) IsTerminal() bool {
	switch p.Status {
	case PrimaryEndlessAisleForecastStatusStopped:
		return true
	}
	return false
}

func (p *PrimaryEndlessAisleForecast) CanMoveTo(next PrimaryEndlessAisleForecastStatus) bool {
	switch p.Status {
	case PrimaryEndlessAisleForecastStatusIdle:
		return next == PrimaryEndlessAisleForecastStatusDraining
	case PrimaryEndlessAisleForecastStatusWarming:
		switch next {
		case PrimaryEndlessAisleForecastStatusReady, PrimaryEndlessAisleForecastStatusDraining:
			return true
		}
		return false
	case PrimaryEndlessAisleForecastStatusReady:
		return next == PrimaryEndlessAisleForecastStatusDraining
	case PrimaryEndlessAisleForecastStatusDraining:
		switch next {
		case PrimaryEndlessAisleForecastStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryEndlessAisleForecast) MoveTo(next PrimaryEndlessAisleForecastStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary endless aisle forecast %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryEndlessAisleForecast) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PrimaryEndlessAisleForecast) HasTag(tag string) bool {
	for _, candidate := range p.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (p *PrimaryEndlessAisleForecast) MeasuredValue() float64 {
	return float64(p.ReorderPoint)
}

func (p *PrimaryEndlessAisleForecast) Copy() *PrimaryEndlessAisleForecast {
	return &PrimaryEndlessAisleForecast{
		Code:         p.Code,
		Title:        p.Title,
		Pinned:       p.Pinned,
		ReorderPoint: p.ReorderPoint,
		SKU:          p.SKU,
		Tags:         p.Tags,
		Active:       p.Active,
		Description:  p.Description,
		Status:       p.Status,
	}
}

func (p *PrimaryEndlessAisleForecast) GroupKey() string {
	return text.Normalize(p.Title)
}

// NewPrimaryEndlessAisleForecast starts a primary endless aisle forecast in status idle.
func NewPrimaryEndlessAisleForecast(code string, title string) *PrimaryEndlessAisleForecast {
	return &PrimaryEndlessAisleForecast{
		Code:         code,
		Title:        title,
		Pinned:       false,
		ReorderPoint: 0,
		SKU:          "",
		Tags:         []string{},
		Active:       false,
		Description:  "",
		Status:       PrimaryEndlessAisleForecastStatusIdle,
	}
}

// PrimaryEndlessAisleForecastRule is a rule a primary endless aisle forecast must pass. Check returns its
// problems, or none.
type PrimaryEndlessAisleForecastRule interface {
	Check(item *PrimaryEndlessAisleForecast) []string
}

type PrimaryEndlessAisleForecastPinnedGuardRule struct {
	Limit int
}

var _ PrimaryEndlessAisleForecastRule = (*PrimaryEndlessAisleForecastPinnedGuardRule)(nil)

func (p *PrimaryEndlessAisleForecastPinnedGuardRule) Check(item *PrimaryEndlessAisleForecast) []string {
	if item.Pinned && item.ReorderPoint > p.Limit {
		return []string{fmt.Sprintf("reorder point %v exceeds %v while pinned", item.ReorderPoint, p.Limit)}
	}
	return []string{}
}

type PrimaryEndlessAisleForecastTitleLengthRule struct {
	MaxLength int
}

var _ PrimaryEndlessAisleForecastRule = (*PrimaryEndlessAisleForecastTitleLengthRule)(nil)

func (p *PrimaryEndlessAisleForecastTitleLengthRule) Check(item *PrimaryEndlessAisleForecast) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryEndlessAisleForecastSKULengthRule struct {
	MaxLength int
}

var _ PrimaryEndlessAisleForecastRule = (*PrimaryEndlessAisleForecastSKULengthRule)(nil)

func (p *PrimaryEndlessAisleForecastSKULengthRule) Check(item *PrimaryEndlessAisleForecast) []string {
	size := len(item.SKU)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryEndlessAisleForecastValidator runs every rule of a primary endless aisle forecast.
type PrimaryEndlessAisleForecastValidator struct {
	Rules []PrimaryEndlessAisleForecastRule
}

func (p *PrimaryEndlessAisleForecastValidator) Validate(item *PrimaryEndlessAisleForecast) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PrimaryEndlessAisleForecastValidator) RequireValid(item *PrimaryEndlessAisleForecast) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryEndlessAisleForecastValidator) ValidateAll(items []*PrimaryEndlessAisleForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryEndlessAisleForecastValidator() *PrimaryEndlessAisleForecastValidator {
	return &PrimaryEndlessAisleForecastValidator{
		Rules: []PrimaryEndlessAisleForecastRule{
			&PrimaryEndlessAisleForecastPinnedGuardRule{Limit: 3600},
			&PrimaryEndlessAisleForecastTitleLengthRule{MaxLength: 64},
			&PrimaryEndlessAisleForecastSKULengthRule{MaxLength: 80},
		},
	}
}

// PrimaryEndlessAisleForecastStore keeps primary endless aisle forecasts by code.
type PrimaryEndlessAisleForecastStore interface {
	Find(code string) (*PrimaryEndlessAisleForecast, bool)
	Save(item *PrimaryEndlessAisleForecast)
	Remove(code string) bool
	List() []*PrimaryEndlessAisleForecast
}

// MemoryPrimaryEndlessAisleForecastStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryEndlessAisleForecastStore struct {
	Items map[string]*PrimaryEndlessAisleForecast
	Order []string
}

var _ PrimaryEndlessAisleForecastStore = (*MemoryPrimaryEndlessAisleForecastStore)(nil)

func (m *MemoryPrimaryEndlessAisleForecastStore) Find(code string) (*PrimaryEndlessAisleForecast, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryEndlessAisleForecastStore) Save(item *PrimaryEndlessAisleForecast) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryEndlessAisleForecastStore) Remove(code string) bool {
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

func (m *MemoryPrimaryEndlessAisleForecastStore) List() []*PrimaryEndlessAisleForecast {
	out := []*PrimaryEndlessAisleForecast{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryEndlessAisleForecastStore() PrimaryEndlessAisleForecastStore {
	return &MemoryPrimaryEndlessAisleForecastStore{
		Items: map[string]*PrimaryEndlessAisleForecast{},
		Order: []string{},
	}
}

// CachedPrimaryEndlessAisleForecastStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryEndlessAisleForecastStore struct {
	Inner  PrimaryEndlessAisleForecastStore
	Cache  *cache.TTLCache[*PrimaryEndlessAisleForecast]
	Hits   int
	Misses int
}

var _ PrimaryEndlessAisleForecastStore = (*CachedPrimaryEndlessAisleForecastStore)(nil)

func (c *CachedPrimaryEndlessAisleForecastStore) Find(code string) (*PrimaryEndlessAisleForecast, bool) {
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

func (c *CachedPrimaryEndlessAisleForecastStore) Save(item *PrimaryEndlessAisleForecast) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryEndlessAisleForecastStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryEndlessAisleForecastStore) List() []*PrimaryEndlessAisleForecast {
	return c.Inner.List()
}

func NewCachedPrimaryEndlessAisleForecastStore(inner PrimaryEndlessAisleForecastStore, ttl int, clockValue clock.Clock) PrimaryEndlessAisleForecastStore {
	return &CachedPrimaryEndlessAisleForecastStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryEndlessAisleForecast](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryEndlessAisleForecastQuery selects primary endless aisle forecasts. Empty fields match all.
type PrimaryEndlessAisleForecastQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (p *PrimaryEndlessAisleForecastQuery) Matches(item *PrimaryEndlessAisleForecast) bool {
	if p.Title != "" && text.Normalize(item.Title) != text.Normalize(p.Title) {
		return false
	}
	if item.ReorderPoint < p.MinReorderPoint {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryEndlessAisleForecastQuery) Apply(items []*PrimaryEndlessAisleForecast) []*PrimaryEndlessAisleForecast {
	matched := collections.Filter(items, func(candidate *PrimaryEndlessAisleForecast) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryEndlessAisleForecasts(store PrimaryEndlessAisleForecastStore, query *PrimaryEndlessAisleForecastQuery) []*PrimaryEndlessAisleForecast {
	return query.Apply(store.List())
}

// PrimaryEndlessAisleForecastView how screens and exports show a primary endless aisle forecast.
type PrimaryEndlessAisleForecastView struct {
	Code             string
	Title            string
	PinnedText       string
	ReorderPointText string
	SKU              string
	Active           string
	Description      string
	StatusLabel      string
}

func ToPrimaryEndlessAisleForecastView(item *PrimaryEndlessAisleForecast) *PrimaryEndlessAisleForecastView {
	return &PrimaryEndlessAisleForecastView{
		Code:             item.Code,
		Title:            item.Title,
		PinnedText:       fmt.Sprintf("%v", item.Pinned),
		ReorderPointText: strconv.Itoa(item.ReorderPoint),
		SKU:              text.Truncate(item.SKU, 80),
		Active:           fmt.Sprintf("%v", item.Active),
		Description:      item.Description,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryEndlessAisleForecastViews(items []*PrimaryEndlessAisleForecast) []*PrimaryEndlessAisleForecastView {
	views := []*PrimaryEndlessAisleForecastView{}
	for _, item := range items {
		views = append(views, ToPrimaryEndlessAisleForecastView(item))
	}
	return views
}

func SumPrimaryEndlessAisleForecastView(view *PrimaryEndlessAisleForecastView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPointText)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	return float64(parsedReorderPoint), nil
}

// PrimaryEndlessAisleForecastReport totals of primary endless aisle forecasts by title.
type PrimaryEndlessAisleForecastReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryEndlessAisleForecastReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryEndlessAisleForecastReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"title", "count", "total", "share"})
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

func BuildPrimaryEndlessAisleForecastReport(title string, items []*PrimaryEndlessAisleForecast, clockValue clock.Clock) *PrimaryEndlessAisleForecastReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.MeasuredValue()
		counts[key] += 1
	}
	return &PrimaryEndlessAisleForecastReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryEndlessAisleForecastWorkflow moves primary endless aisle forecasts through their life cycle and
// keeps a journal of what it did.
type PrimaryEndlessAisleForecastWorkflow struct {
	Store     PrimaryEndlessAisleForecastStore
	Validator *PrimaryEndlessAisleForecastValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryEndlessAisleForecastWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryEndlessAisleForecastWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary endless aisle forecast %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryEndlessAisleForecastStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PrimaryEndlessAisleForecastWorkflow) Settle(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary endless aisle forecast %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryEndlessAisleForecastStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PrimaryEndlessAisleForecastWorkflow) Audit(cutoff int) int {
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

func NewPrimaryEndlessAisleForecastWorkflow(store PrimaryEndlessAisleForecastStore, clockValue clock.Clock) *PrimaryEndlessAisleForecastWorkflow {
	return &PrimaryEndlessAisleForecastWorkflow{
		Store:     store,
		Validator: DefaultPrimaryEndlessAisleForecastValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// NormalizePrimaryEndlessAisleForecastCode puts a primary endless aisle forecast code in its canonical PEAF-
// form.
func NormalizePrimaryEndlessAisleForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PEAF-") {
		return clean
	}
	return fmt.Sprintf("PEAF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func PrimaryEndlessAisleForecastBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// PrimaryEndlessAisleForecastBudgetFit counts how many amounts fit in a budget of 69189.0, in order.
func PrimaryEndlessAisleForecastBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69189.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PrimaryEndlessAisleForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
