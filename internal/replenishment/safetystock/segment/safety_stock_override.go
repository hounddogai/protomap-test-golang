package segment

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

// SafetyStockOverrideStatus where a safety stock override is in its life cycle.
type SafetyStockOverrideStatus string

const (
	SafetyStockOverrideStatusPlanned    SafetyStockOverrideStatus = "planned"
	SafetyStockOverrideStatusScheduled  SafetyStockOverrideStatus = "scheduled"
	SafetyStockOverrideStatusInProgress SafetyStockOverrideStatus = "in_progress"
	SafetyStockOverrideStatusCompleted  SafetyStockOverrideStatus = "completed"
	SafetyStockOverrideStatusCancelled  SafetyStockOverrideStatus = "cancelled"
)

// SafetyStockOverride is a safety stock override as the safety stock team keeps it.
type SafetyStockOverride struct {
	Code       string
	Title      string
	WindowDays int
	CreatedAt  int
	Approved   bool
	Weight     float64
	Amount     float64
	BasketSize int
	Label      string
	Reviewer   string
	Status     SafetyStockOverrideStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *SafetyStockOverride) IsTerminal() bool {
	switch s.Status {
	case SafetyStockOverrideStatusCancelled:
		return true
	}
	return false
}

func (s *SafetyStockOverride) CanMoveTo(next SafetyStockOverrideStatus) bool {
	switch s.Status {
	case SafetyStockOverrideStatusPlanned:
		switch next {
		case SafetyStockOverrideStatusScheduled, SafetyStockOverrideStatusCompleted:
			return true
		}
		return false
	case SafetyStockOverrideStatusScheduled:
		switch next {
		case SafetyStockOverrideStatusCompleted:
			return true
		}
		return false
	case SafetyStockOverrideStatusInProgress:
		return next == SafetyStockOverrideStatusCompleted || next == SafetyStockOverrideStatusCancelled
	case SafetyStockOverrideStatusCompleted:
		switch next {
		case SafetyStockOverrideStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (s *SafetyStockOverride) MoveTo(next SafetyStockOverrideStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("safety stock override %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.CreatedAt = int(time.Now().Unix())
	return nil
}

func (s *SafetyStockOverride) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", s.Code, s.Title)
}

func (s *SafetyStockOverride) ProjectedLoad() float64 {
	return math.Round(s.Weight*s.Amount*100) / 100
}

func (s *SafetyStockOverride) Copy() *SafetyStockOverride {
	return &SafetyStockOverride{
		Code:       s.Code,
		Title:      s.Title,
		WindowDays: s.WindowDays,
		CreatedAt:  s.CreatedAt,
		Approved:   s.Approved,
		Weight:     s.Weight,
		Amount:     s.Amount,
		BasketSize: s.BasketSize,
		Label:      s.Label,
		Reviewer:   s.Reviewer,
		Status:     s.Status,
	}
}

func (s *SafetyStockOverride) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewSafetyStockOverride starts a safety stock override in status planned.
func NewSafetyStockOverride(code string, title string) *SafetyStockOverride {
	return &SafetyStockOverride{
		Code:       code,
		Title:      title,
		WindowDays: 0,
		CreatedAt:  0,
		Approved:   false,
		Weight:     0.0,
		Amount:     0.0,
		BasketSize: 0,
		Label:      "",
		Reviewer:   "",
		Status:     SafetyStockOverrideStatusPlanned,
	}
}

// SafetyStockOverrideStore keeps safety stock overrides by code.
type SafetyStockOverrideStore interface {
	Find(code string) (*SafetyStockOverride, bool)
	Save(item *SafetyStockOverride)
	Remove(code string) bool
	List() []*SafetyStockOverride
}

// MemorySafetyStockOverrideStore keeps records in memory, in the order they were first saved.
type MemorySafetyStockOverrideStore struct {
	Items map[string]*SafetyStockOverride
	Order []string
}

var _ SafetyStockOverrideStore = (*MemorySafetyStockOverrideStore)(nil)

func (m *MemorySafetyStockOverrideStore) Find(code string) (*SafetyStockOverride, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemorySafetyStockOverrideStore) Save(item *SafetyStockOverride) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemorySafetyStockOverrideStore) Remove(code string) bool {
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

func (m *MemorySafetyStockOverrideStore) List() []*SafetyStockOverride {
	out := []*SafetyStockOverride{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemorySafetyStockOverrideStore() SafetyStockOverrideStore {
	return &MemorySafetyStockOverrideStore{Items: map[string]*SafetyStockOverride{}, Order: []string{}}
}

// CachedSafetyStockOverrideStore serves reads from a short-lived cache in front of another store.
type CachedSafetyStockOverrideStore struct {
	Inner  SafetyStockOverrideStore
	Cache  *cache.TTLCache[*SafetyStockOverride]
	Hits   int
	Misses int
}

var _ SafetyStockOverrideStore = (*CachedSafetyStockOverrideStore)(nil)

func (c *CachedSafetyStockOverrideStore) Find(code string) (*SafetyStockOverride, bool) {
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

func (c *CachedSafetyStockOverrideStore) Save(item *SafetyStockOverride) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedSafetyStockOverrideStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedSafetyStockOverrideStore) List() []*SafetyStockOverride {
	return c.Inner.List()
}

func NewCachedSafetyStockOverrideStore(inner SafetyStockOverrideStore, ttl int, clockValue clock.Clock) SafetyStockOverrideStore {
	return &CachedSafetyStockOverrideStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*SafetyStockOverride](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// SafetyStockOverrideQuery selects safety stock overrides. Empty fields match all.
type SafetyStockOverrideQuery struct {
	Title     string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (s *SafetyStockOverrideQuery) Matches(item *SafetyStockOverride) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Weight < s.MinWeight {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *SafetyStockOverrideQuery) Apply(items []*SafetyStockOverride) []*SafetyStockOverride {
	matched := collections.Filter(items, func(candidate *SafetyStockOverride) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindSafetyStockOverrides(store SafetyStockOverrideStore, query *SafetyStockOverrideQuery) []*SafetyStockOverride {
	return query.Apply(store.List())
}

// SafetyStockOverrideFactor is one step of the safety stock override calculation.
type SafetyStockOverrideFactor interface {
	Describe() string
	Adjust(item *SafetyStockOverride, value float64) float64
}

type PercentSafetyStockOverrideAdjuster struct {
	Percent float64
}

var _ SafetyStockOverrideFactor = (*PercentSafetyStockOverrideAdjuster)(nil)

func (p *PercentSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentSafetyStockOverrideAdjuster) Adjust(item *SafetyStockOverride, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapSafetyStockOverrideAdjuster struct {
	Cap float64
}

var _ SafetyStockOverrideFactor = (*CapSafetyStockOverrideAdjuster)(nil)

func (c *CapSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapSafetyStockOverrideAdjuster) Adjust(item *SafetyStockOverride, value float64) float64 {
	return min(value, c.Cap)
}

type TieredSafetyStockOverrideAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ SafetyStockOverrideFactor = (*TieredSafetyStockOverrideAdjuster)(nil)

func (tssoa *TieredSafetyStockOverrideAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tssoa.Bounds))
}

func (tssoa *TieredSafetyStockOverrideAdjuster) Adjust(item *SafetyStockOverride, value float64) float64 {
	for index := range len(tssoa.Bounds) {
		if value <= tssoa.Bounds[index] && index < len(tssoa.Rates) {
			return value * tssoa.Rates[index]
		}
	}
	return value
}

// SafetyStockOverrideEngine runs the safety stock override steps in order and keeps a trace of each.
type SafetyStockOverrideEngine struct {
	Steps   []SafetyStockOverrideFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *SafetyStockOverrideEngine) Evaluate(item *SafetyStockOverride) float64 {
	current := item.ProjectedLoad()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *SafetyStockOverrideEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *SafetyStockOverrideEngine) EvaluateAll(items []*SafetyStockOverride) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Evaluate(item)
	}
	return results
}

func DefaultSafetyStockOverrideEngine() *SafetyStockOverrideEngine {
	return &SafetyStockOverrideEngine{
		Steps: []SafetyStockOverrideFactor{
			&PercentSafetyStockOverrideAdjuster{Percent: -5.7},
			&CapSafetyStockOverrideAdjuster{Cap: 15522.0},
			&TieredSafetyStockOverrideAdjuster{
				Bounds: []float64{6584.0, 7412.0, 9956.0},
				Rates:  []float64{0.89, 0.8, 1.19},
			},
		},
		Trace:   []string{},
		Floor:   4.5,
		Ceiling: 54581.4,
	}
}

// SafetyStockOverrideView how screens and exports show a safety stock override.
type SafetyStockOverrideView struct {
	Code           string
	Title          string
	WindowDaysText string
	CreatedAtText  string
	ApprovedText   string
	Weight         string
	Amount         string
	BasketSize     string
	LabelText      string
	Reviewer       string
	StatusLabel    string
}

func ToSafetyStockOverrideView(item *SafetyStockOverride) *SafetyStockOverrideView {
	return &SafetyStockOverrideView{
		Code:           item.Code,
		Title:          text.Truncate(item.Title, 120),
		WindowDaysText: strconv.Itoa(item.WindowDays),
		CreatedAtText:  strconv.Itoa(item.CreatedAt),
		ApprovedText:   fmt.Sprintf("%v", item.Approved),
		Weight:         strconv.FormatFloat(item.Weight, 'f', 2, 64),
		Amount:         strconv.FormatFloat(item.Amount, 'f', 2, 64),
		BasketSize:     strconv.Itoa(item.BasketSize),
		LabelText:      text.Truncate(item.Label, 40),
		Reviewer:       item.Reviewer,
		StatusLabel:    strings.ToUpper(string(item.Status)),
	}
}

func ToSafetyStockOverrideViews(items []*SafetyStockOverride) []*SafetyStockOverrideView {
	views := []*SafetyStockOverrideView{}
	for _, item := range items {
		views = append(views, ToSafetyStockOverrideView(item))
	}
	return views
}

func SumSafetyStockOverrideView(view *SafetyStockOverrideView) (float64, error) {
	parsedWindowDays, err := strconv.Atoi(view.WindowDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	parsedWeight, err := strconv.ParseFloat(view.Weight, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	return float64(parsedWindowDays) + float64(parsedCreatedAt) + parsedWeight, nil
}

// NormalizeSafetyStockOverrideCode puts a safety stock override code in its canonical SSO- form.
func NormalizeSafetyStockOverrideCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SSO-") {
		return clean
	}
	return fmt.Sprintf("SSO-%v", strings.ReplaceAll(clean, " ", "-"))
}

func SafetyStockOverrideSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 86400
}

// SafetyStockOverrideBudgetFit counts how many amounts fit in a budget of 72816.0, in order.
func SafetyStockOverrideBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 72816.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeSafetyStockOverrideLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
