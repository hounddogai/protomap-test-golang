package draft

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ScheduledShipFromStoreAuditStatus where a scheduled ship from store audit is in its life cycle.
type ScheduledShipFromStoreAuditStatus string

const (
	ScheduledShipFromStoreAuditStatusIdle     ScheduledShipFromStoreAuditStatus = "idle"
	ScheduledShipFromStoreAuditStatusWarming  ScheduledShipFromStoreAuditStatus = "warming"
	ScheduledShipFromStoreAuditStatusReady    ScheduledShipFromStoreAuditStatus = "ready"
	ScheduledShipFromStoreAuditStatusDraining ScheduledShipFromStoreAuditStatus = "draining"
	ScheduledShipFromStoreAuditStatusStopped  ScheduledShipFromStoreAuditStatus = "stopped"
)

// ScheduledShipFromStoreAudit is one scheduled ship from store audit, with what the planners need to act on
// it.
type ScheduledShipFromStoreAudit struct {
	Code       string
	Title      string
	Archived   bool
	Ceiling    float64
	Attributes map[string]string
	Status     ScheduledShipFromStoreAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledShipFromStoreAudit) IsTerminal() bool {
	switch s.Status {
	case ScheduledShipFromStoreAuditStatusStopped:
		return true
	}
	return false
}

func (s *ScheduledShipFromStoreAudit) CanMoveTo(next ScheduledShipFromStoreAuditStatus) bool {
	switch s.Status {
	case ScheduledShipFromStoreAuditStatusIdle:
		return next == ScheduledShipFromStoreAuditStatusDraining
	case ScheduledShipFromStoreAuditStatusWarming:
		return next == ScheduledShipFromStoreAuditStatusDraining
	case ScheduledShipFromStoreAuditStatusReady:
		switch next {
		case ScheduledShipFromStoreAuditStatusDraining:
			return true
		}
		return false
	case ScheduledShipFromStoreAuditStatusDraining:
		switch next {
		case ScheduledShipFromStoreAuditStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (s *ScheduledShipFromStoreAudit) MoveTo(next ScheduledShipFromStoreAuditStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled ship from store audit %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	return nil
}

func (s *ScheduledShipFromStoreAudit) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Title)
}

func (s *ScheduledShipFromStoreAudit) Attribute(key string, fallback string) string {
	found, ok := s.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (s *ScheduledShipFromStoreAudit) MeasuredValue() float64 {
	return s.Ceiling
}

func (s *ScheduledShipFromStoreAudit) Copy() *ScheduledShipFromStoreAudit {
	return &ScheduledShipFromStoreAudit{
		Code:       s.Code,
		Title:      s.Title,
		Archived:   s.Archived,
		Ceiling:    s.Ceiling,
		Attributes: s.Attributes,
		Status:     s.Status,
	}
}

func (s *ScheduledShipFromStoreAudit) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledShipFromStoreAudit starts a scheduled ship from store audit in status idle.
func NewScheduledShipFromStoreAudit(code string, title string) *ScheduledShipFromStoreAudit {
	return &ScheduledShipFromStoreAudit{
		Code:       code,
		Title:      title,
		Archived:   false,
		Ceiling:    0.0,
		Attributes: map[string]string{},
		Status:     ScheduledShipFromStoreAuditStatusIdle,
	}
}

// ScheduledShipFromStoreAuditRule is a rule a scheduled ship from store audit must pass. Check returns its
// problems, or none.
type ScheduledShipFromStoreAuditRule interface {
	Check(item *ScheduledShipFromStoreAudit) []string
}

type ScheduledShipFromStoreAuditCodeLengthRule struct {
	MaxLength int
}

var _ ScheduledShipFromStoreAuditRule = (*ScheduledShipFromStoreAuditCodeLengthRule)(nil)

func (s *ScheduledShipFromStoreAuditCodeLengthRule) Check(item *ScheduledShipFromStoreAudit) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type ScheduledShipFromStoreAuditCodePrefixRule struct {
	Prefix string
}

var _ ScheduledShipFromStoreAuditRule = (*ScheduledShipFromStoreAuditCodePrefixRule)(nil)

func (s *ScheduledShipFromStoreAuditCodePrefixRule) Check(item *ScheduledShipFromStoreAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(s.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", s.Prefix)}
	}
	return []string{}
}

type ScheduledShipFromStoreAuditRequiredCodeRule struct {
	Message string
}

var _ ScheduledShipFromStoreAuditRule = (*ScheduledShipFromStoreAuditRequiredCodeRule)(nil)

func (s *ScheduledShipFromStoreAuditRequiredCodeRule) Check(item *ScheduledShipFromStoreAudit) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// ScheduledShipFromStoreAuditValidator runs every rule of a scheduled ship from store audit.
type ScheduledShipFromStoreAuditValidator struct {
	Rules []ScheduledShipFromStoreAuditRule
}

func (s *ScheduledShipFromStoreAuditValidator) Validate(item *ScheduledShipFromStoreAudit) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *ScheduledShipFromStoreAuditValidator) RequireValid(item *ScheduledShipFromStoreAudit) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *ScheduledShipFromStoreAuditValidator) ValidateAll(items []*ScheduledShipFromStoreAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultScheduledShipFromStoreAuditValidator() *ScheduledShipFromStoreAuditValidator {
	return &ScheduledShipFromStoreAuditValidator{
		Rules: []ScheduledShipFromStoreAuditRule{
			&ScheduledShipFromStoreAuditCodeLengthRule{MaxLength: 120},
			&ScheduledShipFromStoreAuditCodePrefixRule{Prefix: "ACM"},
			&ScheduledShipFromStoreAuditRequiredCodeRule{
				Message: "scheduled ship from store audit needs an entry",
			},
		},
	}
}

// ScheduledShipFromStoreAuditStore keeps scheduled ship from store audits by code.
type ScheduledShipFromStoreAuditStore interface {
	Find(code string) (*ScheduledShipFromStoreAudit, bool)
	Save(item *ScheduledShipFromStoreAudit)
	Remove(code string) bool
	List() []*ScheduledShipFromStoreAudit
}

// MemoryScheduledShipFromStoreAuditStore keeps records in memory, in the order they were first saved.
type MemoryScheduledShipFromStoreAuditStore struct {
	Items map[string]*ScheduledShipFromStoreAudit
	Order []string
}

var _ ScheduledShipFromStoreAuditStore = (*MemoryScheduledShipFromStoreAuditStore)(nil)

func (m *MemoryScheduledShipFromStoreAuditStore) Find(code string) (*ScheduledShipFromStoreAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledShipFromStoreAuditStore) Save(item *ScheduledShipFromStoreAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledShipFromStoreAuditStore) Remove(code string) bool {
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

func (m *MemoryScheduledShipFromStoreAuditStore) List() []*ScheduledShipFromStoreAudit {
	out := []*ScheduledShipFromStoreAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledShipFromStoreAuditStore() ScheduledShipFromStoreAuditStore {
	return &MemoryScheduledShipFromStoreAuditStore{
		Items: map[string]*ScheduledShipFromStoreAudit{},
		Order: []string{},
	}
}

// CachedScheduledShipFromStoreAuditStore serves reads from a short-lived cache in front of another store.
type CachedScheduledShipFromStoreAuditStore struct {
	Inner  ScheduledShipFromStoreAuditStore
	Cache  *cache.TTLCache[*ScheduledShipFromStoreAudit]
	Hits   int
	Misses int
}

var _ ScheduledShipFromStoreAuditStore = (*CachedScheduledShipFromStoreAuditStore)(nil)

func (c *CachedScheduledShipFromStoreAuditStore) Find(code string) (*ScheduledShipFromStoreAudit, bool) {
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

func (c *CachedScheduledShipFromStoreAuditStore) Save(item *ScheduledShipFromStoreAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledShipFromStoreAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledShipFromStoreAuditStore) List() []*ScheduledShipFromStoreAudit {
	return c.Inner.List()
}

func NewCachedScheduledShipFromStoreAuditStore(inner ScheduledShipFromStoreAuditStore, ttl int, clockValue clock.Clock) ScheduledShipFromStoreAuditStore {
	return &CachedScheduledShipFromStoreAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledShipFromStoreAudit](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledShipFromStoreAuditQuery selects scheduled ship from store audits. Empty fields match all.
type ScheduledShipFromStoreAuditQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (s *ScheduledShipFromStoreAuditQuery) Matches(item *ScheduledShipFromStoreAudit) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Ceiling < s.MinCeiling {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledShipFromStoreAuditQuery) Apply(items []*ScheduledShipFromStoreAudit) []*ScheduledShipFromStoreAudit {
	matched := collections.Filter(items, func(candidate *ScheduledShipFromStoreAudit) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledShipFromStoreAudits(store ScheduledShipFromStoreAuditStore, query *ScheduledShipFromStoreAuditQuery) []*ScheduledShipFromStoreAudit {
	return query.Apply(store.List())
}

// ScheduledShipFromStoreAuditFactor is one step of the scheduled ship from store audit calculation.
type ScheduledShipFromStoreAuditFactor interface {
	Describe() string
	Adjust(item *ScheduledShipFromStoreAudit, value float64) float64
}

type TieredScheduledShipFromStoreAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ScheduledShipFromStoreAuditFactor = (*TieredScheduledShipFromStoreAuditAdjuster)(nil)

func (tssfsaa *TieredScheduledShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssfsaa.Bounds))
}

func (tssfsaa *TieredScheduledShipFromStoreAuditAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	for index := range len(tssfsaa.Bounds) {
		if value <= tssfsaa.Bounds[index] && index < len(tssfsaa.Rates) {
			return value * tssfsaa.Rates[index]
		}
	}
	return value
}

type FlaggedScheduledShipFromStoreAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledShipFromStoreAuditFactor = (*FlaggedScheduledShipFromStoreAuditAdjuster)(nil)

func (f *FlaggedScheduledShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledShipFromStoreAuditAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type ScheduledShipFromStoreAuditCeilingOffsetAdjuster struct {
	Weight float64
}

var _ ScheduledShipFromStoreAuditFactor = (*ScheduledShipFromStoreAuditCeilingOffsetAdjuster)(nil)

func (s *ScheduledShipFromStoreAuditCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", s.Weight)
}

func (s *ScheduledShipFromStoreAuditCeilingOffsetAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	return value + item.Ceiling*s.Weight
}

type TitleScheduledShipFromStoreAuditAdjuster struct {
	Factors map[string]float64
}

var _ ScheduledShipFromStoreAuditFactor = (*TitleScheduledShipFromStoreAuditAdjuster)(nil)

func (tssfsaa *TitleScheduledShipFromStoreAuditAdjuster) Describe() string {
	return "by title"
}

func (tssfsaa *TitleScheduledShipFromStoreAuditAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	factor, ok := tssfsaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentScheduledShipFromStoreAuditAdjuster struct {
	Percent float64
}

var _ ScheduledShipFromStoreAuditFactor = (*PercentScheduledShipFromStoreAuditAdjuster)(nil)

func (p *PercentScheduledShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledShipFromStoreAuditAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapScheduledShipFromStoreAuditAdjuster struct {
	Cap float64
}

var _ ScheduledShipFromStoreAuditFactor = (*CapScheduledShipFromStoreAuditAdjuster)(nil)

func (c *CapScheduledShipFromStoreAuditAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledShipFromStoreAuditAdjuster) Adjust(item *ScheduledShipFromStoreAudit, value float64) float64 {
	return min(value, c.Cap)
}

// ScheduledShipFromStoreAuditEngine runs the scheduled ship from store audit steps in order and keeps a trace
// of each.
type ScheduledShipFromStoreAuditEngine struct {
	Steps   []ScheduledShipFromStoreAuditFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledShipFromStoreAuditEngine) Price(item *ScheduledShipFromStoreAudit) float64 {
	current := item.MeasuredValue()
	s.Trace = []string{}
	for index := range len(s.Steps) {
		step := s.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			s.Trace = append(s.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < s.Floor {
		return s.Floor
	}
	if current > s.Ceiling {
		return s.Ceiling
	}
	return current
}

func (s *ScheduledShipFromStoreAuditEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledShipFromStoreAuditEngine) EvaluateAll(items []*ScheduledShipFromStoreAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledShipFromStoreAuditEngine(flagsValue *flags.Registry) *ScheduledShipFromStoreAuditEngine {
	return &ScheduledShipFromStoreAuditEngine{
		Steps: []ScheduledShipFromStoreAuditFactor{
			&TieredScheduledShipFromStoreAuditAdjuster{
				Bounds: []float64{5175.0, 6729.0, 7182.0, 7891.0},
				Rates:  []float64{1.01, 1.04, 0.89, 1.06},
			},
			&FlaggedScheduledShipFromStoreAuditAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-ship-from-store-audit-global",
				Percent: 8.3,
			},
			&ScheduledShipFromStoreAuditCeilingOffsetAdjuster{Weight: 1.27},
			&TitleScheduledShipFromStoreAuditAdjuster{Factors: map[string]float64{"east": 1.0}},
			&PercentScheduledShipFromStoreAuditAdjuster{Percent: 16.8},
			&CapScheduledShipFromStoreAuditAdjuster{Cap: 34978.0},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 68872.8,
	}
}

// ProbeScheduledShipFromStoreAudit runs the default retry policy against a probe that succeeds late.
func ProbeScheduledShipFromStoreAudit() int {
	policy := retry.DefaultPolicy("scheduled-ship-from-store-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeScheduledShipFromStoreAuditCode puts a scheduled ship from store audit code in its canonical
// SSFSA- form.
func NormalizeScheduledShipFromStoreAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSFSA-") {
		return clean
	}
	return fmt.Sprintf("SSFSA-%v", strings.ReplaceAll(clean, " ", "-"))
}
