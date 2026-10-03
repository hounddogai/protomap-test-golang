package exception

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// StylistCheckpointStatus where a stylist checkpoint is in its life cycle.
type StylistCheckpointStatus string

const (
	StylistCheckpointStatusRequested StylistCheckpointStatus = "requested"
	StylistCheckpointStatusGranted   StylistCheckpointStatus = "granted"
	StylistCheckpointStatusRevoked   StylistCheckpointStatus = "revoked"
	StylistCheckpointStatusExpired   StylistCheckpointStatus = "expired"
)

// StylistCheckpoint is one stylist checkpoint, with what the planners need to act on it.
type StylistCheckpoint struct {
	Code         string
	Name         string
	Weight       float64
	PromoCode    string
	StartsAt     int
	Cost         float64
	Active       bool
	Channel      string
	LeadTimeDays int
	Status       StylistCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *StylistCheckpoint) IsTerminal() bool {
	switch s.Status {
	case StylistCheckpointStatusExpired:
		return true
	}
	return false
}

func (s *StylistCheckpoint) CanMoveTo(next StylistCheckpointStatus) bool {
	switch s.Status {
	case StylistCheckpointStatusRequested:
		switch next {
		case StylistCheckpointStatusGranted, StylistCheckpointStatusExpired:
			return true
		}
		return false
	case StylistCheckpointStatusGranted:
		switch next {
		case StylistCheckpointStatusExpired:
			return true
		}
		return false
	case StylistCheckpointStatusRevoked:
		switch next {
		case StylistCheckpointStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (s *StylistCheckpoint) MoveTo(next StylistCheckpointStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("stylist checkpoint %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.StartsAt = int(time.Now().Unix())
	return nil
}

func (s *StylistCheckpoint) Label() string {
	return fmt.Sprintf("%v [%v]", s.Code, s.Name)
}

func (s *StylistCheckpoint) ProjectedLoad() float64 {
	return math.Round((s.Weight-s.Cost)*100) / 100
}

func (s *StylistCheckpoint) Copy() *StylistCheckpoint {
	return &StylistCheckpoint{
		Code:         s.Code,
		Name:         s.Name,
		Weight:       s.Weight,
		PromoCode:    s.PromoCode,
		StartsAt:     s.StartsAt,
		Cost:         s.Cost,
		Active:       s.Active,
		Channel:      s.Channel,
		LeadTimeDays: s.LeadTimeDays,
		Status:       s.Status,
	}
}

func (s *StylistCheckpoint) GroupKey() string {
	return text.Normalize(s.Channel)
}

// NewStylistCheckpoint starts a stylist checkpoint in status requested.
func NewStylistCheckpoint(code string, name string) *StylistCheckpoint {
	return &StylistCheckpoint{
		Code:         code,
		Name:         name,
		Weight:       0.0,
		PromoCode:    "",
		StartsAt:     0,
		Cost:         0.0,
		Active:       false,
		Channel:      "",
		LeadTimeDays: 0,
		Status:       StylistCheckpointStatusRequested,
	}
}

// StylistCheckpointStore keeps stylist checkpoints by code.
type StylistCheckpointStore interface {
	Find(code string) (*StylistCheckpoint, bool)
	Save(item *StylistCheckpoint)
	Remove(code string) bool
	List() []*StylistCheckpoint
}

// MemoryStylistCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryStylistCheckpointStore struct {
	Items map[string]*StylistCheckpoint
	Order []string
}

var _ StylistCheckpointStore = (*MemoryStylistCheckpointStore)(nil)

func (m *MemoryStylistCheckpointStore) Find(code string) (*StylistCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryStylistCheckpointStore) Save(item *StylistCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryStylistCheckpointStore) Remove(code string) bool {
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

func (m *MemoryStylistCheckpointStore) List() []*StylistCheckpoint {
	out := []*StylistCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryStylistCheckpointStore() StylistCheckpointStore {
	return &MemoryStylistCheckpointStore{Items: map[string]*StylistCheckpoint{}, Order: []string{}}
}

// CachedStylistCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedStylistCheckpointStore struct {
	Inner  StylistCheckpointStore
	Cache  *cache.TTLCache[*StylistCheckpoint]
	Hits   int
	Misses int
}

var _ StylistCheckpointStore = (*CachedStylistCheckpointStore)(nil)

func (c *CachedStylistCheckpointStore) Find(code string) (*StylistCheckpoint, bool) {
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

func (c *CachedStylistCheckpointStore) Save(item *StylistCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedStylistCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedStylistCheckpointStore) List() []*StylistCheckpoint {
	return c.Inner.List()
}

func NewCachedStylistCheckpointStore(inner StylistCheckpointStore, ttl int, clockValue clock.Clock) StylistCheckpointStore {
	return &CachedStylistCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*StylistCheckpoint](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// StylistCheckpointQuery selects stylist checkpoints. Empty fields match all.
type StylistCheckpointQuery struct {
	Channel     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (s *StylistCheckpointQuery) Matches(item *StylistCheckpoint) bool {
	if s.Channel != "" && text.Normalize(item.Channel) != text.Normalize(s.Channel) {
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

func (s *StylistCheckpointQuery) Apply(items []*StylistCheckpoint) []*StylistCheckpoint {
	matched := collections.Filter(items, func(candidate *StylistCheckpoint) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindStylistCheckpoints(store StylistCheckpointStore, query *StylistCheckpointQuery) []*StylistCheckpoint {
	return query.Apply(store.List())
}

// StylistCheckpointAdjuster is one step of the stylist checkpoint calculation.
type StylistCheckpointAdjuster interface {
	Describe() string
	Adjust(item *StylistCheckpoint, value float64) float64
}

type FlaggedStylistCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ StylistCheckpointAdjuster = (*FlaggedStylistCheckpointAdjuster)(nil)

func (f *FlaggedStylistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedStylistCheckpointAdjuster) Adjust(item *StylistCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type StylistCheckpointStartsAtOffsetAdjuster struct {
	Weight float64
}

var _ StylistCheckpointAdjuster = (*StylistCheckpointStartsAtOffsetAdjuster)(nil)

func (s *StylistCheckpointStartsAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus starts at times %v", s.Weight)
}

func (s *StylistCheckpointStartsAtOffsetAdjuster) Adjust(item *StylistCheckpoint, value float64) float64 {
	return value + float64(item.StartsAt)*s.Weight
}

type CapStylistCheckpointAdjuster struct {
	Cap float64
}

var _ StylistCheckpointAdjuster = (*CapStylistCheckpointAdjuster)(nil)

func (c *CapStylistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapStylistCheckpointAdjuster) Adjust(item *StylistCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type PercentStylistCheckpointAdjuster struct {
	Percent float64
}

var _ StylistCheckpointAdjuster = (*PercentStylistCheckpointAdjuster)(nil)

func (p *PercentStylistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentStylistCheckpointAdjuster) Adjust(item *StylistCheckpoint, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type MinimumStylistCheckpointAdjuster struct {
	Minimum float64
}

var _ StylistCheckpointAdjuster = (*MinimumStylistCheckpointAdjuster)(nil)

func (m *MinimumStylistCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumStylistCheckpointAdjuster) Adjust(item *StylistCheckpoint, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// StylistCheckpointEngine runs the stylist checkpoint steps in order and keeps a trace of each.
type StylistCheckpointEngine struct {
	Steps   []StylistCheckpointAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *StylistCheckpointEngine) Price(item *StylistCheckpoint) float64 {
	current := item.ProjectedLoad()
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

func (s *StylistCheckpointEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *StylistCheckpointEngine) EvaluateAll(items []*StylistCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultStylistCheckpointEngine(flagsValue *flags.Registry) *StylistCheckpointEngine {
	return &StylistCheckpointEngine{
		Steps: []StylistCheckpointAdjuster{
			&FlaggedStylistCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "stylist-checkpoint-weighted",
				Percent: -2.4,
			},
			&StylistCheckpointStartsAtOffsetAdjuster{Weight: 0.83},
			&CapStylistCheckpointAdjuster{Cap: 49768.0},
			&PercentStylistCheckpointAdjuster{Percent: -8.3},
			&MinimumStylistCheckpointAdjuster{Minimum: 20.9},
		},
		Trace:   []string{},
		Floor:   1.9,
		Ceiling: 47259.8,
	}
}

// StylistCheckpointView how screens and exports show a stylist checkpoint.
type StylistCheckpointView struct {
	CodeText     string
	NameText     string
	WeightText   string
	PromoCode    string
	StartsAt     string
	Cost         string
	Active       string
	ChannelText  string
	LeadTimeDays string
	StatusLabel  string
}

func ToStylistCheckpointView(item *StylistCheckpoint) *StylistCheckpointView {
	return &StylistCheckpointView{
		CodeText:     item.Code,
		NameText:     item.Name,
		WeightText:   strconv.FormatFloat(item.Weight, 'f', 2, 64),
		PromoCode:    item.PromoCode,
		StartsAt:     strconv.Itoa(item.StartsAt),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Active:       fmt.Sprintf("%v", item.Active),
		ChannelText:  text.Truncate(item.Channel, 40),
		LeadTimeDays: strconv.Itoa(item.LeadTimeDays),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToStylistCheckpointViews(items []*StylistCheckpoint) []*StylistCheckpointView {
	views := []*StylistCheckpointView{}
	for _, item := range items {
		views = append(views, ToStylistCheckpointView(item))
	}
	return views
}

func SumStylistCheckpointView(view *StylistCheckpointView) (float64, error) {
	parsedWeight, err := strconv.ParseFloat(view.WeightText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse weight: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedWeight + float64(parsedStartsAt) + parsedCost, nil
}

// NormalizeStylistCheckpointCode puts a stylist checkpoint code in its canonical SC- form.
func NormalizeStylistCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SC-") {
		return clean
	}
	return fmt.Sprintf("SC-%v", strings.ReplaceAll(clean, " ", "-"))
}

func StylistCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeStylistCheckpoint runs the default retry policy against a probe that succeeds late.
func ProbeStylistCheckpoint() int {
	policy := retry.DefaultPolicy("stylist-checkpoint")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// StylistCheckpointBudgetFit counts how many amounts fit in a budget of 80995.0, in order.
func StylistCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 80995.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
