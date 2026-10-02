package ledger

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

// GlobalShiftSegmentStatus where a global shift segment is in its life cycle.
type GlobalShiftSegmentStatus string

const (
	GlobalShiftSegmentStatusOpen     GlobalShiftSegmentStatus = "open"
	GlobalShiftSegmentStatusInReview GlobalShiftSegmentStatus = "in_review"
	GlobalShiftSegmentStatusResolved GlobalShiftSegmentStatus = "resolved"
	GlobalShiftSegmentStatusReopened GlobalShiftSegmentStatus = "reopened"
	GlobalShiftSegmentStatusArchived GlobalShiftSegmentStatus = "archived"
)

// GlobalShiftSegment is a global shift segment. Its code is unique within a tenant.
type GlobalShiftSegment struct {
	Code      string
	Label     string
	Region    string
	Currency  string
	Capacity  int
	Aisle     string
	BatchSize int
	UnitPrice float64
	PromoCode string
	Status    GlobalShiftSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalShiftSegment) IsTerminal() bool {
	switch g.Status {
	case GlobalShiftSegmentStatusArchived:
		return true
	}
	return false
}

func (g *GlobalShiftSegment) CanMoveTo(next GlobalShiftSegmentStatus) bool {
	switch g.Status {
	case GlobalShiftSegmentStatusOpen:
		switch next {
		case GlobalShiftSegmentStatusInReview, GlobalShiftSegmentStatusArchived:
			return true
		}
		return false
	case GlobalShiftSegmentStatusInReview:
		switch next {
		case GlobalShiftSegmentStatusArchived:
			return true
		}
		return false
	case GlobalShiftSegmentStatusResolved:
		return next == GlobalShiftSegmentStatusReopened
	case GlobalShiftSegmentStatusReopened:
		switch next {
		case GlobalShiftSegmentStatusArchived:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalShiftSegment) MoveTo(next GlobalShiftSegmentStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global shift segment %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalShiftSegment) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", g.Code, g.Label)
}

func (g *GlobalShiftSegment) EffectiveValue() float64 {
	return math.Round((g.UnitPrice-float64(g.Capacity))*100) / 100
}

func (g *GlobalShiftSegment) Copy() *GlobalShiftSegment {
	return &GlobalShiftSegment{
		Code:      g.Code,
		Label:     g.Label,
		Region:    g.Region,
		Currency:  g.Currency,
		Capacity:  g.Capacity,
		Aisle:     g.Aisle,
		BatchSize: g.BatchSize,
		UnitPrice: g.UnitPrice,
		PromoCode: g.PromoCode,
		Status:    g.Status,
	}
}

func (g *GlobalShiftSegment) GroupKey() string {
	return text.Normalize(g.Region)
}

// NewGlobalShiftSegment starts a global shift segment in status open.
func NewGlobalShiftSegment(code string, label string) *GlobalShiftSegment {
	return &GlobalShiftSegment{
		Code:      code,
		Label:     label,
		Region:    "",
		Currency:  "",
		Capacity:  0,
		Aisle:     "",
		BatchSize: 0,
		UnitPrice: 0.0,
		PromoCode: "",
		Status:    GlobalShiftSegmentStatusOpen,
	}
}

// GlobalShiftSegmentRule is a rule a global shift segment must pass. Check returns its problems, or none.
type GlobalShiftSegmentRule interface {
	Check(item *GlobalShiftSegment) []string
}

type GlobalShiftSegmentAllowedAisleRule struct {
	Allowed []string
}

var _ GlobalShiftSegmentRule = (*GlobalShiftSegmentAllowedAisleRule)(nil)

func (g *GlobalShiftSegmentAllowedAisleRule) Check(item *GlobalShiftSegment) []string {
	if len(g.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(g.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is too long", item.Aisle)}
	}
	return []string{}
}

type GlobalShiftSegmentCodePrefixRule struct {
	Prefix string
}

var _ GlobalShiftSegmentRule = (*GlobalShiftSegmentCodePrefixRule)(nil)

func (g *GlobalShiftSegmentCodePrefixRule) Check(item *GlobalShiftSegment) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalShiftSegmentRequiredCodeRule struct {
	Message string
}

var _ GlobalShiftSegmentRule = (*GlobalShiftSegmentRequiredCodeRule)(nil)

func (g *GlobalShiftSegmentRequiredCodeRule) Check(item *GlobalShiftSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalShiftSegmentCurrencyLengthRule struct {
	MaxLength int
}

var _ GlobalShiftSegmentRule = (*GlobalShiftSegmentCurrencyLengthRule)(nil)

func (g *GlobalShiftSegmentCurrencyLengthRule) Check(item *GlobalShiftSegment) []string {
	size := len(item.Currency)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalShiftSegmentRequiredRegionRule struct {
	Message string
}

var _ GlobalShiftSegmentRule = (*GlobalShiftSegmentRequiredRegionRule)(nil)

func (g *GlobalShiftSegmentRequiredRegionRule) Check(item *GlobalShiftSegment) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalShiftSegmentValidator runs every rule of a global shift segment.
type GlobalShiftSegmentValidator struct {
	Rules []GlobalShiftSegmentRule
}

func (g *GlobalShiftSegmentValidator) Validate(item *GlobalShiftSegment) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalShiftSegmentValidator) RequireValid(item *GlobalShiftSegment) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalShiftSegmentValidator) ValidateAll(items []*GlobalShiftSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalShiftSegmentValidator() *GlobalShiftSegmentValidator {
	return &GlobalShiftSegmentValidator{
		Rules: []GlobalShiftSegmentRule{
			&GlobalShiftSegmentAllowedAisleRule{Allowed: []string{"seasonal", "rolling", "weighted"}},
			&GlobalShiftSegmentCodePrefixRule{Prefix: "OPS"},
			&GlobalShiftSegmentRequiredCodeRule{Message: "global shift segment needs an entry"},
			&GlobalShiftSegmentCurrencyLengthRule{MaxLength: 32},
			&GlobalShiftSegmentRequiredRegionRule{Message: "global shift segment needs this field"},
		},
	}
}

// GlobalShiftSegmentStore keeps global shift segments by code.
type GlobalShiftSegmentStore interface {
	Find(code string) (*GlobalShiftSegment, bool)
	Save(item *GlobalShiftSegment)
	Remove(code string) bool
	List() []*GlobalShiftSegment
}

// MemoryGlobalShiftSegmentStore keeps records in memory, in the order they were first saved.
type MemoryGlobalShiftSegmentStore struct {
	Items map[string]*GlobalShiftSegment
	Order []string
}

var _ GlobalShiftSegmentStore = (*MemoryGlobalShiftSegmentStore)(nil)

func (m *MemoryGlobalShiftSegmentStore) Find(code string) (*GlobalShiftSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalShiftSegmentStore) Save(item *GlobalShiftSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalShiftSegmentStore) Remove(code string) bool {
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

func (m *MemoryGlobalShiftSegmentStore) List() []*GlobalShiftSegment {
	out := []*GlobalShiftSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalShiftSegmentStore() GlobalShiftSegmentStore {
	return &MemoryGlobalShiftSegmentStore{Items: map[string]*GlobalShiftSegment{}, Order: []string{}}
}

// CachedGlobalShiftSegmentStore serves reads from a short-lived cache in front of another store.
type CachedGlobalShiftSegmentStore struct {
	Inner  GlobalShiftSegmentStore
	Cache  *cache.TTLCache[*GlobalShiftSegment]
	Hits   int
	Misses int
}

var _ GlobalShiftSegmentStore = (*CachedGlobalShiftSegmentStore)(nil)

func (c *CachedGlobalShiftSegmentStore) Find(code string) (*GlobalShiftSegment, bool) {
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

func (c *CachedGlobalShiftSegmentStore) Save(item *GlobalShiftSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalShiftSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalShiftSegmentStore) List() []*GlobalShiftSegment {
	return c.Inner.List()
}

func NewCachedGlobalShiftSegmentStore(inner GlobalShiftSegmentStore, ttl int, clockValue clock.Clock) GlobalShiftSegmentStore {
	return &CachedGlobalShiftSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalShiftSegment](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalShiftSegmentQuery selects global shift segments. Empty fields match all.
type GlobalShiftSegmentQuery struct {
	Region      string
	MinCapacity int
	Statuses    []string
	Limit       int
}

func (g *GlobalShiftSegmentQuery) Matches(item *GlobalShiftSegment) bool {
	if g.Region != "" && text.Normalize(item.Region) != text.Normalize(g.Region) {
		return false
	}
	if item.Capacity < g.MinCapacity {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalShiftSegmentQuery) Apply(items []*GlobalShiftSegment) []*GlobalShiftSegment {
	matched := collections.Filter(items, func(candidate *GlobalShiftSegment) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalShiftSegments(store GlobalShiftSegmentStore, query *GlobalShiftSegmentQuery) []*GlobalShiftSegment {
	return query.Apply(store.List())
}

// GlobalShiftSegmentView how screens and exports show a global shift segment.
type GlobalShiftSegmentView struct {
	Code         string
	Label        string
	Region       string
	CurrencyText string
	Capacity     string
	AisleText    string
	BatchSize    string
	UnitPrice    string
	PromoCode    string
	StatusLabel  string
}

func ToGlobalShiftSegmentView(item *GlobalShiftSegment) *GlobalShiftSegmentView {
	return &GlobalShiftSegmentView{
		Code:         item.Code,
		Label:        text.Truncate(item.Label, 120),
		Region:       item.Region,
		CurrencyText: text.Truncate(item.Currency, 40),
		Capacity:     strconv.Itoa(item.Capacity),
		AisleText:    text.Truncate(item.Aisle, 80),
		BatchSize:    strconv.Itoa(item.BatchSize),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		PromoCode:    item.PromoCode,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalShiftSegmentViews(items []*GlobalShiftSegment) []*GlobalShiftSegmentView {
	views := []*GlobalShiftSegmentView{}
	for _, item := range items {
		views = append(views, ToGlobalShiftSegmentView(item))
	}
	return views
}

func SumGlobalShiftSegmentView(view *GlobalShiftSegmentView) (float64, error) {
	parsedCapacity, err := strconv.Atoi(view.Capacity)
	if err != nil {
		return 0, fmt.Errorf("parse capacity: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedCapacity) + float64(parsedBatchSize) + parsedUnitPrice, nil
}

// GlobalShiftSegmentReport totals of global shift segments by region.
type GlobalShiftSegmentReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalShiftSegmentReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalShiftSegmentReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(g.Totals)) {
		total := g.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(g.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildGlobalShiftSegmentReport(title string, items []*GlobalShiftSegment, clockValue clock.Clock) *GlobalShiftSegmentReport {
	groups := collections.GroupBy(items, func(entry *GlobalShiftSegment) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalShiftSegment) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalShiftSegmentReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalShiftSegmentManager moves global shift segments through their life cycle and keeps a journal of what
// it did.
type GlobalShiftSegmentManager struct {
	Store     GlobalShiftSegmentStore
	Validator *GlobalShiftSegmentValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalShiftSegmentManager) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalShiftSegmentManager) Open(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global shift segment %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalShiftSegmentStatusInReview); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is in review", code))
	return nil
}

func (g *GlobalShiftSegmentManager) Close(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global shift segment %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalShiftSegmentStatusArchived); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is archived: %v", code, reason))
	return nil
}

func (g *GlobalShiftSegmentManager) Audit(cutoff int) int {
	changed := 0
	for _, item := range g.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := g.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		g.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewGlobalShiftSegmentManager(store GlobalShiftSegmentStore, clockValue clock.Clock) *GlobalShiftSegmentManager {
	return &GlobalShiftSegmentManager{
		Store:     store,
		Validator: DefaultGlobalShiftSegmentValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// GlobalShiftSegmentBudgetFit counts how many amounts fit in a budget of 4670.0, in order.
func GlobalShiftSegmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 4670.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyGlobalShiftSegment names the band a global shift segment score falls in.
func ClassifyGlobalShiftSegment(score float64) string {
	if score < 69.6 {
		return "watch"
	}
	if score < 71.7 {
		return "high"
	}
	if score < 73.6 {
		return "low"
	}
	if score < 93.7 {
		return "medium"
	}
	return "critical"
}
