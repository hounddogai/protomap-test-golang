// Package target holds the seller tier target records of marketplace's seller tier work, and the rules,
// stores, and calculations around them.
package target

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SellerTierTargetStatus where a seller tier target is in its life cycle.
type SellerTierTargetStatus string

const (
	SellerTierTargetStatusRequested SellerTierTargetStatus = "requested"
	SellerTierTargetStatusGranted   SellerTierTargetStatus = "granted"
	SellerTierTargetStatusRevoked   SellerTierTargetStatus = "revoked"
	SellerTierTargetStatusExpired   SellerTierTargetStatus = "expired"
)

// SellerTierTarget is a seller tier target. Its code is unique within a tenant.
type SellerTierTarget struct {
	Code        string
	Label       string
	ExternalRef string
	Name        string
	Description string
	Phone       string
	Threshold   float64
	VendorID    string
	StartsAt    int
	Score       float64
	Status      SellerTierTargetStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SellerTierTarget) IsTerminal() bool {
	switch s.Status {
	case SellerTierTargetStatusExpired:
		return true
	}
	return false
}

func (s *SellerTierTarget) CanMoveTo(next SellerTierTargetStatus) bool {
	switch s.Status {
	case SellerTierTargetStatusRequested:
		switch next {
		case SellerTierTargetStatusRevoked:
			return true
		}
		return false
	case SellerTierTargetStatusGranted:
		return next == SellerTierTargetStatusExpired
	case SellerTierTargetStatusRevoked:
		switch next {
		case SellerTierTargetStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SellerTierTarget) MoveTo(next SellerTierTargetStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("seller tier target %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *SellerTierTarget) DisplayLabel() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Label)
}

func (s *SellerTierTarget) WeightedVolume() float64 {
	return math.Round((s.Score+s.Threshold)*100) / 100
}

func (s *SellerTierTarget) Copy() *SellerTierTarget {
	return &SellerTierTarget{
		Code:        s.Code,
		Label:       s.Label,
		ExternalRef: s.ExternalRef,
		Name:        s.Name,
		Description: s.Description,
		Phone:       s.Phone,
		Threshold:   s.Threshold,
		VendorID:    s.VendorID,
		StartsAt:    s.StartsAt,
		Score:       s.Score,
		Status:      s.Status,
	}
}

func (s *SellerTierTarget) GroupKey() string {
	return text.Normalize(s.Label)
}

// NewSellerTierTarget starts a seller tier target in status requested.
func NewSellerTierTarget(code string, label string) *SellerTierTarget {
	return &SellerTierTarget{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Name:        "",
		Description: "",
		Phone:       "",
		Threshold:   0.0,
		VendorID:    "",
		StartsAt:    0,
		Score:       0.0,
		Status:      SellerTierTargetStatusRequested,
	}
}

// SellerTierTargetRule is a rule a seller tier target must pass. Check returns its problems, or none.
type SellerTierTargetRule interface {
	Check(item *SellerTierTarget) []string
}

type SellerTierTargetNameLengthRule struct {
	MaxLength int
}

var _ SellerTierTargetRule = (*SellerTierTargetNameLengthRule)(nil)

func (s *SellerTierTargetNameLengthRule) Check(item *SellerTierTarget) []string {
	size := len(item.Name)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierTargetExternalRefLengthRule struct {
	MaxLength int
}

var _ SellerTierTargetRule = (*SellerTierTargetExternalRefLengthRule)(nil)

func (s *SellerTierTargetExternalRefLengthRule) Check(item *SellerTierTarget) []string {
	size := len(item.ExternalRef)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SellerTierTargetScoreRangeRule struct {
	Min float64
	Max float64
}

var _ SellerTierTargetRule = (*SellerTierTargetScoreRangeRule)(nil)

func (s *SellerTierTargetScoreRangeRule) Check(item *SellerTierTarget) []string {
	value := item.Score
	problems := []string{}
	if value < s.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, s.Min))
	}
	if value > s.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, s.Max))
	}
	return problems
}

// SellerTierTargetValidator runs every rule of a seller tier target.
type SellerTierTargetValidator struct {
	Rules []SellerTierTargetRule
}

func (s *SellerTierTargetValidator) Validate(item *SellerTierTarget) []string {
	problems := []string{}
	for _, rule := range s.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (s *SellerTierTargetValidator) RequireValid(item *SellerTierTarget) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SellerTierTargetValidator) ValidateAll(items []*SellerTierTarget) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSellerTierTargetValidator() *SellerTierTargetValidator {
	return &SellerTierTargetValidator{
		Rules: []SellerTierTargetRule{
			&SellerTierTargetNameLengthRule{MaxLength: 32},
			&SellerTierTargetExternalRefLengthRule{MaxLength: 1000},
			&SellerTierTargetScoreRangeRule{Min: 0.5, Max: 2660.0},
		},
	}
}

// SellerTierTargetStore keeps seller tier targets by code.
type SellerTierTargetStore interface {
	Find(code string) (*SellerTierTarget, bool)
	Save(item *SellerTierTarget)
	Remove(code string) bool
	List() []*SellerTierTarget
}

// MemorySellerTierTargetStore keeps records in memory, in the order they were first saved.
type MemorySellerTierTargetStore struct {
	Items map[string]*SellerTierTarget
	Order []string
}

var _ SellerTierTargetStore = (*MemorySellerTierTargetStore)(nil)

func (m *MemorySellerTierTargetStore) Find(code string) (*SellerTierTarget, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySellerTierTargetStore) Save(item *SellerTierTarget) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySellerTierTargetStore) Remove(code string) bool {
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

func (m *MemorySellerTierTargetStore) List() []*SellerTierTarget {
	out := []*SellerTierTarget{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySellerTierTargetStore() SellerTierTargetStore {
	return &MemorySellerTierTargetStore{Items: map[string]*SellerTierTarget{}, Order: []string{}}
}

// CachedSellerTierTargetStore serves reads from a short-lived cache in front of another store.
type CachedSellerTierTargetStore struct {
	Inner  SellerTierTargetStore
	Cache  *cache.TTLCache[*SellerTierTarget]
	Hits   int
	Misses int
}

var _ SellerTierTargetStore = (*CachedSellerTierTargetStore)(nil)

func (c *CachedSellerTierTargetStore) Find(code string) (*SellerTierTarget, bool) {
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

func (c *CachedSellerTierTargetStore) Save(item *SellerTierTarget) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSellerTierTargetStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSellerTierTargetStore) List() []*SellerTierTarget {
	return c.Inner.List()
}

func NewCachedSellerTierTargetStore(inner SellerTierTargetStore, ttl int, clockValue clock.Clock) SellerTierTargetStore {
	return &CachedSellerTierTargetStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SellerTierTarget](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SellerTierTargetQuery selects seller tier targets. Empty fields match all.
type SellerTierTargetQuery struct {
	Label       string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *SellerTierTargetQuery) Matches(item *SellerTierTarget) bool {
	if s.Label != "" && text.Normalize(item.Label) != text.Normalize(s.Label) {
		return false
	}
	if item.StartsAt < s.MinStartsAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SellerTierTargetQuery) Apply(items []*SellerTierTarget) []*SellerTierTarget {
	matched := collections.Filter(items, func(candidate *SellerTierTarget) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSellerTierTargets(store SellerTierTargetStore, query *SellerTierTargetQuery) []*SellerTierTarget {
	return query.Apply(store.List())
}

// SellerTierTargetFactor is one step of the seller tier target calculation.
type SellerTierTargetFactor interface {
	Describe() string
	Adjust(item *SellerTierTarget, value float64) float64
}

type FlaggedSellerTierTargetAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ SellerTierTargetFactor = (*FlaggedSellerTierTargetAdjuster)(nil)

func (f *FlaggedSellerTierTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedSellerTierTargetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelSellerTierTargetAdjuster struct {
	Factors map[string]float64
}

var _ SellerTierTargetFactor = (*LabelSellerTierTargetAdjuster)(nil)

func (l *LabelSellerTierTargetAdjuster) Describe() string {
	return "by label"
}

func (l *LabelSellerTierTargetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapSellerTierTargetAdjuster struct {
	Cap float64
}

var _ SellerTierTargetFactor = (*CapSellerTierTargetAdjuster)(nil)

func (c *CapSellerTierTargetAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSellerTierTargetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSellerTierTargetAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SellerTierTargetFactor = (*TieredSellerTierTargetAdjuster)(nil)

func (tstta *TieredSellerTierTargetAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tstta.Bounds))
}

func (tstta *TieredSellerTierTargetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	for index := range len(tstta.Bounds) {
		if value <= tstta.Bounds[index] && index < len(tstta.Rates) {
			return value * tstta.Rates[index]
		}
	}
	return value
}

type RoundingSellerTierTargetAdjuster struct {
	Step float64
}

var _ SellerTierTargetFactor = (*RoundingSellerTierTargetAdjuster)(nil)

func (r *RoundingSellerTierTargetAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSellerTierTargetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SellerTierTargetThresholdOffsetAdjuster struct {
	Weight float64
}

var _ SellerTierTargetFactor = (*SellerTierTargetThresholdOffsetAdjuster)(nil)

func (s *SellerTierTargetThresholdOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus threshold times %v", s.Weight)
}

func (s *SellerTierTargetThresholdOffsetAdjuster) Adjust(item *SellerTierTarget, value float64) float64 {
	return value + item.Threshold*s.Weight
}

// SellerTierTargetEngine runs the seller tier target steps in order and keeps a trace of each.
type SellerTierTargetEngine struct {
	Steps   []SellerTierTargetFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SellerTierTargetEngine) Evaluate(item *SellerTierTarget) float64 {
	current := item.WeightedVolume()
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

func (s *SellerTierTargetEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SellerTierTargetEngine) EvaluateAll(items []*SellerTierTarget) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSellerTierTargetEngine(flagsValue *flags.Registry) *SellerTierTargetEngine {
	return &SellerTierTargetEngine{
		Steps: []SellerTierTargetFactor{
			&FlaggedSellerTierTargetAdjuster{
				Flags:   flagsValue,
				Flag:    "seller-tier-target-adaptive",
				Percent: -8.3,
			},
			&LabelSellerTierTargetAdjuster{Factors: map[string]float64{"online": 1.38}},
			&CapSellerTierTargetAdjuster{Cap: 37312.0},
			&TieredSellerTierTargetAdjuster{Bounds: []float64{8326.0, 8460.0}, Rates: []float64{0.81, 1.02}},
			&RoundingSellerTierTargetAdjuster{Step: 5.0},
			&SellerTierTargetThresholdOffsetAdjuster{Weight: 1.9},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 13334.8,
	}
}

// SellerTierTargetManager moves seller tier targets through their life cycle and keeps a journal of what it
// did.
type SellerTierTargetManager struct {
	Store     SellerTierTargetStore
	Validator *SellerTierTargetValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *SellerTierTargetEngine
}

func (s *SellerTierTargetManager) note(message string) {
	s.Journal = append(s.Journal, fmt.Sprintf("%v %v", s.Clock.Now(), message))
}

func (s *SellerTierTargetManager) Submit(code string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier target %v not found", code)
	}
	if err := s.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(SellerTierTargetStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (s *SellerTierTargetManager) Retire(code string, reason string) error {
	item, ok := s.Store.Find(code)
	if !ok {
		return fmt.Errorf("seller tier target %v not found", code)
	}
	if item.IsTerminal() {
		s.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(SellerTierTargetStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	s.Store.Save(item)
	s.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (s *SellerTierTargetManager) Quote(code string) (float64, error) {
	item, ok := s.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("seller tier target %v not found", code)
	}
	result := s.Engine.Evaluate(item)
	s.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (s *SellerTierTargetManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range s.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := s.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		s.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewSellerTierTargetManager(store SellerTierTargetStore, clockValue clock.Clock, flagsValue *flags.Registry) *SellerTierTargetManager {
	return &SellerTierTargetManager{
		Store:     store,
		Validator: DefaultSellerTierTargetValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultSellerTierTargetEngine(flagsValue),
	}
}

// NormalizeSellerTierTargetCode puts a seller tier target code in its canonical STT- form.
func NormalizeSellerTierTargetCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "STT-") {
		return clean
	}
	return fmt.Sprintf("STT-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifySellerTierTarget names the band a seller tier target score falls in.
func ClassifySellerTierTarget(score float64) string {
	if score < 32.6 {
		return "critical"
	}
	if score < 46.7 {
		return "low"
	}
	if score < 65.2 {
		return "ok"
	}
	if score < 97.3 {
		return "elevated"
	}
	return "watch"
}

func SellerTierTargetWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 1.6
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func SellerTierTargetSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 86400
}
