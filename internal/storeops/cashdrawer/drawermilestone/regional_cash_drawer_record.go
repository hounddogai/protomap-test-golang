package drawermilestone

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// RegionalCashDrawerRecordStatus where a regional cash drawer record is in its life cycle.
type RegionalCashDrawerRecordStatus string

const (
	RegionalCashDrawerRecordStatusPlanned    RegionalCashDrawerRecordStatus = "planned"
	RegionalCashDrawerRecordStatusScheduled  RegionalCashDrawerRecordStatus = "scheduled"
	RegionalCashDrawerRecordStatusInProgress RegionalCashDrawerRecordStatus = "in_progress"
	RegionalCashDrawerRecordStatusCompleted  RegionalCashDrawerRecordStatus = "completed"
	RegionalCashDrawerRecordStatusCancelled  RegionalCashDrawerRecordStatus = "cancelled"
)

// RegionalCashDrawerRecord is a regional cash drawer record as the cash drawer team keeps it.
type RegionalCashDrawerRecord struct {
	Code         string
	Title        string
	Region       string
	Amount       float64
	Minimum      float64
	ReorderPoint int
	Attempts     int
	Ratio        float64
	Status       RegionalCashDrawerRecordStatus
}

// IsTerminal reports whether the record can no longer change status.
func (r *RegionalCashDrawerRecord) IsTerminal() bool {
	switch r.Status {
	case RegionalCashDrawerRecordStatusCancelled:
		return true
	}
	return false
}

func (r *RegionalCashDrawerRecord) CanMoveTo(next RegionalCashDrawerRecordStatus) bool {
	switch r.Status {
	case RegionalCashDrawerRecordStatusPlanned:
		return next == RegionalCashDrawerRecordStatusCancelled
	case RegionalCashDrawerRecordStatusScheduled:
		return next == RegionalCashDrawerRecordStatusInProgress || next == RegionalCashDrawerRecordStatusCancelled
	case RegionalCashDrawerRecordStatusInProgress:
		switch next {
		case RegionalCashDrawerRecordStatusCompleted, RegionalCashDrawerRecordStatusCancelled:
			return true
		}
		return false
	case RegionalCashDrawerRecordStatusCompleted:
		switch next {
		case RegionalCashDrawerRecordStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (r *RegionalCashDrawerRecord) MoveTo(next RegionalCashDrawerRecordStatus) error {
	if !r.CanMoveTo(next) {
		return fmt.Errorf("regional cash drawer record %v cannot move from %v to %v", r.Code, r.Status, next)
	}
	r.Status = next
	return nil
}

func (r *RegionalCashDrawerRecord) Label() string {
	return fmt.Sprintf("%v (%v)", r.Code, r.Title)
}

func (r *RegionalCashDrawerRecord) ProjectedExposure() float64 {
	return math.Round((r.Minimum+float64(r.Attempts))*100) / 100
}

func (r *RegionalCashDrawerRecord) Copy() *RegionalCashDrawerRecord {
	return &RegionalCashDrawerRecord{
		Code:         r.Code,
		Title:        r.Title,
		Region:       r.Region,
		Amount:       r.Amount,
		Minimum:      r.Minimum,
		ReorderPoint: r.ReorderPoint,
		Attempts:     r.Attempts,
		Ratio:        r.Ratio,
		Status:       r.Status,
	}
}

func (r *RegionalCashDrawerRecord) GroupKey() string {
	return text.Normalize(r.Region)
}

// NewRegionalCashDrawerRecord starts a regional cash drawer record in status planned.
func NewRegionalCashDrawerRecord(code string, title string) *RegionalCashDrawerRecord {
	return &RegionalCashDrawerRecord{
		Code:         code,
		Title:        title,
		Region:       "",
		Amount:       0.0,
		Minimum:      0.0,
		ReorderPoint: 0,
		Attempts:     0,
		Ratio:        0.0,
		Status:       RegionalCashDrawerRecordStatusPlanned,
	}
}

// RegionalCashDrawerRecordRule is a rule a regional cash drawer record must pass. Check returns its problems,
// or none.
type RegionalCashDrawerRecordRule interface {
	Check(item *RegionalCashDrawerRecord) []string
}

type RegionalCashDrawerRecordRequiredCodeRule struct {
	Message string
}

var _ RegionalCashDrawerRecordRule = (*RegionalCashDrawerRecordRequiredCodeRule)(nil)

func (r *RegionalCashDrawerRecordRequiredCodeRule) Check(item *RegionalCashDrawerRecord) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{r.Message}
	}
	return []string{}
}

type RegionalCashDrawerRecordRegionLengthRule struct {
	MaxLength int
}

var _ RegionalCashDrawerRecordRule = (*RegionalCashDrawerRecordRegionLengthRule)(nil)

func (r *RegionalCashDrawerRecordRegionLengthRule) Check(item *RegionalCashDrawerRecord) []string {
	size := len(item.Region)
	if size > r.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, r.MaxLength)}
	}
	return []string{}
}

type RegionalCashDrawerRecordCodePrefixRule struct {
	Prefix string
}

var _ RegionalCashDrawerRecordRule = (*RegionalCashDrawerRecordCodePrefixRule)(nil)

func (r *RegionalCashDrawerRecordCodePrefixRule) Check(item *RegionalCashDrawerRecord) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(r.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", r.Prefix)}
	}
	return []string{}
}

// RegionalCashDrawerRecordValidator runs every rule of a regional cash drawer record.
type RegionalCashDrawerRecordValidator struct {
	Rules []RegionalCashDrawerRecordRule
}

func (r *RegionalCashDrawerRecordValidator) Validate(item *RegionalCashDrawerRecord) []string {
	problems := []string{}
	for _, rule := range r.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (r *RegionalCashDrawerRecordValidator) RequireValid(item *RegionalCashDrawerRecord) error {
	problems := r.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (r *RegionalCashDrawerRecordValidator) ValidateAll(items []*RegionalCashDrawerRecord) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := r.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultRegionalCashDrawerRecordValidator() *RegionalCashDrawerRecordValidator {
	return &RegionalCashDrawerRecordValidator{
		Rules: []RegionalCashDrawerRecordRule{
			&RegionalCashDrawerRecordRequiredCodeRule{Message: "regional cash drawer record needs this field"},
			&RegionalCashDrawerRecordRegionLengthRule{MaxLength: 86400},
			&RegionalCashDrawerRecordCodePrefixRule{Prefix: "Q"},
		},
	}
}

// RegionalCashDrawerRecordStore keeps regional cash drawer records by code.
type RegionalCashDrawerRecordStore interface {
	Find(code string) (*RegionalCashDrawerRecord, bool)
	Save(item *RegionalCashDrawerRecord)
	Remove(code string) bool
	List() []*RegionalCashDrawerRecord
}

// MemoryRegionalCashDrawerRecordStore keeps records in memory, in the order they were first saved.
type MemoryRegionalCashDrawerRecordStore struct {
	Items map[string]*RegionalCashDrawerRecord
	Order []string
}

var _ RegionalCashDrawerRecordStore = (*MemoryRegionalCashDrawerRecordStore)(nil)

func (m *MemoryRegionalCashDrawerRecordStore) Find(code string) (*RegionalCashDrawerRecord, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryRegionalCashDrawerRecordStore) Save(item *RegionalCashDrawerRecord) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryRegionalCashDrawerRecordStore) Remove(code string) bool {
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

func (m *MemoryRegionalCashDrawerRecordStore) List() []*RegionalCashDrawerRecord {
	out := []*RegionalCashDrawerRecord{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryRegionalCashDrawerRecordStore() RegionalCashDrawerRecordStore {
	return &MemoryRegionalCashDrawerRecordStore{
		Items: map[string]*RegionalCashDrawerRecord{},
		Order: []string{},
	}
}

// CachedRegionalCashDrawerRecordStore serves reads from a short-lived cache in front of another store.
type CachedRegionalCashDrawerRecordStore struct {
	Inner  RegionalCashDrawerRecordStore
	Cache  *cache.TTLCache[*RegionalCashDrawerRecord]
	Hits   int
	Misses int
}

var _ RegionalCashDrawerRecordStore = (*CachedRegionalCashDrawerRecordStore)(nil)

func (c *CachedRegionalCashDrawerRecordStore) Find(code string) (*RegionalCashDrawerRecord, bool) {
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

func (c *CachedRegionalCashDrawerRecordStore) Save(item *RegionalCashDrawerRecord) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedRegionalCashDrawerRecordStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedRegionalCashDrawerRecordStore) List() []*RegionalCashDrawerRecord {
	return c.Inner.List()
}

func NewCachedRegionalCashDrawerRecordStore(inner RegionalCashDrawerRecordStore, ttl int, clockValue clock.Clock) RegionalCashDrawerRecordStore {
	return &CachedRegionalCashDrawerRecordStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*RegionalCashDrawerRecord](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// RegionalCashDrawerRecordQuery selects regional cash drawer records. Empty fields match all.
type RegionalCashDrawerRecordQuery struct {
	Region   string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (r *RegionalCashDrawerRecordQuery) Matches(item *RegionalCashDrawerRecord) bool {
	if r.Region != "" && text.Normalize(item.Region) != text.Normalize(r.Region) {
		return false
	}
	if item.Ratio < r.MinRatio {
		return false
	}
	if len(r.Statuses) > 0 && !slices.Contains(r.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (r *RegionalCashDrawerRecordQuery) Apply(items []*RegionalCashDrawerRecord) []*RegionalCashDrawerRecord {
	matched := collections.Filter(items, func(candidate *RegionalCashDrawerRecord) bool { return r.Matches(candidate) })
	if r.Limit > 0 && len(matched) > r.Limit {
		return collections.Take(matched, r.Limit)
	}
	return matched
}

func FindRegionalCashDrawerRecords(store RegionalCashDrawerRecordStore, query *RegionalCashDrawerRecordQuery) []*RegionalCashDrawerRecord {
	return query.Apply(store.List())
}

// RegionalCashDrawerRecordStep is one step of the regional cash drawer record calculation.
type RegionalCashDrawerRecordStep interface {
	Describe() string
	Adjust(item *RegionalCashDrawerRecord, value float64) float64
}

type MinimumRegionalCashDrawerRecordAdjuster struct {
	Minimum float64
}

var _ RegionalCashDrawerRecordStep = (*MinimumRegionalCashDrawerRecordAdjuster)(nil)

func (m *MinimumRegionalCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumRegionalCashDrawerRecordAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type RegionalCashDrawerRecordReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ RegionalCashDrawerRecordStep = (*RegionalCashDrawerRecordReorderPointOffsetAdjuster)(nil)

func (r *RegionalCashDrawerRecordReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", r.Weight)
}

func (r *RegionalCashDrawerRecordReorderPointOffsetAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	return value + float64(item.ReorderPoint)*r.Weight
}

type CapRegionalCashDrawerRecordAdjuster struct {
	Cap float64
}

var _ RegionalCashDrawerRecordStep = (*CapRegionalCashDrawerRecordAdjuster)(nil)

func (c *CapRegionalCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapRegionalCashDrawerRecordAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingRegionalCashDrawerRecordAdjuster struct {
	Step float64
}

var _ RegionalCashDrawerRecordStep = (*RoundingRegionalCashDrawerRecordAdjuster)(nil)

func (r *RoundingRegionalCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingRegionalCashDrawerRecordAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentRegionalCashDrawerRecordAdjuster struct {
	Percent float64
}

var _ RegionalCashDrawerRecordStep = (*PercentRegionalCashDrawerRecordAdjuster)(nil)

func (p *PercentRegionalCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentRegionalCashDrawerRecordAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedRegionalCashDrawerRecordAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ RegionalCashDrawerRecordStep = (*FlaggedRegionalCashDrawerRecordAdjuster)(nil)

func (f *FlaggedRegionalCashDrawerRecordAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedRegionalCashDrawerRecordAdjuster) Adjust(item *RegionalCashDrawerRecord, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// RegionalCashDrawerRecordEngine runs the regional cash drawer record steps in order and keeps a trace of
// each.
type RegionalCashDrawerRecordEngine struct {
	Steps   []RegionalCashDrawerRecordStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (r *RegionalCashDrawerRecordEngine) Compute(item *RegionalCashDrawerRecord) float64 {
	current := item.ProjectedExposure()
	r.Trace = []string{}
	for _, step := range r.Steps {
		next := step.Adjust(item, current)
		r.Trace = append(r.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, r.Floor, r.Ceiling)
}

func (r *RegionalCashDrawerRecordEngine) Explain() string {
	return strings.Join(r.Trace, "\n")
}

func (r *RegionalCashDrawerRecordEngine) EvaluateAll(items []*RegionalCashDrawerRecord) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = r.Compute(item)
	}
	return results
}

func DefaultRegionalCashDrawerRecordEngine(flagsValue *flags.Registry) *RegionalCashDrawerRecordEngine {
	return &RegionalCashDrawerRecordEngine{
		Steps: []RegionalCashDrawerRecordStep{
			&MinimumRegionalCashDrawerRecordAdjuster{Minimum: 34.6},
			&RegionalCashDrawerRecordReorderPointOffsetAdjuster{Weight: 0.67},
			&CapRegionalCashDrawerRecordAdjuster{Cap: 20459.0},
			&RoundingRegionalCashDrawerRecordAdjuster{Step: 1.0},
			&PercentRegionalCashDrawerRecordAdjuster{Percent: 3.2},
			&FlaggedRegionalCashDrawerRecordAdjuster{
				Flags:   flagsValue,
				Flag:    "regional-cash-drawer-record-pending",
				Percent: 6.0,
			},
		},
		Trace:   []string{},
		Floor:   0.9,
		Ceiling: 85684.9,
	}
}

// RegionalCashDrawerRecordManager moves regional cash drawer records through their life cycle and keeps a
// journal of what it did.
type RegionalCashDrawerRecordManager struct {
	Store     RegionalCashDrawerRecordStore
	Validator *RegionalCashDrawerRecordValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *RegionalCashDrawerRecordEngine
}

func (r *RegionalCashDrawerRecordManager) note(message string) {
	r.Journal = append(r.Journal, fmt.Sprintf("%v %v", r.Clock.Now(), message))
}

func (r *RegionalCashDrawerRecordManager) Submit(code string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional cash drawer record %v not found", code)
	}
	if err := r.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(RegionalCashDrawerRecordStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (r *RegionalCashDrawerRecordManager) Finish(code string, reason string) error {
	item, ok := r.Store.Find(code)
	if !ok {
		return fmt.Errorf("regional cash drawer record %v not found", code)
	}
	if item.IsTerminal() {
		r.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(RegionalCashDrawerRecordStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.Store.Save(item)
	r.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (r *RegionalCashDrawerRecordManager) Estimate(code string) (float64, error) {
	item, ok := r.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("regional cash drawer record %v not found", code)
	}
	result := r.Engine.Compute(item)
	r.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (r *RegionalCashDrawerRecordManager) Sweep(cutoff int) int {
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

func NewRegionalCashDrawerRecordManager(store RegionalCashDrawerRecordStore, clockValue clock.Clock, flagsValue *flags.Registry) *RegionalCashDrawerRecordManager {
	return &RegionalCashDrawerRecordManager{
		Store:     store,
		Validator: DefaultRegionalCashDrawerRecordValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultRegionalCashDrawerRecordEngine(flagsValue),
	}
}

func RegionalCashDrawerRecordWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 0.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeRegionalCashDrawerRecord runs the default retry policy against a probe that succeeds late.
func ProbeRegionalCashDrawerRecord() int {
	policy := retry.DefaultPolicy("regional-cash-drawer-record")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeRegionalCashDrawerRecordCode puts a regional cash drawer record code in its canonical RCDR- form.
func NormalizeRegionalCashDrawerRecordCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "RCDR-") {
		return clean
	}
	return fmt.Sprintf("RCDR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func RegionalCashDrawerRecordSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
