package metric

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PendingWishlistAllocationStatus where a pending wishlist allocation is in its life cycle.
type PendingWishlistAllocationStatus string

const (
	PendingWishlistAllocationStatusCreated   PendingWishlistAllocationStatus = "created"
	PendingWishlistAllocationStatusValidated PendingWishlistAllocationStatus = "validated"
	PendingWishlistAllocationStatusPublished PendingWishlistAllocationStatus = "published"
	PendingWishlistAllocationStatusRetired   PendingWishlistAllocationStatus = "retired"
)

// PendingWishlistAllocation is one pending wishlist allocation, with what the planners need to act on it.
type PendingWishlistAllocation struct {
	Code     string
	Name     string
	Ratio    float64
	Title    string
	EndsAt   int
	Pinned   bool
	StartsAt int
	Status   PendingWishlistAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingWishlistAllocation) IsTerminal() bool {
	switch p.Status {
	case PendingWishlistAllocationStatusRetired:
		return true
	}
	return false
}

func (p *PendingWishlistAllocation) CanMoveTo(next PendingWishlistAllocationStatus) bool {
	switch p.Status {
	case PendingWishlistAllocationStatusCreated:
		switch next {
		case PendingWishlistAllocationStatusValidated:
			return true
		}
		return false
	case PendingWishlistAllocationStatusValidated:
		switch next {
		case PendingWishlistAllocationStatusPublished, PendingWishlistAllocationStatusRetired:
			return true
		}
		return false
	case PendingWishlistAllocationStatusPublished:
		switch next {
		case PendingWishlistAllocationStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (p *PendingWishlistAllocation) MoveTo(next PendingWishlistAllocationStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending wishlist allocation %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PendingWishlistAllocation) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Name)
}

func (p *PendingWishlistAllocation) WeightedExposure() float64 {
	return math.Round((float64(p.StartsAt)-float64(p.EndsAt))*100) / 100
}

func (p *PendingWishlistAllocation) Copy() *PendingWishlistAllocation {
	return &PendingWishlistAllocation{
		Code:     p.Code,
		Name:     p.Name,
		Ratio:    p.Ratio,
		Title:    p.Title,
		EndsAt:   p.EndsAt,
		Pinned:   p.Pinned,
		StartsAt: p.StartsAt,
		Status:   p.Status,
	}
}

func (p *PendingWishlistAllocation) GroupKey() string {
	return text.Normalize(p.Name)
}

// NewPendingWishlistAllocation starts a pending wishlist allocation in status created.
func NewPendingWishlistAllocation(code string, name string) *PendingWishlistAllocation {
	return &PendingWishlistAllocation{
		Code:     code,
		Name:     name,
		Ratio:    0.0,
		Title:    "",
		EndsAt:   0,
		Pinned:   false,
		StartsAt: 0,
		Status:   PendingWishlistAllocationStatusCreated,
	}
}

// PendingWishlistAllocationRule is a rule a pending wishlist allocation must pass. Check returns its
// problems, or none.
type PendingWishlistAllocationRule interface {
	Check(item *PendingWishlistAllocation) []string
}

type PendingWishlistAllocationPinnedGuardRule struct {
	Limit float64
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationPinnedGuardRule)(nil)

func (p *PendingWishlistAllocationPinnedGuardRule) Check(item *PendingWishlistAllocation) []string {
	if item.Pinned && item.Ratio > p.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while pinned", item.Ratio, p.Limit)}
	}
	return []string{}
}

type PendingWishlistAllocationCodePrefixRule struct {
	Prefix string
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationCodePrefixRule)(nil)

func (p *PendingWishlistAllocationCodePrefixRule) Check(item *PendingWishlistAllocation) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PendingWishlistAllocationWindowRule struct {
	MaxSpan int
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationWindowRule)(nil)

func (p *PendingWishlistAllocationWindowRule) Check(item *PendingWishlistAllocation) []string {
	if item.StartsAt > item.EndsAt {
		return []string{"starts at is after ends at"}
	}
	if p.MaxSpan > 0 && item.EndsAt-item.StartsAt > p.MaxSpan {
		return []string{fmt.Sprintf("spans more than %v seconds", p.MaxSpan)}
	}
	return []string{}
}

type PendingWishlistAllocationStartsAtRangeRule struct {
	Min int
	Max int
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationStartsAtRangeRule)(nil)

func (p *PendingWishlistAllocationStartsAtRangeRule) Check(item *PendingWishlistAllocation) []string {
	value := item.StartsAt
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("starts at %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PendingWishlistAllocationRequiredTitleRule struct {
	Message string
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationRequiredTitleRule)(nil)

func (p *PendingWishlistAllocationRequiredTitleRule) Check(item *PendingWishlistAllocation) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingWishlistAllocationCodeLengthRule struct {
	MaxLength int
}

var _ PendingWishlistAllocationRule = (*PendingWishlistAllocationCodeLengthRule)(nil)

func (p *PendingWishlistAllocationCodeLengthRule) Check(item *PendingWishlistAllocation) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PendingWishlistAllocationValidator runs every rule of a pending wishlist allocation.
type PendingWishlistAllocationValidator struct {
	Rules []PendingWishlistAllocationRule
}

func (p *PendingWishlistAllocationValidator) Validate(item *PendingWishlistAllocation) []string {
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

func (p *PendingWishlistAllocationValidator) RequireValid(item *PendingWishlistAllocation) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingWishlistAllocationValidator) ValidateAll(items []*PendingWishlistAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingWishlistAllocationValidator() *PendingWishlistAllocationValidator {
	return &PendingWishlistAllocationValidator{
		Rules: []PendingWishlistAllocationRule{
			&PendingWishlistAllocationPinnedGuardRule{Limit: 0.2},
			&PendingWishlistAllocationCodePrefixRule{Prefix: "X"},
			&PendingWishlistAllocationWindowRule{MaxSpan: 64},
			&PendingWishlistAllocationStartsAtRangeRule{Min: 1000, Max: 1000},
			&PendingWishlistAllocationRequiredTitleRule{Message: "pending wishlist allocation needs an entry"},
			&PendingWishlistAllocationCodeLengthRule{MaxLength: 64},
		},
	}
}

// PendingWishlistAllocationStore keeps pending wishlist allocations by code.
type PendingWishlistAllocationStore interface {
	Find(code string) (*PendingWishlistAllocation, bool)
	Save(item *PendingWishlistAllocation)
	Remove(code string) bool
	List() []*PendingWishlistAllocation
}

// MemoryPendingWishlistAllocationStore keeps records in memory, in the order they were first saved.
type MemoryPendingWishlistAllocationStore struct {
	Items map[string]*PendingWishlistAllocation
	Order []string
}

var _ PendingWishlistAllocationStore = (*MemoryPendingWishlistAllocationStore)(nil)

func (m *MemoryPendingWishlistAllocationStore) Find(code string) (*PendingWishlistAllocation, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingWishlistAllocationStore) Save(item *PendingWishlistAllocation) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingWishlistAllocationStore) Remove(code string) bool {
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

func (m *MemoryPendingWishlistAllocationStore) List() []*PendingWishlistAllocation {
	out := []*PendingWishlistAllocation{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingWishlistAllocationStore() PendingWishlistAllocationStore {
	return &MemoryPendingWishlistAllocationStore{
		Items: map[string]*PendingWishlistAllocation{},
		Order: []string{},
	}
}

// CachedPendingWishlistAllocationStore serves reads from a short-lived cache in front of another store.
type CachedPendingWishlistAllocationStore struct {
	Inner  PendingWishlistAllocationStore
	Cache  *cache.TTLCache[*PendingWishlistAllocation]
	Hits   int
	Misses int
}

var _ PendingWishlistAllocationStore = (*CachedPendingWishlistAllocationStore)(nil)

func (c *CachedPendingWishlistAllocationStore) Find(code string) (*PendingWishlistAllocation, bool) {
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

func (c *CachedPendingWishlistAllocationStore) Save(item *PendingWishlistAllocation) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingWishlistAllocationStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingWishlistAllocationStore) List() []*PendingWishlistAllocation {
	return c.Inner.List()
}

func NewCachedPendingWishlistAllocationStore(inner PendingWishlistAllocationStore, ttl int, clockValue clock.Clock) PendingWishlistAllocationStore {
	return &CachedPendingWishlistAllocationStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingWishlistAllocation](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingWishlistAllocationQuery selects pending wishlist allocations. Empty fields match all.
type PendingWishlistAllocationQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PendingWishlistAllocationQuery) Matches(item *PendingWishlistAllocation) bool {
	if p.Name != "" && text.Normalize(item.Name) != text.Normalize(p.Name) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingWishlistAllocationQuery) Apply(items []*PendingWishlistAllocation) []*PendingWishlistAllocation {
	matched := collections.Filter(items, func(candidate *PendingWishlistAllocation) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingWishlistAllocations(store PendingWishlistAllocationStore, query *PendingWishlistAllocationQuery) []*PendingWishlistAllocation {
	return query.Apply(store.List())
}

// PendingWishlistAllocationView how screens and exports show a pending wishlist allocation.
type PendingWishlistAllocationView struct {
	CodeText     string
	Name         string
	RatioText    string
	Title        string
	EndsAtText   string
	Pinned       string
	StartsAtText string
	StatusLabel  string
}

func ToPendingWishlistAllocationView(item *PendingWishlistAllocation) *PendingWishlistAllocationView {
	return &PendingWishlistAllocationView{
		CodeText:     text.Truncate(item.Code, 64),
		Name:         item.Name,
		RatioText:    strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Title:        item.Title,
		EndsAtText:   strconv.Itoa(item.EndsAt),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StartsAtText: strconv.Itoa(item.StartsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPendingWishlistAllocationViews(items []*PendingWishlistAllocation) []*PendingWishlistAllocationView {
	views := []*PendingWishlistAllocationView{}
	for _, item := range items {
		views = append(views, ToPendingWishlistAllocationView(item))
	}
	return views
}

func SumPendingWishlistAllocationView(view *PendingWishlistAllocationView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return parsedRatio + float64(parsedEndsAt) + float64(parsedStartsAt), nil
}

// PendingWishlistAllocationReport totals of pending wishlist allocations by name.
type PendingWishlistAllocationReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingWishlistAllocationReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingWishlistAllocationReport) Render() string {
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

func BuildPendingWishlistAllocationReport(title string, items []*PendingWishlistAllocation, clockValue clock.Clock) *PendingWishlistAllocationReport {
	groups := collections.GroupBy(items, func(entry *PendingWishlistAllocation) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *PendingWishlistAllocation) float64 { return entry.WeightedExposure() })*100) / 100
		counts[key] = len(members)
	}
	return &PendingWishlistAllocationReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingWishlistAllocationWorkflow moves pending wishlist allocations through their life cycle and keeps a
// journal of what it did.
type PendingWishlistAllocationWorkflow struct {
	Store     PendingWishlistAllocationStore
	Validator *PendingWishlistAllocationValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PendingWishlistAllocationWorkflow) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingWishlistAllocationWorkflow) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending wishlist allocation %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingWishlistAllocationStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (p *PendingWishlistAllocationWorkflow) Complete(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending wishlist allocation %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingWishlistAllocationStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (p *PendingWishlistAllocationWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPendingWishlistAllocationWorkflow(store PendingWishlistAllocationStore, clockValue clock.Clock) *PendingWishlistAllocationWorkflow {
	return &PendingWishlistAllocationWorkflow{
		Store:     store,
		Validator: DefaultPendingWishlistAllocationValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergePendingWishlistAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// PendingWishlistAllocationBudgetFit counts how many amounts fit in a budget of 1407.0, in order.
func PendingWishlistAllocationBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 1407.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingWishlistAllocationWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 2.8
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
