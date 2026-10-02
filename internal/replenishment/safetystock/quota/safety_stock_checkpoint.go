package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// SafetyStockCheckpointStatus where a safety stock checkpoint is in its life cycle.
type SafetyStockCheckpointStatus string

const (
	SafetyStockCheckpointStatusRequested SafetyStockCheckpointStatus = "requested"
	SafetyStockCheckpointStatusGranted   SafetyStockCheckpointStatus = "granted"
	SafetyStockCheckpointStatusRevoked   SafetyStockCheckpointStatus = "revoked"
	SafetyStockCheckpointStatusExpired   SafetyStockCheckpointStatus = "expired"
)

// SafetyStockCheckpoint is one safety stock checkpoint, with what the planners need to act on it.
type SafetyStockCheckpoint struct {
	Code      string
	Name      string
	ExpiresAt int
	Title     string
	UnitPrice float64
	Checksum  string
	Status    SafetyStockCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockCheckpoint) IsTerminal() bool {
	switch s.Status {
	case SafetyStockCheckpointStatusExpired:
		return true
	}
	return false
}

func (s *SafetyStockCheckpoint) CanMoveTo(next SafetyStockCheckpointStatus) bool {
	switch s.Status {
	case SafetyStockCheckpointStatusRequested:
		switch next {
		case SafetyStockCheckpointStatusGranted, SafetyStockCheckpointStatusRevoked:
			return true
		}
		return false
	case SafetyStockCheckpointStatusGranted:
		return next == SafetyStockCheckpointStatusRevoked || next == SafetyStockCheckpointStatusExpired
	case SafetyStockCheckpointStatusRevoked:
		switch next {
		case SafetyStockCheckpointStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockCheckpoint) MoveTo(next SafetyStockCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *SafetyStockCheckpoint) WeightedLoad() float64 {
	return math.Round(float64(s.ExpiresAt)*s.UnitPrice*100) / 100
}

func (s *SafetyStockCheckpoint) Copy() *SafetyStockCheckpoint {
	return &SafetyStockCheckpoint{
		Code:      s.Code,
		Name:      s.Name,
		ExpiresAt: s.ExpiresAt,
		Title:     s.Title,
		UnitPrice: s.UnitPrice,
		Checksum:  s.Checksum,
		Status:    s.Status,
	}
}

func (s *SafetyStockCheckpoint) GroupKey() string {
	return text.Normalize(s.Name)
}

// NewSafetyStockCheckpoint starts a safety stock checkpoint in status requested.
func NewSafetyStockCheckpoint(code string, name string) *SafetyStockCheckpoint {
	return &SafetyStockCheckpoint{
		Code:      code,
		Name:      name,
		ExpiresAt: 0,
		Title:     "",
		UnitPrice: 0.0,
		Checksum:  "",
		Status:    SafetyStockCheckpointStatusRequested,
	}
}

// SafetyStockCheckpointRule is a rule a safety stock checkpoint must pass. Check returns its problems, or
// none.
type SafetyStockCheckpointRule interface {
	Check(item *SafetyStockCheckpoint) []string
}

type SafetyStockCheckpointUnitPriceRangeRule struct {
	Min float64
	Max float64
}

var _ SafetyStockCheckpointRule = (*SafetyStockCheckpointUnitPriceRangeRule)(nil)

func (s *SafetyStockCheckpointUnitPriceRangeRule) Check(item *SafetyStockCheckpoint) []string {
	value := item.UnitPrice
	if value < s.Min || value > s.Max {
		return []string{fmt.Sprintf("unit price %v is outside %v to %v", value, s.Min, s.Max)}
	}
	return []string{}
}

type SafetyStockCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ SafetyStockCheckpointRule = (*SafetyStockCheckpointCodeLengthRule)(nil)

func (s *SafetyStockCheckpointCodeLengthRule) Check(item *SafetyStockCheckpoint) []string {
	size := len(item.Code)
	if size > s.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, s.MaxLength)}
	}
	return []string{}
}

type SafetyStockCheckpointRequiredNameRule struct {
	Message string
}

var _ SafetyStockCheckpointRule = (*SafetyStockCheckpointRequiredNameRule)(nil)

func (s *SafetyStockCheckpointRequiredNameRule) Check(item *SafetyStockCheckpoint) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{s.Message}
	}
	return []string{}
}

// SafetyStockCheckpointValidator runs every rule of a safety stock checkpoint.
type SafetyStockCheckpointValidator struct {
	Rules []SafetyStockCheckpointRule
}

func (s *SafetyStockCheckpointValidator) Validate(item *SafetyStockCheckpoint) []string {
	problems := []string{}
	for _, rule := range s.Rules {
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

func (s *SafetyStockCheckpointValidator) RequireValid(item *SafetyStockCheckpoint) error {
	problems := s.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (s *SafetyStockCheckpointValidator) ValidateAll(items []*SafetyStockCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := s.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultSafetyStockCheckpointValidator() *SafetyStockCheckpointValidator {
	return &SafetyStockCheckpointValidator{
		Rules: []SafetyStockCheckpointRule{
			&SafetyStockCheckpointUnitPriceRangeRule{Min: 8.6, Max: 3964.2},
			&SafetyStockCheckpointCodeLengthRule{MaxLength: 32},
			&SafetyStockCheckpointRequiredNameRule{Message: "safety stock checkpoint needs an entry"},
		},
	}
}

// SafetyStockCheckpointStore keeps safety stock checkpoints by code.
type SafetyStockCheckpointStore interface {
	Find(code string) (*SafetyStockCheckpoint, bool)
	Save(item *SafetyStockCheckpoint)
	Remove(code string) bool
	List() []*SafetyStockCheckpoint
}

// MemorySafetyStockCheckpointStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockCheckpointStore struct {
	Items map[string]*SafetyStockCheckpoint
	Order []string
}

var _ SafetyStockCheckpointStore = (*MemorySafetyStockCheckpointStore)(nil)

func (m *MemorySafetyStockCheckpointStore) Find(code string) (*SafetyStockCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockCheckpointStore) Save(item *SafetyStockCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockCheckpointStore) Remove(code string) bool {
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

func (m *MemorySafetyStockCheckpointStore) List() []*SafetyStockCheckpoint {
	out := []*SafetyStockCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockCheckpointStore() SafetyStockCheckpointStore {
	return &MemorySafetyStockCheckpointStore{Items: map[string]*SafetyStockCheckpoint{}, Order: []string{}}
}

// CachedSafetyStockCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockCheckpointStore struct {
	Inner  SafetyStockCheckpointStore
	Cache  *cache.TTLCache[*SafetyStockCheckpoint]
	Hits   int
	Misses int
}

var _ SafetyStockCheckpointStore = (*CachedSafetyStockCheckpointStore)(nil)

func (c *CachedSafetyStockCheckpointStore) Find(code string) (*SafetyStockCheckpoint, bool) {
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

func (c *CachedSafetyStockCheckpointStore) Save(item *SafetyStockCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockCheckpointStore) List() []*SafetyStockCheckpoint {
	return c.Inner.List()
}

func NewCachedSafetyStockCheckpointStore(inner SafetyStockCheckpointStore, ttl int, clockValue clock.Clock) SafetyStockCheckpointStore {
	return &CachedSafetyStockCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockCheckpoint](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockCheckpointQuery selects safety stock checkpoints. Empty fields match all.
type SafetyStockCheckpointQuery struct {
	Name         string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (s *SafetyStockCheckpointQuery) Matches(item *SafetyStockCheckpoint) bool {
	if s.Name != "" && text.Normalize(item.Name) != text.Normalize(s.Name) {
		return false
	}
	if item.ExpiresAt < s.MinExpiresAt {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockCheckpointQuery) Apply(items []*SafetyStockCheckpoint) []*SafetyStockCheckpoint {
	matched := collections.Filter(items, func(candidate *SafetyStockCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockCheckpoints(store SafetyStockCheckpointStore, query *SafetyStockCheckpointQuery) []*SafetyStockCheckpoint {
	return query.Apply(store.List())
}

// SafetyStockCheckpointStep is one step of the safety stock checkpoint calculation.
type SafetyStockCheckpointStep interface {
	Describe() string
	Adjust(item *SafetyStockCheckpoint, value float64) float64
}

type SafetyStockCheckpointExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ SafetyStockCheckpointStep = (*SafetyStockCheckpointExpiresAtOffsetAdjuster)(nil)

func (s *SafetyStockCheckpointExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", s.Weight)
}

func (s *SafetyStockCheckpointExpiresAtOffsetAdjuster) Adjust(item *SafetyStockCheckpoint, value float64) float64 {
	return value + float64(item.ExpiresAt)*s.Weight
}

type CapSafetyStockCheckpointAdjuster struct {
	Cap float64
}

var _ SafetyStockCheckpointStep = (*CapSafetyStockCheckpointAdjuster)(nil)

func (c *CapSafetyStockCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockCheckpointAdjuster) Adjust(item *SafetyStockCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingSafetyStockCheckpointAdjuster struct {
	Step float64
}

var _ SafetyStockCheckpointStep = (*RoundingSafetyStockCheckpointAdjuster)(nil)

func (r *RoundingSafetyStockCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingSafetyStockCheckpointAdjuster) Adjust(item *SafetyStockCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type NameSafetyStockCheckpointAdjuster struct {
	Factors map[string]float64
}

var _ SafetyStockCheckpointStep = (*NameSafetyStockCheckpointAdjuster)(nil)

func (n *NameSafetyStockCheckpointAdjuster) Describe() string {
	return "by name"
}

func (n *NameSafetyStockCheckpointAdjuster) Adjust(item *SafetyStockCheckpoint, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// SafetyStockCheckpointEngine runs the safety stock checkpoint steps in order and keeps a trace of each.
type SafetyStockCheckpointEngine struct {
	Steps   []SafetyStockCheckpointStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockCheckpointEngine) Evaluate(item *SafetyStockCheckpoint) float64 {
	current := item.WeightedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockCheckpointEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockCheckpointEngine) EvaluateAll(items []*SafetyStockCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSafetyStockCheckpointEngine() *SafetyStockCheckpointEngine {
	return &SafetyStockCheckpointEngine{
		Steps: []SafetyStockCheckpointStep{
			&SafetyStockCheckpointExpiresAtOffsetAdjuster{Weight: 1.67},
			&CapSafetyStockCheckpointAdjuster{Cap: 47038.0},
			&RoundingSafetyStockCheckpointAdjuster{Step: 5.0},
			&NameSafetyStockCheckpointAdjuster{
				Factors: map[string]float64{"west": 0.95, "north": 1.37, "retail": 0.9},
			},
		},
		Trace:   []string{},
		Floor:   1.0,
		Ceiling: 19751.5,
	}
}

// SafetyStockCheckpointView how screens and exports show a safety stock checkpoint.
type SafetyStockCheckpointView struct {
	Code        string
	Name        string
	ExpiresAt   string
	TitleText   string
	UnitPrice   string
	Checksum    string
	StatusLabel string
}

func ToSafetyStockCheckpointView(item *SafetyStockCheckpoint) *SafetyStockCheckpointView {
	return &SafetyStockCheckpointView{
		Code:        text.Truncate(item.Code, 120),
		Name:        text.Truncate(item.Name, 64),
		ExpiresAt:   strconv.Itoa(item.ExpiresAt),
		TitleText:   text.Truncate(item.Title, 64),
		UnitPrice:   strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		Checksum:    item.Checksum,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockCheckpointViews(items []*SafetyStockCheckpoint) []*SafetyStockCheckpointView {
	views := []*SafetyStockCheckpointView{}
	for _, item := range items {
		views = append(views, ToSafetyStockCheckpointView(item))
	}
	return views
}

func SumSafetyStockCheckpointView(view *SafetyStockCheckpointView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedUnitPrice, err := strconv.ParseFloat(view.UnitPrice, 64)
	if err != nil {
		return 0, fmt.Errorf("parse unit price: %w", err)
	}
	return float64(parsedExpiresAt) + parsedUnitPrice, nil
}

// ProbeSafetyStockCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeSafetyStockCheckpoint() int {
	policy := retry.DefaultPolicy("safety-stock-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func SafetyStockCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
