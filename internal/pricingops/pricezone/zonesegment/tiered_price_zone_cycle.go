package zonesegment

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

// TieredPriceZoneCycleStatus where a tiered price zone cycle is in its life cycle.
type TieredPriceZoneCycleStatus string

const (
	TieredPriceZoneCycleStatusProposed  TieredPriceZoneCycleStatus = "proposed"
	TieredPriceZoneCycleStatusApproved  TieredPriceZoneCycleStatus = "approved"
	TieredPriceZoneCycleStatusRejected  TieredPriceZoneCycleStatus = "rejected"
	TieredPriceZoneCycleStatusWithdrawn TieredPriceZoneCycleStatus = "withdrawn"
)

// TieredPriceZoneCycle is a tiered price zone cycle as the price zone team keeps it.
type TieredPriceZoneCycle struct {
	Code      string
	Label     string
	BatchSize int
	ExpiresAt int
	Budget    float64
	Aisle     string
	UnitPrice float64
	Limit     int
	Status    TieredPriceZoneCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpzc *TieredPriceZoneCycle) IsTerminal() bool {
	switch tpzc.Status {
	case TieredPriceZoneCycleStatusWithdrawn:
		return true
	}
	return false
}

func (tpzc *TieredPriceZoneCycle) CanMoveTo(next TieredPriceZoneCycleStatus) bool {
	switch tpzc.Status {
	case TieredPriceZoneCycleStatusProposed:
		switch next {
		case TieredPriceZoneCycleStatusApproved, TieredPriceZoneCycleStatusWithdrawn:
			return true
		}
		return false
	case TieredPriceZoneCycleStatusApproved:
		switch next {
		case TieredPriceZoneCycleStatusWithdrawn:
			return true
		}
		return false
	case TieredPriceZoneCycleStatusRejected:
		return next == TieredPriceZoneCycleStatusWithdrawn
	}
	return false
}

func (tpzc *TieredPriceZoneCycle) MoveTo(next TieredPriceZoneCycleStatus) error {
	if !tpzc.CanMoveTo(next) {
		return fmt.Errorf("tiered price zone cycle %v cannot move from %v to %v", tpzc.Code, tpzc.Status, next)
	}
	tpzc.Status = next
	tpzc.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (tpzc *TieredPriceZoneCycle) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", tpzc.Code, tpzc.Label)
}

func (tpzc *TieredPriceZoneCycle) EffectiveTotal() float64 {
	return math.Round((float64(tpzc.ExpiresAt)+float64(tpzc.BatchSize))*100) / 100
}

func (tpzc *TieredPriceZoneCycle) Copy() *TieredPriceZoneCycle {
	return &TieredPriceZoneCycle{
		Code:      tpzc.Code,
		Label:     tpzc.Label,
		BatchSize: tpzc.BatchSize,
		ExpiresAt: tpzc.ExpiresAt,
		Budget:    tpzc.Budget,
		Aisle:     tpzc.Aisle,
		UnitPrice: tpzc.UnitPrice,
		Limit:     tpzc.Limit,
		Status:    tpzc.Status,
	}
}

func (tpzc *TieredPriceZoneCycle) GroupKey() string {
	return text.Normalize(tpzc.Label)
}

// NewTieredPriceZoneCycle starts a tiered price zone cycle in status proposed.
func NewTieredPriceZoneCycle(code string, label string) *TieredPriceZoneCycle {
	return &TieredPriceZoneCycle{
		Code:      code,
		Label:     label,
		BatchSize: 0,
		ExpiresAt: 0,
		Budget:    0.0,
		Aisle:     "",
		UnitPrice: 0.0,
		Limit:     0,
		Status:    TieredPriceZoneCycleStatusProposed,
	}
}

// TieredPriceZoneCycleRule is a rule a tiered price zone cycle must pass. Check returns its problems, or
// none.
type TieredPriceZoneCycleRule interface {
	Check(item *TieredPriceZoneCycle) []string
}

type TieredPriceZoneCycleBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ TieredPriceZoneCycleRule = (*TieredPriceZoneCycleBatchSizeRangeRule)(nil)

func (tpzcbsrr *TieredPriceZoneCycleBatchSizeRangeRule) Check(item *TieredPriceZoneCycle) []string {
	value := item.BatchSize
	problems := []string{}
	if value < tpzcbsrr.Min {
		problems = append(problems, fmt.Sprintf("batch size %v is below %v", value, tpzcbsrr.Min))
	}
	if value > tpzcbsrr.Max {
		problems = append(problems, fmt.Sprintf("batch size %v is above %v", value, tpzcbsrr.Max))
	}
	return problems
}

type TieredPriceZoneCycleExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ TieredPriceZoneCycleRule = (*TieredPriceZoneCycleExpiresAtRangeRule)(nil)

func (tpzcearr *TieredPriceZoneCycleExpiresAtRangeRule) Check(item *TieredPriceZoneCycle) []string {
	value := item.ExpiresAt
	if value < tpzcearr.Min || value > tpzcearr.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, tpzcearr.Min, tpzcearr.Max)}
	}
	return []string{}
}

type TieredPriceZoneCycleAisleLengthRule struct {
	MaxLength int
}

var _ TieredPriceZoneCycleRule = (*TieredPriceZoneCycleAisleLengthRule)(nil)

func (tpzcalr *TieredPriceZoneCycleAisleLengthRule) Check(item *TieredPriceZoneCycle) []string {
	size := len(item.Aisle)
	if size > tpzcalr.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, tpzcalr.MaxLength)}
	}
	return []string{}
}

type TieredPriceZoneCycleBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ TieredPriceZoneCycleRule = (*TieredPriceZoneCycleBudgetRangeRule)(nil)

func (tpzcbrr *TieredPriceZoneCycleBudgetRangeRule) Check(item *TieredPriceZoneCycle) []string {
	value := item.Budget
	problems := []string{}
	if value < tpzcbrr.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, tpzcbrr.Min))
	}
	if value > tpzcbrr.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, tpzcbrr.Max))
	}
	return problems
}

type TieredPriceZoneCycleAllowedAisleRule struct {
	Allowed []string
}

var _ TieredPriceZoneCycleRule = (*TieredPriceZoneCycleAllowedAisleRule)(nil)

func (tpzcaar *TieredPriceZoneCycleAllowedAisleRule) Check(item *TieredPriceZoneCycle) []string {
	if len(tpzcaar.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(tpzcaar.Allowed, text.Normalize(item.Aisle)) {
		return []string{fmt.Sprintf("aisle %v is inconsistent", item.Aisle)}
	}
	return []string{}
}

// TieredPriceZoneCycleValidator runs every rule of a tiered price zone cycle.
type TieredPriceZoneCycleValidator struct {
	Rules []TieredPriceZoneCycleRule
}

func (tpzcv *TieredPriceZoneCycleValidator) Validate(item *TieredPriceZoneCycle) []string {
	problems := []string{}
	for _, rule := range tpzcv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpzcv *TieredPriceZoneCycleValidator) RequireValid(item *TieredPriceZoneCycle) error {
	problems := tpzcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpzcv *TieredPriceZoneCycleValidator) ValidateAll(items []*TieredPriceZoneCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpzcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPriceZoneCycleValidator() *TieredPriceZoneCycleValidator {
	return &TieredPriceZoneCycleValidator{
		Rules: []TieredPriceZoneCycleRule{
			&TieredPriceZoneCycleBatchSizeRangeRule{Min: 32, Max: 255},
			&TieredPriceZoneCycleExpiresAtRangeRule{Min: 64, Max: 1000},
			&TieredPriceZoneCycleAisleLengthRule{MaxLength: 120},
			&TieredPriceZoneCycleBudgetRangeRule{Min: 0.7, Max: 816.2},
			&TieredPriceZoneCycleAllowedAisleRule{Allowed: []string{"global", "tiered"}},
		},
	}
}

// TieredPriceZoneCycleStore keeps tiered price zone cycles by code.
type TieredPriceZoneCycleStore interface {
	Find(code string) (*TieredPriceZoneCycle, bool)
	Save(item *TieredPriceZoneCycle)
	Remove(code string) bool
	List() []*TieredPriceZoneCycle
}

// MemoryTieredPriceZoneCycleStore keeps records in memory, in the order they were first saved.
type MemoryTieredPriceZoneCycleStore struct {
	Items map[string]*TieredPriceZoneCycle
	Order []string
}

var _ TieredPriceZoneCycleStore = (*MemoryTieredPriceZoneCycleStore)(nil)

func (m *MemoryTieredPriceZoneCycleStore) Find(code string) (*TieredPriceZoneCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPriceZoneCycleStore) Save(item *TieredPriceZoneCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPriceZoneCycleStore) Remove(code string) bool {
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

func (m *MemoryTieredPriceZoneCycleStore) List() []*TieredPriceZoneCycle {
	out := []*TieredPriceZoneCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPriceZoneCycleStore() TieredPriceZoneCycleStore {
	return &MemoryTieredPriceZoneCycleStore{Items: map[string]*TieredPriceZoneCycle{}, Order: []string{}}
}

// CachedTieredPriceZoneCycleStore serves reads from a short-lived cache in front of another store.
type CachedTieredPriceZoneCycleStore struct {
	Inner  TieredPriceZoneCycleStore
	Cache  *cache.TTLCache[*TieredPriceZoneCycle]
	Hits   int
	Misses int
}

var _ TieredPriceZoneCycleStore = (*CachedTieredPriceZoneCycleStore)(nil)

func (c *CachedTieredPriceZoneCycleStore) Find(code string) (*TieredPriceZoneCycle, bool) {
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

func (c *CachedTieredPriceZoneCycleStore) Save(item *TieredPriceZoneCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPriceZoneCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPriceZoneCycleStore) List() []*TieredPriceZoneCycle {
	return c.Inner.List()
}

func NewCachedTieredPriceZoneCycleStore(inner TieredPriceZoneCycleStore, ttl int, clockValue clock.Clock) TieredPriceZoneCycleStore {
	return &CachedTieredPriceZoneCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPriceZoneCycle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPriceZoneCycleQuery selects tiered price zone cycles. Empty fields match all.
type TieredPriceZoneCycleQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (tpzcq *TieredPriceZoneCycleQuery) Matches(item *TieredPriceZoneCycle) bool {
	if tpzcq.Label != "" && text.Normalize(item.Label) != text.Normalize(tpzcq.Label) {
		return false
	}
	if item.Limit < tpzcq.MinLimit {
		return false
	}
	if len(tpzcq.Statuses) > 0 && !slices.Contains(tpzcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpzcq *TieredPriceZoneCycleQuery) Apply(items []*TieredPriceZoneCycle) []*TieredPriceZoneCycle {
	matched := collections.Filter(items, func(candidate *TieredPriceZoneCycle) bool { return tpzcq.Matches(candidate) })
	if tpzcq.Limit > 0 && len(matched) > tpzcq.Limit {
		return collections.Take(matched, tpzcq.Limit)
	}
	return matched
}

func FindTieredPriceZoneCycles(store TieredPriceZoneCycleStore, query *TieredPriceZoneCycleQuery) []*TieredPriceZoneCycle {
	return query.Apply(store.List())
}

// TieredPriceZoneCycleReport totals of tiered price zone cycles by label.
type TieredPriceZoneCycleReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (tpzcr *TieredPriceZoneCycleReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(tpzcr.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return tpzcr.Totals[key] })
	return collections.Take(ranked, count)
}

func (tpzcr *TieredPriceZoneCycleReport) Render() string {
	tableValue := table.NewTable(tpzcr.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(tpzcr.Totals)) {
		total := tpzcr.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(tpzcr.Totals)) {
		total := tpzcr.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(tpzcr.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildTieredPriceZoneCycleReport(title string, items []*TieredPriceZoneCycle, clockValue clock.Clock) *TieredPriceZoneCycleReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveTotal()
		counts[key] += 1
	}
	return &TieredPriceZoneCycleReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// TieredPriceZoneCycleService moves tiered price zone cycles through their life cycle and keeps a journal of
// what it did.
type TieredPriceZoneCycleService struct {
	Store     TieredPriceZoneCycleStore
	Validator *TieredPriceZoneCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (tpzcs *TieredPriceZoneCycleService) note(message string) {
	tpzcs.Journal = append(tpzcs.Journal, fmt.Sprintf("%v %v", tpzcs.Clock.Now(), message))
}

func (tpzcs *TieredPriceZoneCycleService) Open(code string) error {
	item, ok := tpzcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered price zone cycle %v not found", code)
	}
	if err := tpzcs.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPriceZoneCycleStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpzcs.Store.Save(item)
	tpzcs.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (tpzcs *TieredPriceZoneCycleService) Finish(code string, reason string) error {
	item, ok := tpzcs.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered price zone cycle %v not found", code)
	}
	if item.IsTerminal() {
		tpzcs.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPriceZoneCycleStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpzcs.Store.Save(item)
	tpzcs.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (tpzcs *TieredPriceZoneCycleService) Audit(cutoff int) int {
	changed := 0
	for _, item := range tpzcs.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
			continue
		}
		problems := tpzcs.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpzcs.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPriceZoneCycleService(store TieredPriceZoneCycleStore, clockValue clock.Clock) *TieredPriceZoneCycleService {
	return &TieredPriceZoneCycleService{
		Store:     store,
		Validator: DefaultTieredPriceZoneCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredPriceZoneCycleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.44
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// TieredPriceZoneCycleBudgetFit counts how many amounts fit in a budget of 27915.0, in order.
func TieredPriceZoneCycleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 27915.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyTieredPriceZoneCycle names the band a tiered price zone cycle score falls in.
func ClassifyTieredPriceZoneCycle(score float64) string {
	if score < 22.8 {
		return "elevated"
	}
	if score < 46.4 {
		return "low"
	}
	if score < 98.7 {
		return "critical"
	}
	return "high"
}
