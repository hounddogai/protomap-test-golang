package rule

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

// ScheduledMarkdownLedgerStatus where a scheduled markdown ledger is in its life cycle.
type ScheduledMarkdownLedgerStatus string

const (
	ScheduledMarkdownLedgerStatusPlanned    ScheduledMarkdownLedgerStatus = "planned"
	ScheduledMarkdownLedgerStatusScheduled  ScheduledMarkdownLedgerStatus = "scheduled"
	ScheduledMarkdownLedgerStatusInProgress ScheduledMarkdownLedgerStatus = "in_progress"
	ScheduledMarkdownLedgerStatusCompleted  ScheduledMarkdownLedgerStatus = "completed"
	ScheduledMarkdownLedgerStatusCancelled  ScheduledMarkdownLedgerStatus = "cancelled"
)

// ScheduledMarkdownLedger is a scheduled markdown ledger. Its code is unique within a tenant.
type ScheduledMarkdownLedger struct {
	Code      string
	Title     string
	EndsAt    int
	Amount    float64
	BatchSize int
	Pinned    bool
	Budget    float64
	Revision  int
	TaxCode   string
	Brand     string
	Status    ScheduledMarkdownLedgerStatus
}

// IsTerminal reports whether the record can no longer change status.
func (s *ScheduledMarkdownLedger) IsTerminal() bool {
	switch s.Status {
	case ScheduledMarkdownLedgerStatusCancelled:
		return true
	}
	return false
}

func (s *ScheduledMarkdownLedger) CanMoveTo(next ScheduledMarkdownLedgerStatus) bool {
	switch s.Status {
	case ScheduledMarkdownLedgerStatusPlanned:
		switch next {
		case ScheduledMarkdownLedgerStatusScheduled:
			return true
		}
		return false
	case ScheduledMarkdownLedgerStatusScheduled:
		switch next {
		case ScheduledMarkdownLedgerStatusInProgress, ScheduledMarkdownLedgerStatusCancelled:
			return true
		}
		return false
	case ScheduledMarkdownLedgerStatusInProgress:
		switch next {
		case ScheduledMarkdownLedgerStatusCancelled:
			return true
		}
		return false
	case ScheduledMarkdownLedgerStatusCompleted:
		return next == ScheduledMarkdownLedgerStatusCancelled
	}
	return false
}

func (s *ScheduledMarkdownLedger) MoveTo(next ScheduledMarkdownLedgerStatus) error {
	if !s.CanMoveTo(next) {
		return fmt.Errorf("scheduled markdown ledger %v cannot move from %v to %v", s.Code, s.Status, next)
	}
	s.Status = next
	s.EndsAt = int(time.Now().Unix())
	s.Revision += 1
	return nil
}

func (s *ScheduledMarkdownLedger) Label() string {
	return fmt.Sprintf("%v: %v", s.Code, s.Title)
}

func (s *ScheduledMarkdownLedger) EffectiveExposure() float64 {
	return math.Round(float64(s.BatchSize)*s.Amount*100) / 100
}

func (s *ScheduledMarkdownLedger) Copy() *ScheduledMarkdownLedger {
	return &ScheduledMarkdownLedger{
		Code:      s.Code,
		Title:     s.Title,
		EndsAt:    s.EndsAt,
		Amount:    s.Amount,
		BatchSize: s.BatchSize,
		Pinned:    s.Pinned,
		Budget:    s.Budget,
		Revision:  s.Revision,
		TaxCode:   s.TaxCode,
		Brand:     s.Brand,
		Status:    s.Status,
	}
}

func (s *ScheduledMarkdownLedger) GroupKey() string {
	return text.Normalize(s.Title)
}

// NewScheduledMarkdownLedger starts a scheduled markdown ledger in status planned.
func NewScheduledMarkdownLedger(code string, title string) *ScheduledMarkdownLedger {
	return &ScheduledMarkdownLedger{
		Code:      code,
		Title:     title,
		EndsAt:    0,
		Amount:    0.0,
		BatchSize: 0,
		Pinned:    false,
		Budget:    0.0,
		Revision:  0,
		TaxCode:   "",
		Brand:     "",
		Status:    ScheduledMarkdownLedgerStatusPlanned,
	}
}

// ScheduledMarkdownLedgerStore keeps scheduled markdown ledgers by code.
type ScheduledMarkdownLedgerStore interface {
	Find(code string) (*ScheduledMarkdownLedger, bool)
	Save(item *ScheduledMarkdownLedger)
	Remove(code string) bool
	List() []*ScheduledMarkdownLedger
}

// MemoryScheduledMarkdownLedgerStore keeps records in memory, in the order they were first saved.
type MemoryScheduledMarkdownLedgerStore struct {
	Items map[string]*ScheduledMarkdownLedger
	Order []string
}

var _ ScheduledMarkdownLedgerStore = (*MemoryScheduledMarkdownLedgerStore)(nil)

func (m *MemoryScheduledMarkdownLedgerStore) Find(code string) (*ScheduledMarkdownLedger, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryScheduledMarkdownLedgerStore) Save(item *ScheduledMarkdownLedger) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryScheduledMarkdownLedgerStore) Remove(code string) bool {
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

func (m *MemoryScheduledMarkdownLedgerStore) List() []*ScheduledMarkdownLedger {
	out := []*ScheduledMarkdownLedger{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryScheduledMarkdownLedgerStore() ScheduledMarkdownLedgerStore {
	return &MemoryScheduledMarkdownLedgerStore{Items: map[string]*ScheduledMarkdownLedger{}, Order: []string{}}
}

// CachedScheduledMarkdownLedgerStore serves reads from a short-lived cache in front of another store.
type CachedScheduledMarkdownLedgerStore struct {
	Inner  ScheduledMarkdownLedgerStore
	Cache  *cache.TTLCache[*ScheduledMarkdownLedger]
	Hits   int
	Misses int
}

var _ ScheduledMarkdownLedgerStore = (*CachedScheduledMarkdownLedgerStore)(nil)

func (c *CachedScheduledMarkdownLedgerStore) Find(code string) (*ScheduledMarkdownLedger, bool) {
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

func (c *CachedScheduledMarkdownLedgerStore) Save(item *ScheduledMarkdownLedger) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedScheduledMarkdownLedgerStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedScheduledMarkdownLedgerStore) List() []*ScheduledMarkdownLedger {
	return c.Inner.List()
}

func NewCachedScheduledMarkdownLedgerStore(inner ScheduledMarkdownLedgerStore, ttl int, clockValue clock.Clock) ScheduledMarkdownLedgerStore {
	return &CachedScheduledMarkdownLedgerStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ScheduledMarkdownLedger](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ScheduledMarkdownLedgerQuery selects scheduled markdown ledgers. Empty fields match all.
type ScheduledMarkdownLedgerQuery struct {
	Title       string
	MinRevision int
	Statuses    []string
	Limit       int
}

func (s *ScheduledMarkdownLedgerQuery) Matches(item *ScheduledMarkdownLedger) bool {
	if s.Title != "" && text.Normalize(item.Title) != text.Normalize(s.Title) {
		return false
	}
	if item.Revision < s.MinRevision {
		return false
	}
	if len(s.Statuses) > 0 && !slices.Contains(s.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (s *ScheduledMarkdownLedgerQuery) Apply(items []*ScheduledMarkdownLedger) []*ScheduledMarkdownLedger {
	matched := collections.Filter(items, func(candidate *ScheduledMarkdownLedger) bool { return s.Matches(candidate) })
	if s.Limit > 0 && len(matched) > s.Limit {
		return collections.Take(matched, s.Limit)
	}
	return matched
}

func FindScheduledMarkdownLedgers(store ScheduledMarkdownLedgerStore, query *ScheduledMarkdownLedgerQuery) []*ScheduledMarkdownLedger {
	return query.Apply(store.List())
}

// ScheduledMarkdownLedgerFactor is one step of the scheduled markdown ledger calculation.
type ScheduledMarkdownLedgerFactor interface {
	Describe() string
	Adjust(item *ScheduledMarkdownLedger, value float64) float64
}

type RoundingScheduledMarkdownLedgerAdjuster struct {
	Step float64
}

var _ ScheduledMarkdownLedgerFactor = (*RoundingScheduledMarkdownLedgerAdjuster)(nil)

func (r *RoundingScheduledMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingScheduledMarkdownLedgerAdjuster) Adjust(item *ScheduledMarkdownLedger, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapScheduledMarkdownLedgerAdjuster struct {
	Cap float64
}

var _ ScheduledMarkdownLedgerFactor = (*CapScheduledMarkdownLedgerAdjuster)(nil)

func (c *CapScheduledMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapScheduledMarkdownLedgerAdjuster) Adjust(item *ScheduledMarkdownLedger, value float64) float64 {
	return min(value, c.Cap)
}

type PercentScheduledMarkdownLedgerAdjuster struct {
	Percent float64
}

var _ ScheduledMarkdownLedgerFactor = (*PercentScheduledMarkdownLedgerAdjuster)(nil)

func (p *PercentScheduledMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentScheduledMarkdownLedgerAdjuster) Adjust(item *ScheduledMarkdownLedger, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedScheduledMarkdownLedgerAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ScheduledMarkdownLedgerFactor = (*FlaggedScheduledMarkdownLedgerAdjuster)(nil)

func (f *FlaggedScheduledMarkdownLedgerAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedScheduledMarkdownLedgerAdjuster) Adjust(item *ScheduledMarkdownLedger, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ScheduledMarkdownLedgerEngine runs the scheduled markdown ledger steps in order and keeps a trace of each.
type ScheduledMarkdownLedgerEngine struct {
	Steps   []ScheduledMarkdownLedgerFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (s *ScheduledMarkdownLedgerEngine) Price(item *ScheduledMarkdownLedger) float64 {
	current := item.EffectiveExposure()
	s.Trace = []string{}
	for _, step := range s.Steps {
		next := step.Adjust(item, current)
		s.Trace = append(s.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, s.Floor, s.Ceiling)
}

func (s *ScheduledMarkdownLedgerEngine) Explain() string {
	return strings.Join(s.Trace, "\n")
}

func (s *ScheduledMarkdownLedgerEngine) EvaluateAll(items []*ScheduledMarkdownLedger) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = s.Price(item)
	}
	return results
}

func DefaultScheduledMarkdownLedgerEngine(flagsValue *flags.Registry) *ScheduledMarkdownLedgerEngine {
	return &ScheduledMarkdownLedgerEngine{
		Steps: []ScheduledMarkdownLedgerFactor{
			&RoundingScheduledMarkdownLedgerAdjuster{Step: 0.1},
			&CapScheduledMarkdownLedgerAdjuster{Cap: 48335.0},
			&PercentScheduledMarkdownLedgerAdjuster{Percent: -14.7},
			&FlaggedScheduledMarkdownLedgerAdjuster{
				Flags:   flagsValue,
				Flag:    "scheduled-markdown-ledger-global",
				Percent: -3.9,
			},
		},
		Trace:   []string{},
		Floor:   3.9,
		Ceiling: 23773.8,
	}
}

// ScheduledMarkdownLedgerView how screens and exports show a scheduled markdown ledger.
type ScheduledMarkdownLedgerView struct {
	Code        string
	TitleText   string
	EndsAtText  string
	Amount      string
	BatchSize   string
	Pinned      string
	Budget      string
	Revision    string
	TaxCode     string
	Brand       string
	StatusLabel string
}

func ToScheduledMarkdownLedgerView(item *ScheduledMarkdownLedger) *ScheduledMarkdownLedgerView {
	return &ScheduledMarkdownLedgerView{
		Code:        item.Code,
		TitleText:   text.Truncate(item.Title, 64),
		EndsAtText:  strconv.Itoa(item.EndsAt),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		Pinned:      fmt.Sprintf("%v", item.Pinned),
		Budget:      strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Revision:    strconv.Itoa(item.Revision),
		TaxCode:     item.TaxCode,
		Brand:       item.Brand,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToScheduledMarkdownLedgerViews(items []*ScheduledMarkdownLedger) []*ScheduledMarkdownLedgerView {
	views := []*ScheduledMarkdownLedgerView{}
	for _, item := range items {
		views = append(views, ToScheduledMarkdownLedgerView(item))
	}
	return views
}

func SumScheduledMarkdownLedgerView(view *ScheduledMarkdownLedgerView) (float64, error) {
	parsedEndsAt, err := strconv.Atoi(view.EndsAtText)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedEndsAt) + parsedAmount + float64(parsedBatchSize), nil
}

// ProbeScheduledMarkdownLedger runs the default retry policy against a probe that succeeds late.
func ProbeScheduledMarkdownLedger() int {
	policy := retry.DefaultPolicy("scheduled-markdown-ledger")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func ScheduledMarkdownLedgerSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}

// NormalizeScheduledMarkdownLedgerCode puts a scheduled markdown ledger code in its canonical SML- form.
func NormalizeScheduledMarkdownLedgerCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "SML-") {
		return clean
	}
	return fmt.Sprintf("SML-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ScheduledMarkdownLedgerBudgetFit counts how many amounts fit in a budget of 55651.0, in order.
func ScheduledMarkdownLedgerBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 55651.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
