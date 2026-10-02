package score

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

// ManualHandoverEntryStatus where a manual handover entry is in its life cycle.
type ManualHandoverEntryStatus string

const (
	ManualHandoverEntryStatusRequested ManualHandoverEntryStatus = "requested"
	ManualHandoverEntryStatusGranted   ManualHandoverEntryStatus = "granted"
	ManualHandoverEntryStatusRevoked   ManualHandoverEntryStatus = "revoked"
	ManualHandoverEntryStatusExpired   ManualHandoverEntryStatus = "expired"
)

// ManualHandoverEntry is the record of a manual handover entry and its current status.
type ManualHandoverEntry struct {
	Code         string
	Title        string
	Label        string
	Revision     int
	BatchSize    int
	Limit        int
	ReorderPoint int
	Pinned       bool
	Status       ManualHandoverEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualHandoverEntry) IsTerminal() bool {
	switch m.Status {
	case ManualHandoverEntryStatusExpired:
		return true
	}
	return false
}

func (m *ManualHandoverEntry) CanMoveTo(next ManualHandoverEntryStatus) bool {
	switch m.Status {
	case ManualHandoverEntryStatusRequested:
		switch next {
		case ManualHandoverEntryStatusGranted:
			return true
		}
		return false
	case ManualHandoverEntryStatusGranted:
		return next == ManualHandoverEntryStatusRevoked
	case ManualHandoverEntryStatusRevoked:
		switch next {
		case ManualHandoverEntryStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (m *ManualHandoverEntry) MoveTo(next ManualHandoverEntryStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual handover entry %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.Revision += 1
	return nil
}

func (m *ManualHandoverEntry) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "manual handover entry", m.Code)
}

func (m *ManualHandoverEntry) AdjustedLoad() float64 {
	return math.Round((float64(m.ReorderPoint)-float64(m.Limit))*100) / 100
}

func (m *ManualHandoverEntry) Copy() *ManualHandoverEntry {
	return &ManualHandoverEntry{
		Code:         m.Code,
		Title:        m.Title,
		Label:        m.Label,
		Revision:     m.Revision,
		BatchSize:    m.BatchSize,
		Limit:        m.Limit,
		ReorderPoint: m.ReorderPoint,
		Pinned:       m.Pinned,
		Status:       m.Status,
	}
}

func (m *ManualHandoverEntry) GroupKey() string {
	return text.Normalize(m.Title)
}

// NewManualHandoverEntry starts a manual handover entry in status requested.
func NewManualHandoverEntry(code string, title string) *ManualHandoverEntry {
	return &ManualHandoverEntry{
		Code:         code,
		Title:        title,
		Label:        "",
		Revision:     0,
		BatchSize:    0,
		Limit:        0,
		ReorderPoint: 0,
		Pinned:       false,
		Status:       ManualHandoverEntryStatusRequested,
	}
}

// ManualHandoverEntryRule is a rule a manual handover entry must pass. Check returns its problems, or none.
type ManualHandoverEntryRule interface {
	Check(item *ManualHandoverEntry) []string
}

type ManualHandoverEntryRequiredTitleRule struct {
	Message string
}

var _ ManualHandoverEntryRule = (*ManualHandoverEntryRequiredTitleRule)(nil)

func (m *ManualHandoverEntryRequiredTitleRule) Check(item *ManualHandoverEntry) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualHandoverEntryTitleLengthRule struct {
	MaxLength int
}

var _ ManualHandoverEntryRule = (*ManualHandoverEntryTitleLengthRule)(nil)

func (m *ManualHandoverEntryTitleLengthRule) Check(item *ManualHandoverEntry) []string {
	size := len(item.Title)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualHandoverEntryRequiredLabelRule struct {
	Message string
}

var _ ManualHandoverEntryRule = (*ManualHandoverEntryRequiredLabelRule)(nil)

func (m *ManualHandoverEntryRequiredLabelRule) Check(item *ManualHandoverEntry) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualHandoverEntryAllowedTitleRule struct {
	Allowed []string
}

var _ ManualHandoverEntryRule = (*ManualHandoverEntryAllowedTitleRule)(nil)

func (m *ManualHandoverEntryAllowedTitleRule) Check(item *ManualHandoverEntry) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is inconsistent", item.Title)}
	}
	return []string{}
}

// ManualHandoverEntryValidator runs every rule of a manual handover entry.
type ManualHandoverEntryValidator struct {
	Rules []ManualHandoverEntryRule
}

func (m *ManualHandoverEntryValidator) Validate(item *ManualHandoverEntry) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualHandoverEntryValidator) RequireValid(item *ManualHandoverEntry) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualHandoverEntryValidator) ValidateAll(items []*ManualHandoverEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualHandoverEntryValidator() *ManualHandoverEntryValidator {
	return &ManualHandoverEntryValidator{
		Rules: []ManualHandoverEntryRule{
			&ManualHandoverEntryRequiredTitleRule{Message: "manual handover entry needs this field"},
			&ManualHandoverEntryTitleLengthRule{MaxLength: 80},
			&ManualHandoverEntryRequiredLabelRule{Message: "manual handover entry needs a value"},
			&ManualHandoverEntryAllowedTitleRule{Allowed: []string{"scheduled", "rolling", "strict"}},
		},
	}
}

// ManualHandoverEntryStore keeps manual handover entries by code.
type ManualHandoverEntryStore interface {
	Find(code string) (*ManualHandoverEntry, bool)
	Save(item *ManualHandoverEntry)
	Remove(code string) bool
	List() []*ManualHandoverEntry
}

// MemoryManualHandoverEntryStore keeps records in memory, in the order they were first saved.
type MemoryManualHandoverEntryStore struct {
	Items map[string]*ManualHandoverEntry
	Order []string
}

var _ ManualHandoverEntryStore = (*MemoryManualHandoverEntryStore)(nil)

func (m *MemoryManualHandoverEntryStore) Find(code string) (*ManualHandoverEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualHandoverEntryStore) Save(item *ManualHandoverEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualHandoverEntryStore) Remove(code string) bool {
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

func (m *MemoryManualHandoverEntryStore) List() []*ManualHandoverEntry {
	out := []*ManualHandoverEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualHandoverEntryStore() ManualHandoverEntryStore {
	return &MemoryManualHandoverEntryStore{Items: map[string]*ManualHandoverEntry{}, Order: []string{}}
}

// CachedManualHandoverEntryStore serves reads from a short-lived cache in front of another store.
type CachedManualHandoverEntryStore struct {
	Inner  ManualHandoverEntryStore
	Cache  *cache.TTLCache[*ManualHandoverEntry]
	Hits   int
	Misses int
}

var _ ManualHandoverEntryStore = (*CachedManualHandoverEntryStore)(nil)

func (c *CachedManualHandoverEntryStore) Find(code string) (*ManualHandoverEntry, bool) {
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

func (c *CachedManualHandoverEntryStore) Save(item *ManualHandoverEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualHandoverEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualHandoverEntryStore) List() []*ManualHandoverEntry {
	return c.Inner.List()
}

func NewCachedManualHandoverEntryStore(inner ManualHandoverEntryStore, ttl int, clockValue clock.Clock) ManualHandoverEntryStore {
	return &CachedManualHandoverEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualHandoverEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualHandoverEntryQuery selects manual handover entries. Empty fields match all.
type ManualHandoverEntryQuery struct {
	Title        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (m *ManualHandoverEntryQuery) Matches(item *ManualHandoverEntry) bool {
	if m.Title != "" && text.Normalize(item.Title) != text.Normalize(m.Title) {
		return false
	}
	if item.BatchSize < m.MinBatchSize {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualHandoverEntryQuery) Apply(items []*ManualHandoverEntry) []*ManualHandoverEntry {
	matched := collections.Filter(items, func(candidate *ManualHandoverEntry) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualHandoverEntries(store ManualHandoverEntryStore, query *ManualHandoverEntryQuery) []*ManualHandoverEntry {
	return query.Apply(store.List())
}

// ManualHandoverEntryAdjuster is one step of the manual handover entry calculation.
type ManualHandoverEntryAdjuster interface {
	Describe() string
	Adjust(item *ManualHandoverEntry, value float64) float64
}

type RoundingManualHandoverEntryAdjuster struct {
	Step float64
}

var _ ManualHandoverEntryAdjuster = (*RoundingManualHandoverEntryAdjuster)(nil)

func (r *RoundingManualHandoverEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualHandoverEntryAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type ManualHandoverEntryBatchSizeOffsetAdjuster struct {
	Weight float64
}

var _ ManualHandoverEntryAdjuster = (*ManualHandoverEntryBatchSizeOffsetAdjuster)(nil)

func (m *ManualHandoverEntryBatchSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus batch size times %v", m.Weight)
}

func (m *ManualHandoverEntryBatchSizeOffsetAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	return value + float64(item.BatchSize)*m.Weight
}

type FlaggedManualHandoverEntryAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualHandoverEntryAdjuster = (*FlaggedManualHandoverEntryAdjuster)(nil)

func (f *FlaggedManualHandoverEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualHandoverEntryAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TitleManualHandoverEntryAdjuster struct {
	Factors map[string]float64
}

var _ ManualHandoverEntryAdjuster = (*TitleManualHandoverEntryAdjuster)(nil)

func (tmhea *TitleManualHandoverEntryAdjuster) Describe() string {
	return "by title"
}

func (tmhea *TitleManualHandoverEntryAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	factor, ok := tmhea.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentManualHandoverEntryAdjuster struct {
	Percent float64
}

var _ ManualHandoverEntryAdjuster = (*PercentManualHandoverEntryAdjuster)(nil)

func (p *PercentManualHandoverEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualHandoverEntryAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapManualHandoverEntryAdjuster struct {
	Cap float64
}

var _ ManualHandoverEntryAdjuster = (*CapManualHandoverEntryAdjuster)(nil)

func (c *CapManualHandoverEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualHandoverEntryAdjuster) Adjust(item *ManualHandoverEntry, value float64) float64 {
	return min(value, c.Cap)
}

// ManualHandoverEntryEngine runs the manual handover entry steps in order and keeps a trace of each.
type ManualHandoverEntryEngine struct {
	Steps   []ManualHandoverEntryAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualHandoverEntryEngine) Evaluate(item *ManualHandoverEntry) float64 {
	current := item.AdjustedLoad()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualHandoverEntryEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualHandoverEntryEngine) EvaluateAll(items []*ManualHandoverEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Evaluate(item)
	}
	return results
}

func DefaultManualHandoverEntryEngine(flagsValue *flags.Registry) *ManualHandoverEntryEngine {
	return &ManualHandoverEntryEngine{
		Steps: []ManualHandoverEntryAdjuster{
			&RoundingManualHandoverEntryAdjuster{Step: 1.0},
			&ManualHandoverEntryBatchSizeOffsetAdjuster{Weight: 0.67},
			&FlaggedManualHandoverEntryAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-handover-entry-weighted",
				Percent: -6.6,
			},
			&TitleManualHandoverEntryAdjuster{Factors: map[string]float64{"west": 1.23, "online": 0.7}},
			&PercentManualHandoverEntryAdjuster{Percent: 22.1},
			&CapManualHandoverEntryAdjuster{Cap: 5105.0},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 14850.1,
	}
}

// ManualHandoverEntryBudgetFit counts how many amounts fit in a budget of 34628.0, in order.
func ManualHandoverEntryBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 34628.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyManualHandoverEntry names the band a manual handover entry score falls in.
func ClassifyManualHandoverEntry(scoreValue float64) string {
	if scoreValue < 12.1 {
		return "ok"
	}
	if scoreValue < 23.5 {
		return "minimal"
	}
	if scoreValue < 40.1 {
		return "elevated"
	}
	if scoreValue < 54.8 {
		return "critical"
	}
	return "medium"
}

// NormalizeManualHandoverEntryCode puts a manual handover entry code in its canonical MHE- form.
func NormalizeManualHandoverEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MHE-") {
		return clean
	}
	return fmt.Sprintf("MHE-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ProbeManualHandoverEntry runs the default retry policy against a probe that succeeds late.
func ProbeManualHandoverEntry() int {
	policy := retry.DefaultPolicy("manual-handover-entry")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
