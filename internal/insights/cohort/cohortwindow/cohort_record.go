package cohortwindow

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CohortRecordStatus where a cohort record is in its life cycle.
type CohortRecordStatus string

const (
	CohortRecordStatusDraft     CohortRecordStatus = "draft"
	CohortRecordStatusPending   CohortRecordStatus = "pending"
	CohortRecordStatusActive    CohortRecordStatus = "active"
	CohortRecordStatusSuspended CohortRecordStatus = "suspended"
	CohortRecordStatusClosed    CohortRecordStatus = "closed"
)

// CohortRecord is a cohort record. Its code is unique within a tenant.
type CohortRecord struct {
	Code            string
	Name            string
	Score           float64
	Currency        string
	Tags            []string
	Version         int
	VendorID        string
	Channel         string
	Attempts        int
	DurationMinutes int
	Status          CohortRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortRecord) IsTerminal() bool {
	switch c.Status {
	case CohortRecordStatusClosed:
		return true
	}
	return false
}

func (c *CohortRecord) CanMoveTo(next CohortRecordStatus) bool {
	switch c.Status {
	case CohortRecordStatusDraft:
		return next == CohortRecordStatusPending || next == CohortRecordStatusClosed
	case CohortRecordStatusPending:
		return next == CohortRecordStatusClosed
	case CohortRecordStatusActive:
		return next == CohortRecordStatusSuspended
	case CohortRecordStatusSuspended:
		return next == CohortRecordStatusClosed
	}
	return false
}

func (c *CohortRecord) MoveTo(next CohortRecordStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort record %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Version += 1
	return nil
}

func (c *CohortRecord) Label() string {
	return fmt.Sprintf("%v %v", "cohort record", c.Code)
}

func (c *CohortRecord) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CohortRecord) ProjectedVolume() float64 {
	return math.Round(float64(c.Attempts)*c.Score*100) / 100
}

func (c *CohortRecord) Copy() *CohortRecord {
	return &CohortRecord{
		Code:            c.Code,
		Name:            c.Name,
		Score:           c.Score,
		Currency:        c.Currency,
		Tags:            c.Tags,
		Version:         c.Version,
		VendorID:        c.VendorID,
		Channel:         c.Channel,
		Attempts:        c.Attempts,
		DurationMinutes: c.DurationMinutes,
		Status:          c.Status,
	}
}

func (c *CohortRecord) GroupKey() string {
	return text.Normalize(c.Channel)
}

// NewCohortRecord starts a cohort record in status draft.
func NewCohortRecord(code string, name string) *CohortRecord {
	return &CohortRecord{
		Code:            code,
		Name:            name,
		Score:           0.0,
		Currency:        "",
		Tags:            []string{},
		Version:         0,
		VendorID:        "",
		Channel:         "",
		Attempts:        0,
		DurationMinutes: 0,
		Status:          CohortRecordStatusDraft,
	}
}

// CohortRecordRule is a rule a cohort record must pass. Check returns its problems, or none.
type CohortRecordRule interface {
	Check(item *CohortRecord) []string
}

type CohortRecordNameLengthRule struct {
	MaxLength int
}

var _ CohortRecordRule = (*CohortRecordNameLengthRule)(nil)

func (c *CohortRecordNameLengthRule) Check(item *CohortRecord) []string {
	size := len(item.Name)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CohortRecordRequiredCodeRule struct {
	Message string
}

var _ CohortRecordRule = (*CohortRecordRequiredCodeRule)(nil)

func (c *CohortRecordRequiredCodeRule) Check(item *CohortRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortRecordAllowedCurrencyRule struct {
	Allowed []string
}

var _ CohortRecordRule = (*CohortRecordAllowedCurrencyRule)(nil)

func (c *CohortRecordAllowedCurrencyRule) Check(item *CohortRecord) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Currency)) {
		return []string{fmt.Sprintf("currency %v is duplicated", item.Currency)}
	}
	return []string{}
}

// CohortRecordValidator runs every rule of a cohort record.
type CohortRecordValidator struct {
	Rules []CohortRecordRule
}

func (c *CohortRecordValidator) Validate(item *CohortRecord) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortRecordValidator) RequireValid(item *CohortRecord) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortRecordValidator) ValidateAll(items []*CohortRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortRecordValidator() *CohortRecordValidator {
	return &CohortRecordValidator{
		Rules: []CohortRecordRule{
			&CohortRecordNameLengthRule{MaxLength: 80},
			&CohortRecordRequiredCodeRule{Message: "cohort record needs an entry"},
			&CohortRecordAllowedCurrencyRule{Allowed: []string{"adaptive", "scheduled", "lenient"}},
		},
	}
}

// CohortRecordStore keeps cohort records by code.
type CohortRecordStore interface {
	Find(code string) (*CohortRecord, bool)
	Save(item *CohortRecord)
	Remove(code string) bool
	List() []*CohortRecord
}

// MemoryCohortRecordStore keeps records in memory, in the order they were first saved.
type MemoryCohortRecordStore struct {
	Items map[string]*CohortRecord
	Order []string
}

var _ CohortRecordStore = (*MemoryCohortRecordStore)(nil)

func (m *MemoryCohortRecordStore) Find(code string) (*CohortRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortRecordStore) Save(item *CohortRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortRecordStore) Remove(code string) bool {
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

func (m *MemoryCohortRecordStore) List() []*CohortRecord {
	out := []*CohortRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortRecordStore() CohortRecordStore {
	return &MemoryCohortRecordStore{Items: map[string]*CohortRecord{}, Order: []string{}}
}

// CachedCohortRecordStore serves reads from a short-lived cache in front of another store.
type CachedCohortRecordStore struct {
	Inner  CohortRecordStore
	Cache  *cache.TTLCache[*CohortRecord]
	Hits   int
	Misses int
}

var _ CohortRecordStore = (*CachedCohortRecordStore)(nil)

func (c *CachedCohortRecordStore) Find(code string) (*CohortRecord, bool) {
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

func (c *CachedCohortRecordStore) Save(item *CohortRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortRecordStore) List() []*CohortRecord {
	return c.Inner.List()
}

func NewCachedCohortRecordStore(inner CohortRecordStore, ttl int, clockValue clock.Clock) CohortRecordStore {
	return &CachedCohortRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortRecordQuery selects cohort records. Empty fields match all.
type CohortRecordQuery struct {
	Channel    string
	MinVersion int
	Statuses   []string
	Limit      int
}

func (c *CohortRecordQuery) Matches(item *CohortRecord) bool {
	if c.Channel != "" && text.Normalize(item.Channel) != text.Normalize(c.Channel) {
		return false
	}
	if item.Version < c.MinVersion {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortRecordQuery) Apply(items []*CohortRecord) []*CohortRecord {
	matched := collections.Filter(items, func(candidate *CohortRecord) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortRecords(store CohortRecordStore, query *CohortRecordQuery) []*CohortRecord {
	return query.Apply(store.List())
}

// CohortRecordAdjuster is one step of the cohort record calculation.
type CohortRecordAdjuster interface {
	Describe() string
	Adjust(item *CohortRecord, value float64) float64
}

type CohortRecordScoreOffsetAdjuster struct {
	Weight float64
}

var _ CohortRecordAdjuster = (*CohortRecordScoreOffsetAdjuster)(nil)

func (c *CohortRecordScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", c.Weight)
}

func (c *CohortRecordScoreOffsetAdjuster) Adjust(item *CohortRecord, value float64) float64 {
	return value + item.Score*c.Weight
}

type FlaggedCohortRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CohortRecordAdjuster = (*FlaggedCohortRecordAdjuster)(nil)

func (f *FlaggedCohortRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCohortRecordAdjuster) Adjust(item *CohortRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapCohortRecordAdjuster struct {
	Cap float64
}

var _ CohortRecordAdjuster = (*CapCohortRecordAdjuster)(nil)

func (c *CapCohortRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortRecordAdjuster) Adjust(item *CohortRecord, value float64) float64 {
	return min(value, c.Cap)
}

type ChannelCohortRecordAdjuster struct {
	Factors map[string]float64
}

var _ CohortRecordAdjuster = (*ChannelCohortRecordAdjuster)(nil)

func (c *ChannelCohortRecordAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelCohortRecordAdjuster) Adjust(item *CohortRecord, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CohortRecordEngine runs the cohort record steps in order and keeps a trace of each.
type CohortRecordEngine struct {
	Steps   []CohortRecordAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortRecordEngine) Price(item *CohortRecord) float64 {
	current := item.ProjectedVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortRecordEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortRecordEngine) EvaluateAll(items []*CohortRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Price(item)
	}
	return results
}

func DefaultCohortRecordEngine(flagsValue *flags.Registry) *CohortRecordEngine {
	return &CohortRecordEngine{
		Steps: []CohortRecordAdjuster{
			&CohortRecordScoreOffsetAdjuster{Weight: 0.12},
			&FlaggedCohortRecordAdjuster{Flags: flagsValue, Flag: "cohort-record-pending", Percent: -8.9},
			&CapCohortRecordAdjuster{Cap: 49940.0},
			&ChannelCohortRecordAdjuster{
				Factors: map[string]float64{"north": 1.11, "south": 1.02, "west": 0.95},
			},
		},
		Trace:   []string{},
		Floor:   0.6,
		Ceiling: 24543.7,
	}
}

// CohortRecordCoordinator moves cohort records through their life cycle and keeps a journal of what it did.
type CohortRecordCoordinator struct {
	Store     CohortRecordStore
	Validator *CohortRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortRecordEngine
}

func (c *CohortRecordCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortRecordCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort record %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortRecordStatusPending); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is pending", code))
	return nil
}

func (c *CohortRecordCoordinator) Retire(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort record %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortRecordStatusClosed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is closed: %v", code, reason))
	return nil
}

func (c *CohortRecordCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort record %v not found", code)
	}
	result := c.Engine.Price(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortRecordCoordinator) Sweep(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCohortRecordCoordinator(store CohortRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *CohortRecordCoordinator {
	return &CohortRecordCoordinator{
		Store:     store,
		Validator: DefaultCohortRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortRecordEngine(flagsValue),
	}
}

func CohortRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.47
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// CohortRecordBudgetFit counts how many amounts fit in a budget of 87711.0, in order.
func CohortRecordBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 87711.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
