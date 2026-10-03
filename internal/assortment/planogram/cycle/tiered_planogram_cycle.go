// Package cycle holds the tiered planogram cycle records of assortment's planogram work, and the rules,
// stores, and calculations around them.
package cycle

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// TieredPlanogramCycleStatus where a tiered planogram cycle is in its life cycle.
type TieredPlanogramCycleStatus string

const (
	TieredPlanogramCycleStatusIdle     TieredPlanogramCycleStatus = "idle"
	TieredPlanogramCycleStatusWarming  TieredPlanogramCycleStatus = "warming"
	TieredPlanogramCycleStatusReady    TieredPlanogramCycleStatus = "ready"
	TieredPlanogramCycleStatusDraining TieredPlanogramCycleStatus = "draining"
	TieredPlanogramCycleStatusStopped  TieredPlanogramCycleStatus = "stopped"
)

// TieredPlanogramCycle is a tiered planogram cycle. Its code is unique within a tenant.
type TieredPlanogramCycle struct {
	Code         string
	Name         string
	Minimum      float64
	FloorValue   float64
	Tags         []string
	LeadTimeDays int
	Brand        string
	Approved     bool
	Rate         float64
	EndsAt       int
	Status       TieredPlanogramCycleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpc *TieredPlanogramCycle) IsTerminal() bool {
	switch tpc.Status {
	case TieredPlanogramCycleStatusStopped:
		return true
	}
	return false
}

func (tpc *TieredPlanogramCycle) CanMoveTo(next TieredPlanogramCycleStatus) bool {
	switch tpc.Status {
	case TieredPlanogramCycleStatusIdle:
		return next == TieredPlanogramCycleStatusStopped
	case TieredPlanogramCycleStatusWarming:
		switch next {
		case TieredPlanogramCycleStatusStopped:
			return true
		}
		return false
	case TieredPlanogramCycleStatusReady:
		switch next {
		case TieredPlanogramCycleStatusDraining:
			return true
		}
		return false
	case TieredPlanogramCycleStatusDraining:
		return next == TieredPlanogramCycleStatusStopped
	}
	return false
}

func (tpc *TieredPlanogramCycle) MoveTo(next TieredPlanogramCycleStatus) error {
	if !tpc.CanMoveTo(next) {
		return fmt.Errorf("tiered planogram cycle %v cannot move from %v to %v", tpc.Code, tpc.Status, next)
	}
	tpc.Status = next
	tpc.EndsAt = int(time.Now().Unix())
	return nil
}

func (tpc *TieredPlanogramCycle) Label() string {
	return fmt.Sprintf("%v %v", "tiered planogram cycle", tpc.Code)
}

func (tpc *TieredPlanogramCycle) HasTag(tag string) bool {
	for _, candidate := range tpc.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (tpc *TieredPlanogramCycle) NetExposure() float64 {
	return math.Round(float64(tpc.LeadTimeDays)*float64(tpc.EndsAt)*100) / 100
}

func (tpc *TieredPlanogramCycle) Copy() *TieredPlanogramCycle {
	return &TieredPlanogramCycle{
		Code:         tpc.Code,
		Name:         tpc.Name,
		Minimum:      tpc.Minimum,
		FloorValue:   tpc.FloorValue,
		Tags:         tpc.Tags,
		LeadTimeDays: tpc.LeadTimeDays,
		Brand:        tpc.Brand,
		Approved:     tpc.Approved,
		Rate:         tpc.Rate,
		EndsAt:       tpc.EndsAt,
		Status:       tpc.Status,
	}
}

func (tpc *TieredPlanogramCycle) GroupKey() string {
	return text.Normalize(tpc.Name)
}

// NewTieredPlanogramCycle starts a tiered planogram cycle in status idle.
func NewTieredPlanogramCycle(code string, name string) *TieredPlanogramCycle {
	return &TieredPlanogramCycle{
		Code:         code,
		Name:         name,
		Minimum:      0.0,
		FloorValue:   0.0,
		Tags:         []string{},
		LeadTimeDays: 0,
		Brand:        "",
		Approved:     false,
		Rate:         0.0,
		EndsAt:       0,
		Status:       TieredPlanogramCycleStatusIdle,
	}
}

// TieredPlanogramCycleRule is a rule a tiered planogram cycle must pass. Check returns its problems, or none.
type TieredPlanogramCycleRule interface {
	Check(item *TieredPlanogramCycle) []string
}

type TieredPlanogramCycleCodePrefixRule struct {
	Prefix string
}

var _ TieredPlanogramCycleRule = (*TieredPlanogramCycleCodePrefixRule)(nil)

func (tpccpr *TieredPlanogramCycleCodePrefixRule) Check(item *TieredPlanogramCycle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(tpccpr.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", tpccpr.Prefix)}
	}
	return []string{}
}

type TieredPlanogramCycleCodeLengthRule struct {
	MaxLength int
}

var _ TieredPlanogramCycleRule = (*TieredPlanogramCycleCodeLengthRule)(nil)

func (tpcclr *TieredPlanogramCycleCodeLengthRule) Check(item *TieredPlanogramCycle) []string {
	size := len(item.Code)
	if size > tpcclr.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, tpcclr.MaxLength)}
	}
	return []string{}
}

type TieredPlanogramCycleTagsLimitRule struct {
	MaxCount int
	Banned   []string
}

var _ TieredPlanogramCycleRule = (*TieredPlanogramCycleTagsLimitRule)(nil)

func (tpctlr *TieredPlanogramCycleTagsLimitRule) Check(item *TieredPlanogramCycle) []string {
	problems := []string{}
	if len(item.Tags) > tpctlr.MaxCount {
		problems = append(problems, fmt.Sprintf("has %v tags, at most %v allowed", len(item.Tags), tpctlr.MaxCount))
	}
	for _, tag := range item.Tags {
		if slices.Contains(tpctlr.Banned, tag) {
			problems = append(problems, fmt.Sprintf("tag %v is not allowed", tag))
		}
	}
	return problems
}

type TieredPlanogramCycleMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ TieredPlanogramCycleRule = (*TieredPlanogramCycleMinimumRangeRule)(nil)

func (tpcmrr *TieredPlanogramCycleMinimumRangeRule) Check(item *TieredPlanogramCycle) []string {
	value := item.Minimum
	if value < tpcmrr.Min || value > tpcmrr.Max {
		return []string{fmt.Sprintf("minimum %v is outside %v to %v", value, tpcmrr.Min, tpcmrr.Max)}
	}
	return []string{}
}

type TieredPlanogramCycleLeadTimeDaysRangeRule struct {
	Min int
	Max int
}

var _ TieredPlanogramCycleRule = (*TieredPlanogramCycleLeadTimeDaysRangeRule)(nil)

func (tpcltdrr *TieredPlanogramCycleLeadTimeDaysRangeRule) Check(item *TieredPlanogramCycle) []string {
	value := item.LeadTimeDays
	problems := []string{}
	if value < tpcltdrr.Min {
		problems = append(problems, fmt.Sprintf("lead time days %v is below %v", value, tpcltdrr.Min))
	}
	if value > tpcltdrr.Max {
		problems = append(problems, fmt.Sprintf("lead time days %v is above %v", value, tpcltdrr.Max))
	}
	return problems
}

// TieredPlanogramCycleValidator runs every rule of a tiered planogram cycle.
type TieredPlanogramCycleValidator struct {
	Rules []TieredPlanogramCycleRule
}

func (tpcv *TieredPlanogramCycleValidator) Validate(item *TieredPlanogramCycle) []string {
	problems := []string{}
	for _, rule := range tpcv.Rules {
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

func (tpcv *TieredPlanogramCycleValidator) RequireValid(item *TieredPlanogramCycle) error {
	problems := tpcv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpcv *TieredPlanogramCycleValidator) ValidateAll(items []*TieredPlanogramCycle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpcv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPlanogramCycleValidator() *TieredPlanogramCycleValidator {
	return &TieredPlanogramCycleValidator{
		Rules: []TieredPlanogramCycleRule{
			&TieredPlanogramCycleCodePrefixRule{Prefix: "X"},
			&TieredPlanogramCycleCodeLengthRule{MaxLength: 1000},
			&TieredPlanogramCycleTagsLimitRule{MaxCount: 80, Banned: []string{}},
			&TieredPlanogramCycleMinimumRangeRule{Min: 7.7, Max: 4134.5},
			&TieredPlanogramCycleLeadTimeDaysRangeRule{Min: 255, Max: 1000},
		},
	}
}

// TieredPlanogramCycleStore keeps tiered planogram cycles by code.
type TieredPlanogramCycleStore interface {
	Find(code string) (*TieredPlanogramCycle, bool)
	Save(item *TieredPlanogramCycle)
	Remove(code string) bool
	List() []*TieredPlanogramCycle
}

// MemoryTieredPlanogramCycleStore keeps records in memory, in the order they were first saved.
type MemoryTieredPlanogramCycleStore struct {
	Items map[string]*TieredPlanogramCycle
	Order []string
}

var _ TieredPlanogramCycleStore = (*MemoryTieredPlanogramCycleStore)(nil)

func (m *MemoryTieredPlanogramCycleStore) Find(code string) (*TieredPlanogramCycle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPlanogramCycleStore) Save(item *TieredPlanogramCycle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPlanogramCycleStore) Remove(code string) bool {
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

func (m *MemoryTieredPlanogramCycleStore) List() []*TieredPlanogramCycle {
	out := []*TieredPlanogramCycle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPlanogramCycleStore() TieredPlanogramCycleStore {
	return &MemoryTieredPlanogramCycleStore{Items: map[string]*TieredPlanogramCycle{}, Order: []string{}}
}

// CachedTieredPlanogramCycleStore serves reads from a short-lived cache in front of another store.
type CachedTieredPlanogramCycleStore struct {
	Inner  TieredPlanogramCycleStore
	Cache  *cache.TTLCache[*TieredPlanogramCycle]
	Hits   int
	Misses int
}

var _ TieredPlanogramCycleStore = (*CachedTieredPlanogramCycleStore)(nil)

func (c *CachedTieredPlanogramCycleStore) Find(code string) (*TieredPlanogramCycle, bool) {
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

func (c *CachedTieredPlanogramCycleStore) Save(item *TieredPlanogramCycle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPlanogramCycleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPlanogramCycleStore) List() []*TieredPlanogramCycle {
	return c.Inner.List()
}

func NewCachedTieredPlanogramCycleStore(inner TieredPlanogramCycleStore, ttl int, clockValue clock.Clock) TieredPlanogramCycleStore {
	return &CachedTieredPlanogramCycleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPlanogramCycle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPlanogramCycleQuery selects tiered planogram cycles. Empty fields match all.
type TieredPlanogramCycleQuery struct {
	Name          string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (tpcq *TieredPlanogramCycleQuery) Matches(item *TieredPlanogramCycle) bool {
	if tpcq.Name != "" && text.Normalize(item.Name) != text.Normalize(tpcq.Name) {
		return false
	}
	if item.FloorValue < tpcq.MinFloorValue {
		return false
	}
	if len(tpcq.Statuses) > 0 && !slices.Contains(tpcq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpcq *TieredPlanogramCycleQuery) Apply(items []*TieredPlanogramCycle) []*TieredPlanogramCycle {
	matched := collections.Filter(items, func(candidate *TieredPlanogramCycle) bool { return tpcq.Matches(candidate) })
	if tpcq.Limit > 0 && len(matched) > tpcq.Limit {
		return collections.Take(matched, tpcq.Limit)
	}
	return matched
}

func FindTieredPlanogramCycles(store TieredPlanogramCycleStore, query *TieredPlanogramCycleQuery) []*TieredPlanogramCycle {
	return query.Apply(store.List())
}

// TieredPlanogramCycleView how screens and exports show a tiered planogram cycle.
type TieredPlanogramCycleView struct {
	CodeText     string
	NameText     string
	Minimum      string
	FloorValue   string
	LeadTimeDays string
	Brand        string
	Approved     string
	RateText     string
	EndsAtText   string
	StatusLabel  string
}

func ToTieredPlanogramCycleView(item *TieredPlanogramCycle) *TieredPlanogramCycleView {
	return &TieredPlanogramCycleView{
		CodeText:     item.Code,
		NameText:     item.Name,
		Minimum:      strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		FloorValue:   strconv.FormatFloat(item.FloorValue, 'f', 2, 64),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		Brand:        item.Brand,
		Approved:     fmt.Sprintf("%v", item.Approved),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		EndsAtText:   strconv.Itoa(item.EndsAt),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToTieredPlanogramCycleViews(items []*TieredPlanogramCycle) []*TieredPlanogramCycleView {
	views := []*TieredPlanogramCycleView{}
	for _, item := range items {
		views = append(views, ToTieredPlanogramCycleView(item))
	}
	return views
}

func SumTieredPlanogramCycleView(view *TieredPlanogramCycleView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedFloorValue, err := strconv.ParseFloat(view.FloorValue, 64)
	if err != nil {
		return 0, fmt.Errorf("parse floor value: %w", err)
	}
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDays)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return parsedMinimum + parsedFloorValue + float64(parsedLeadTimeDays), nil
}

// TieredPlanogramCycleManager moves tiered planogram cycles through their life cycle and keeps a journal of
// what it did.
type TieredPlanogramCycleManager struct {
	Store     TieredPlanogramCycleStore
	Validator *TieredPlanogramCycleValidator
	Clock     clock.Clock
	Journal   []string
}

func (tpcm *TieredPlanogramCycleManager) note(message string) {
	tpcm.Journal = append(tpcm.Journal, fmt.Sprintf("%v %v", tpcm.Clock.Now(), message))
}

func (tpcm *TieredPlanogramCycleManager) Start(code string) error {
	item, ok := tpcm.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered planogram cycle %v not found", code)
	}
	if err := tpcm.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(TieredPlanogramCycleStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	tpcm.Store.Save(item)
	tpcm.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (tpcm *TieredPlanogramCycleManager) Close(code string, reason string) error {
	item, ok := tpcm.Store.Find(code)
	if !ok {
		return fmt.Errorf("tiered planogram cycle %v not found", code)
	}
	if item.IsTerminal() {
		tpcm.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(TieredPlanogramCycleStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	tpcm.Store.Save(item)
	tpcm.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (tpcm *TieredPlanogramCycleManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range tpcm.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := tpcm.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		tpcm.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewTieredPlanogramCycleManager(store TieredPlanogramCycleStore, clockValue clock.Clock) *TieredPlanogramCycleManager {
	return &TieredPlanogramCycleManager{
		Store:     store,
		Validator: DefaultTieredPlanogramCycleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func TieredPlanogramCycleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

func TieredPlanogramCycleBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
