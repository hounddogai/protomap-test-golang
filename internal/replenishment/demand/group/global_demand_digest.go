package group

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

// GlobalDemandDigestStatus where a global demand digest is in its life cycle.
type GlobalDemandDigestStatus string

const (
	GlobalDemandDigestStatusNew     GlobalDemandDigestStatus = "new"
	GlobalDemandDigestStatusQueued  GlobalDemandDigestStatus = "queued"
	GlobalDemandDigestStatusRunning GlobalDemandDigestStatus = "running"
	GlobalDemandDigestStatusDone    GlobalDemandDigestStatus = "done"
	GlobalDemandDigestStatusFailed  GlobalDemandDigestStatus = "failed"
)

// GlobalDemandDigest is a global demand digest. Its code is unique within a tenant.
type GlobalDemandDigest struct {
	Code      string
	Title     string
	VendorID  string
	PromoCode string
	Brand     string
	UnitPrice float64
	Status    GlobalDemandDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDemandDigest) IsTerminal() bool {
	switch g.Status {
	case GlobalDemandDigestStatusFailed:
		return true
	}
	return false
}

func (g *GlobalDemandDigest) CanMoveTo(next GlobalDemandDigestStatus) bool {
	switch g.Status {
	case GlobalDemandDigestStatusNew:
		return next == GlobalDemandDigestStatusDone
	case GlobalDemandDigestStatusQueued:
		switch next {
		case GlobalDemandDigestStatusRunning, GlobalDemandDigestStatusFailed:
			return true
		}
		return false
	case GlobalDemandDigestStatusRunning:
		return next == GlobalDemandDigestStatusDone || next == GlobalDemandDigestStatusFailed
	case GlobalDemandDigestStatusDone:
		return next == GlobalDemandDigestStatusFailed
	}
	return false
}

func (g *GlobalDemandDigest) MoveTo(next GlobalDemandDigestStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global demand digest %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalDemandDigest) Label() string {
	return fmt.Sprintf("%v %v", "global demand digest", g.Code)
}

func (g *GlobalDemandDigest) MeasuredValue() float64 {
	return g.UnitPrice
}

func (g *GlobalDemandDigest) Copy() *GlobalDemandDigest {
	return &GlobalDemandDigest{
		Code:      g.Code,
		Title:     g.Title,
		VendorID:  g.VendorID,
		PromoCode: g.PromoCode,
		Brand:     g.Brand,
		UnitPrice: g.UnitPrice,
		Status:    g.Status,
	}
}

func (g *GlobalDemandDigest) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalDemandDigest starts a global demand digest in status new.
func NewGlobalDemandDigest(code string, title string) *GlobalDemandDigest {
	return &GlobalDemandDigest{
		Code:      code,
		Title:     title,
		VendorID:  "",
		PromoCode: "",
		Brand:     "",
		UnitPrice: 0.0,
		Status:    GlobalDemandDigestStatusNew,
	}
}

// GlobalDemandDigestRule is a rule a global demand digest must pass. Check returns its problems, or none.
type GlobalDemandDigestRule interface {
	Check(item *GlobalDemandDigest) []string
}

type GlobalDemandDigestPromoCodeLengthRule struct {
	MaxLength int
}

var _ GlobalDemandDigestRule = (*GlobalDemandDigestPromoCodeLengthRule)(nil)

func (g *GlobalDemandDigestPromoCodeLengthRule) Check(item *GlobalDemandDigest) []string {
	size := len(item.PromoCode)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("promo code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDemandDigestCodeLengthRule struct {
	MaxLength int
}

var _ GlobalDemandDigestRule = (*GlobalDemandDigestCodeLengthRule)(nil)

func (g *GlobalDemandDigestCodeLengthRule) Check(item *GlobalDemandDigest) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDemandDigestRequiredPromoCodeRule struct {
	Message string
}

var _ GlobalDemandDigestRule = (*GlobalDemandDigestRequiredPromoCodeRule)(nil)

func (g *GlobalDemandDigestRequiredPromoCodeRule) Check(item *GlobalDemandDigest) []string {
	if strings.TrimSpace(item.PromoCode) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDemandDigestRequiredCodeRule struct {
	Message string
}

var _ GlobalDemandDigestRule = (*GlobalDemandDigestRequiredCodeRule)(nil)

func (g *GlobalDemandDigestRequiredCodeRule) Check(item *GlobalDemandDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDemandDigestRequiredVendorIDRule struct {
	Message string
}

var _ GlobalDemandDigestRule = (*GlobalDemandDigestRequiredVendorIDRule)(nil)

func (g *GlobalDemandDigestRequiredVendorIDRule) Check(item *GlobalDemandDigest) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalDemandDigestValidator runs every rule of a global demand digest.
type GlobalDemandDigestValidator struct {
	Rules []GlobalDemandDigestRule
}

func (g *GlobalDemandDigestValidator) Validate(item *GlobalDemandDigest) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalDemandDigestValidator) RequireValid(item *GlobalDemandDigest) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDemandDigestValidator) ValidateAll(items []*GlobalDemandDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDemandDigestValidator() *GlobalDemandDigestValidator {
	return &GlobalDemandDigestValidator{
		Rules: []GlobalDemandDigestRule{
			&GlobalDemandDigestPromoCodeLengthRule{MaxLength: 32},
			&GlobalDemandDigestCodeLengthRule{MaxLength: 80},
			&GlobalDemandDigestRequiredPromoCodeRule{Message: "global demand digest needs a value"},
			&GlobalDemandDigestRequiredCodeRule{Message: "global demand digest needs this field"},
			&GlobalDemandDigestRequiredVendorIDRule{Message: "global demand digest needs a value"},
		},
	}
}

// GlobalDemandDigestStore keeps global demand digests by code.
type GlobalDemandDigestStore interface {
	Find(code string) (*GlobalDemandDigest, bool)
	Save(item *GlobalDemandDigest)
	Remove(code string) bool
	List() []*GlobalDemandDigest
}

// MemoryGlobalDemandDigestStore keeps records in memory, in the order they were first saved.
type MemoryGlobalDemandDigestStore struct {
	Items map[string]*GlobalDemandDigest
	Order []string
}

var _ GlobalDemandDigestStore = (*MemoryGlobalDemandDigestStore)(nil)

func (m *MemoryGlobalDemandDigestStore) Find(code string) (*GlobalDemandDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalDemandDigestStore) Save(item *GlobalDemandDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalDemandDigestStore) Remove(code string) bool {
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

func (m *MemoryGlobalDemandDigestStore) List() []*GlobalDemandDigest {
	out := []*GlobalDemandDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalDemandDigestStore() GlobalDemandDigestStore {
	return &MemoryGlobalDemandDigestStore{Items: map[string]*GlobalDemandDigest{}, Order: []string{}}
}

// CachedGlobalDemandDigestStore serves reads from a short-lived cache in front of another store.
type CachedGlobalDemandDigestStore struct {
	Inner  GlobalDemandDigestStore
	Cache  *cache.TTLCache[*GlobalDemandDigest]
	Hits   int
	Misses int
}

var _ GlobalDemandDigestStore = (*CachedGlobalDemandDigestStore)(nil)

func (c *CachedGlobalDemandDigestStore) Find(code string) (*GlobalDemandDigest, bool) {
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

func (c *CachedGlobalDemandDigestStore) Save(item *GlobalDemandDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalDemandDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalDemandDigestStore) List() []*GlobalDemandDigest {
	return c.Inner.List()
}

func NewCachedGlobalDemandDigestStore(inner GlobalDemandDigestStore, ttl int, clockValue clock.Clock) GlobalDemandDigestStore {
	return &CachedGlobalDemandDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalDemandDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalDemandDigestQuery selects global demand digests. Empty fields match all.
type GlobalDemandDigestQuery struct {
	Title        string
	MinUnitPrice float64
	Statuses     []string
	Limit        int
}

func (g *GlobalDemandDigestQuery) Matches(item *GlobalDemandDigest) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.UnitPrice < g.MinUnitPrice {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalDemandDigestQuery) Apply(items []*GlobalDemandDigest) []*GlobalDemandDigest {
	matched := collections.Filter(items, func(candidate *GlobalDemandDigest) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalDemandDigests(store GlobalDemandDigestStore, query *GlobalDemandDigestQuery) []*GlobalDemandDigest {
	return query.Apply(store.List())
}

// GlobalDemandDigestView how screens and exports show a global demand digest.
type GlobalDemandDigestView struct {
	CodeText    string
	Title       string
	VendorID    string
	PromoCode   string
	Brand       string
	UnitPrice   string
	StatusLabel string
}

func ToGlobalDemandDigestView(item *GlobalDemandDigest) *GlobalDemandDigestView {
	return &GlobalDemandDigestView{
		CodeText:    text.Truncate(item.Code, 120),
		Title:       item.Title,
		VendorID:    item.VendorID,
		PromoCode:   item.PromoCode,
		Brand:       item.Brand,
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalDemandDigestViews(items []*GlobalDemandDigest) []*GlobalDemandDigestView {
	views := []*GlobalDemandDigestView{}
	for _, item := range items {
		views = append(views, ToGlobalDemandDigestView(item))
	}
	return views
}

func SumGlobalDemandDigestView(view *GlobalDemandDigestView) (float64, error) {
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return parsedUnitPrice, nil
}

// GlobalDemandDigestReport totals of global demand digests by title.
type GlobalDemandDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (g *GlobalDemandDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(g.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return g.Totals[key] })
	return collections.Take(ranked, count)
}

func (g *GlobalDemandDigestReport) Render() string {
	tableValue := table.NewTable(g.Title, []string{"title", "count", "total", "share"})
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

func BuildGlobalDemandDigestReport(title string, items []*GlobalDemandDigest, clockValue clock.Clock) *GlobalDemandDigestReport {
	groups := collections.GroupBy(items, func(entry *GlobalDemandDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *GlobalDemandDigest) float64 { return entry.MeasuredValue() })*100) / 100
		counts[key] = len(members)
	}
	return &GlobalDemandDigestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// GlobalDemandDigestService moves global demand digests through their life cycle and keeps a journal of what
// it did.
type GlobalDemandDigestService struct {
	Store     GlobalDemandDigestStore
	Validator *GlobalDemandDigestValidator
	Clock     clock.Clock
	Journal   []string
}

func (g *GlobalDemandDigestService) note(message string) {
	g.Journal = append(g.Journal, fmt.Sprintf("%v %v", g.Clock.Now(), message))
}

func (g *GlobalDemandDigestService) Advance(code string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global demand digest %v not found", code)
	}
	if err := g.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(GlobalDemandDigestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (g *GlobalDemandDigestService) Complete(code string, reason string) error {
	item, ok := g.Store.Find(code)
	if !ok {
		return fmt.Errorf("global demand digest %v not found", code)
	}
	if item.IsTerminal() {
		g.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(GlobalDemandDigestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	g.Store.Save(item)
	g.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (g *GlobalDemandDigestService) ReviewStale(cutoff int) int {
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

func NewGlobalDemandDigestService(store GlobalDemandDigestStore, clockValue clock.Clock) *GlobalDemandDigestService {
	return &GlobalDemandDigestService{
		Store:     store,
		Validator: DefaultGlobalDemandDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func GlobalDemandDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// GlobalDemandDigestBudgetFit counts how many amounts fit in a budget of 16529.0, in order.
func GlobalDemandDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 16529.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
