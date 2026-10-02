package profile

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

// TieredPromoPlanTargetStatus where a tiered promo plan target is in its life cycle.
type TieredPromoPlanTargetStatus string

const (
	TieredPromoPlanTargetStatusPlanned    TieredPromoPlanTargetStatus = "planned"
	TieredPromoPlanTargetStatusScheduled  TieredPromoPlanTargetStatus = "scheduled"
	TieredPromoPlanTargetStatusInProgress TieredPromoPlanTargetStatus = "in_progress"
	TieredPromoPlanTargetStatusCompleted  TieredPromoPlanTargetStatus = "completed"
	TieredPromoPlanTargetStatusCancelled  TieredPromoPlanTargetStatus = "cancelled"
)

// TieredPromoPlanTarget is one tiered promo plan target, with what the planners need to act on it.
type TieredPromoPlanTarget struct {
	Code         string
	Title        string
	OwnerID      string
	Sequence     int
	ReorderPoint int
	Brand        string
	StartsAt     int
	Budget       float64
	Name         string
	Visible      bool
	Status       TieredPromoPlanTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tppt *TieredPromoPlanTarget) IsTerminal() bool {
	switch tppt.Status {
	case TieredPromoPlanTargetStatusCancelled:
		return true
	}
	return false
}

func (tppt *TieredPromoPlanTarget) CanMoveTo(next TieredPromoPlanTargetStatus) bool {
	switch tppt.Status {
	case TieredPromoPlanTargetStatusPlanned:
		return next == TieredPromoPlanTargetStatusCompleted
	case TieredPromoPlanTargetStatusScheduled:
		switch next {
		case TieredPromoPlanTargetStatusCompleted:
			return true
		}
		return false
	case TieredPromoPlanTargetStatusInProgress:
		return next == TieredPromoPlanTargetStatusCompleted
	case TieredPromoPlanTargetStatusCompleted:
		switch next {
		case TieredPromoPlanTargetStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (tppt *TieredPromoPlanTarget) MoveTo(next TieredPromoPlanTargetStatus) error {
	if !tppt.CanMoveTo(next) {
		return fmt.Errorf("tiered promo plan target %v cannot move from %v to %v", tppt.Code, tppt.Status, next)
	}
	tppt.Status = next
	tppt.StartsAt = int(time.Now().Unix())
	return nil
}

func (tppt *TieredPromoPlanTarget) Label() string {
	return fmt.Sprintf("%v %v", "tiered promo plan target", tppt.Code)
}

func (tppt *TieredPromoPlanTarget) ProjectedVolume() float64 {
	return math.Round((tppt.Budget-float64(tppt.ReorderPoint))*100) / 100
}

func (tppt *TieredPromoPlanTarget) Copy() *TieredPromoPlanTarget {
	return &TieredPromoPlanTarget{
		Code:         tppt.Code,
		Title:        tppt.Title,
		OwnerID:      tppt.OwnerID,
		Sequence:     tppt.Sequence,
		ReorderPoint: tppt.ReorderPoint,
		Brand:        tppt.Brand,
		StartsAt:     tppt.StartsAt,
		Budget:       tppt.Budget,
		Name:         tppt.Name,
		Visible:      tppt.Visible,
		Status:       tppt.Status,
	}
}

func (tppt *TieredPromoPlanTarget) GroupKey() string {
	return text.Normalize(tppt.Title)
}

// NewTieredPromoPlanTarget starts a tiered promo plan target in status planned.
func NewTieredPromoPlanTarget(code string, title string) *TieredPromoPlanTarget {
	return &TieredPromoPlanTarget{
		Code:         code,
		Title:        title,
		OwnerID:      "",
		Sequence:     0,
		ReorderPoint: 0,
		Brand:        "",
		StartsAt:     0,
		Budget:       0.0,
		Name:         "",
		Visible:      false,
		Status:       TieredPromoPlanTargetStatusPlanned,
	}
}

// TieredPromoPlanTargetRule is a rule a tiered promo plan target must pass. Check returns its problems, or
// none.
type TieredPromoPlanTargetRule interface {
	Check(item *TieredPromoPlanTarget) []string
}

type TieredPromoPlanTargetStartsAtRangeRule struct {
	Min int
	Max int
}

var _ TieredPromoPlanTargetRule = (*TieredPromoPlanTargetStartsAtRangeRule)(nil)

func (tpptsarr *TieredPromoPlanTargetStartsAtRangeRule) Check(item *TieredPromoPlanTarget) []string {
	value := item.StartsAt
	problems := []string{}
	if value < tpptsarr.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, tpptsarr.Min))
	}
	if value > tpptsarr.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, tpptsarr.Max))
	}
	return problems
}

type TieredPromoPlanTargetOwnerIDLengthRule struct {
	MaxLength int
}

var _ TieredPromoPlanTargetRule = (*TieredPromoPlanTargetOwnerIDLengthRule)(nil)

func (tpptoilr *TieredPromoPlanTargetOwnerIDLengthRule) Check(item *TieredPromoPlanTarget) []string {
	size := len(item.OwnerID)
	if size > tpptoilr.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, tpptoilr.MaxLength)}
	}
	return []string{}
}

type TieredPromoPlanTargetBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ TieredPromoPlanTargetRule = (*TieredPromoPlanTargetBudgetRangeRule)(nil)

func (tpptbrr *TieredPromoPlanTargetBudgetRangeRule) Check(item *TieredPromoPlanTarget) []string {
	value := item.Budget
	if value < tpptbrr.Min || value > tpptbrr.Max {
		return []string{fmt.Sprintf("budget %v is outside %v to %v", value, tpptbrr.Min, tpptbrr.Max)}
	}
	return []string{}
}

type TieredPromoPlanTargetCodeLengthRule struct {
	MaxLength int
}

var _ TieredPromoPlanTargetRule = (*TieredPromoPlanTargetCodeLengthRule)(nil)

func (tpptclr *TieredPromoPlanTargetCodeLengthRule) Check(item *TieredPromoPlanTarget) []string {
	size := len(item.Code)
	if size > tpptclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tpptclr.MaxLength)}
	}
	return []string{}
}

// TieredPromoPlanTargetValidator runs every rule of a tiered promo plan target.
type TieredPromoPlanTargetValidator struct {
	Rules []TieredPromoPlanTargetRule
}

func (tpptv *TieredPromoPlanTargetValidator) Validate(item *TieredPromoPlanTarget) []string {
	problems := []string{}
	for _, rule := range tpptv.Rules {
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

func (tpptv *TieredPromoPlanTargetValidator) RequireValid(item *TieredPromoPlanTarget) error {
	problems := tpptv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpptv *TieredPromoPlanTargetValidator) ValidateAll(items []*TieredPromoPlanTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpptv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPromoPlanTargetValidator() *TieredPromoPlanTargetValidator {
	return &TieredPromoPlanTargetValidator{
		Rules: []TieredPromoPlanTargetRule{
			&TieredPromoPlanTargetStartsAtRangeRule{Min: 120, Max: 3600},
			&TieredPromoPlanTargetOwnerIDLengthRule{MaxLength: 120},
			&TieredPromoPlanTargetBudgetRangeRule{Min: 2.8, Max: 1590.3},
			&TieredPromoPlanTargetCodeLengthRule{MaxLength: 3600},
		},
	}
}

// TieredPromoPlanTargetStore keeps tiered promo plan targets by code.
type TieredPromoPlanTargetStore interface {
	Find(code string) (*TieredPromoPlanTarget, bool)
	Save(item *TieredPromoPlanTarget)
	Remove(code string) bool
	List() []*TieredPromoPlanTarget
}

// MemoryTieredPromoPlanTargetStore keeps records in memory, in the order they were first saved.
type MemoryTieredPromoPlanTargetStore struct {
	Items map[string]*TieredPromoPlanTarget
	Order []string
}

var _ TieredPromoPlanTargetStore = (*MemoryTieredPromoPlanTargetStore)(nil)

func (m *MemoryTieredPromoPlanTargetStore) Find(code string) (*TieredPromoPlanTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPromoPlanTargetStore) Save(item *TieredPromoPlanTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPromoPlanTargetStore) Remove(code string) bool {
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

func (m *MemoryTieredPromoPlanTargetStore) List() []*TieredPromoPlanTarget {
	out := []*TieredPromoPlanTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPromoPlanTargetStore() TieredPromoPlanTargetStore {
	return &MemoryTieredPromoPlanTargetStore{Items: map[string]*TieredPromoPlanTarget{}, Order: []string{}}
}

// CachedTieredPromoPlanTargetStore serves reads from a short-lived cache in front of another store.
type CachedTieredPromoPlanTargetStore struct {
	Inner  TieredPromoPlanTargetStore
	Cache  *cache.TTLCache[*TieredPromoPlanTarget]
	Hits   int
	Misses int
}

var _ TieredPromoPlanTargetStore = (*CachedTieredPromoPlanTargetStore)(nil)

func (c *CachedTieredPromoPlanTargetStore) Find(code string) (*TieredPromoPlanTarget, bool) {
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

func (c *CachedTieredPromoPlanTargetStore) Save(item *TieredPromoPlanTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPromoPlanTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPromoPlanTargetStore) List() []*TieredPromoPlanTarget {
	return c.Inner.List()
}

func NewCachedTieredPromoPlanTargetStore(inner TieredPromoPlanTargetStore, ttl int, clockValue clock.Clock) TieredPromoPlanTargetStore {
	return &CachedTieredPromoPlanTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPromoPlanTarget](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPromoPlanTargetQuery selects tiered promo plan targets. Empty fields match all.
type TieredPromoPlanTargetQuery struct {
	Title           string
	MinReorderPoint int
	Statuses        []string
	Limit           int
}

func (tpptq *TieredPromoPlanTargetQuery) Matches(item *TieredPromoPlanTarget) bool {
	if tpptq.Title != "" && text.Normalize(item.Title) != text.Normalize(tpptq.Title) {
		return false
	}
	if item.ReorderPoint < tpptq.MinReorderPoint {
		return false
	}
	if len(tpptq.Statuses) > 0 && !slices.Contains(tpptq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpptq *TieredPromoPlanTargetQuery) Apply(items []*TieredPromoPlanTarget) []*TieredPromoPlanTarget {
	matched := collections.Filter(items, func(candidate *TieredPromoPlanTarget) bool { return tpptq.Matches(candidate) })
	if tpptq.Limit > 0 && len(matched) > tpptq.Limit {
		return collections.Take(matched, tpptq.Limit)
	}
	return matched
}

func FindTieredPromoPlanTargets(store TieredPromoPlanTargetStore, query *TieredPromoPlanTargetQuery) []*TieredPromoPlanTarget {
	return query.Apply(store.List())
}

// TieredPromoPlanTargetReport totals of tiered promo plan targets by title.
type TieredPromoPlanTargetReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpptr *TieredPromoPlanTargetReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpptr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpptr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpptr *TieredPromoPlanTargetReport) Render() string {
	tableValue := table.NewTable(tpptr.Title, []string{"title", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpptr.Totals)) {
		total := tpptr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpptr.Totals)) {
		total := tpptr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpptr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredPromoPlanTargetReport(title string, items []*TieredPromoPlanTarget, clockValue clock.Clock) *TieredPromoPlanTargetReport {
	groups := collections.GroupBy(items, func(entry *TieredPromoPlanTarget) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *TieredPromoPlanTarget) float64 { return entry.ProjectedVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &TieredPromoPlanTargetReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredPromoPlanTargetCoordinator moves tiered promo plan targets through their life cycle and keeps a
// journal of what it did.
type TieredPromoPlanTargetCoordinator struct {
	Store     TieredPromoPlanTargetStore
	Validator *TieredPromoPlanTargetValidator
	Clock     clock.Clock
	Journal   []string
}

func (tpptc *TieredPromoPlanTargetCoordinator) note(message string) {
	tpptc.Journal = append(tpptc.Journal, fmt.Sprintf("%v %v", tpptc.Clock.Now(), message))
}

func (tpptc *TieredPromoPlanTargetCoordinator) Start(code string) error {
	item, ok := tpptc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered promo plan target %v not found", code)
	}
	if err := tpptc.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPromoPlanTargetStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpptc.Store.Save(item)
	tpptc.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (tpptc *TieredPromoPlanTargetCoordinator) Finish(code string, reason string) error {
	item, ok := tpptc.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered promo plan target %v not found", code)
	}
	if item.IsTerminal() {
		tpptc.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPromoPlanTargetStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpptc.Store.Save(item)
	tpptc.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (tpptc *TieredPromoPlanTargetCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range tpptc.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := tpptc.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpptc.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPromoPlanTargetCoordinator(store TieredPromoPlanTargetStore, clockValue clock.Clock) *TieredPromoPlanTargetCoordinator {
	return &TieredPromoPlanTargetCoordinator{
		Store:     store,
		Validator: DefaultTieredPromoPlanTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func MergeTieredPromoPlanTargetLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeTieredPromoPlanTargetCode puts a tiered promo plan target code in its canonical TPPT- form.
func NormalizeTieredPromoPlanTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "TPPT-") {
		return clean
	}
	return fmt.Sprintf("TPPT-%v", strings.ReplaceAll(clean, " ", "-"))
}

func TieredPromoPlanTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 2.71
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
