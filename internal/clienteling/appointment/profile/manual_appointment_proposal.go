package profile

import (
	"fmt"
	"maps"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualAppointmentProposalStatus where a manual appointment proposal is in its life cycle.
type ManualAppointmentProposalStatus string

const (
	ManualAppointmentProposalStatusProposed  ManualAppointmentProposalStatus = "proposed"
	ManualAppointmentProposalStatusApproved  ManualAppointmentProposalStatus = "approved"
	ManualAppointmentProposalStatusRejected  ManualAppointmentProposalStatus = "rejected"
	ManualAppointmentProposalStatusWithdrawn ManualAppointmentProposalStatus = "withdrawn"
)

// ManualAppointmentProposal is a manual appointment proposal. Its code is unique within a tenant.
type ManualAppointmentProposal struct {
	Code         string
	Name         string
	ContactEmail string
	StoreID      string
	Region       string
	Pinned       bool
	Unit         string
	Visible      bool
	StartsAt     int
	UpdatedAt    int
	Status       ManualAppointmentProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualAppointmentProposal) IsTerminal() bool {
	switch m.Status {
	case ManualAppointmentProposalStatusWithdrawn:
		return true
	}
	return false
}

func (m *ManualAppointmentProposal) CanMoveTo(next ManualAppointmentProposalStatus) bool {
	switch m.Status {
	case ManualAppointmentProposalStatusProposed:
		switch next {
		case ManualAppointmentProposalStatusRejected, ManualAppointmentProposalStatusWithdrawn:
			return true
		}
		return false
	case ManualAppointmentProposalStatusApproved:
		switch next {
		case ManualAppointmentProposalStatusWithdrawn:
			return true
		}
		return false
	case ManualAppointmentProposalStatusRejected:
		switch next {
		case ManualAppointmentProposalStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (m *ManualAppointmentProposal) MoveTo(next ManualAppointmentProposalStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual appointment proposal %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.StartsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualAppointmentProposal) Label() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Name)
}

func (m *ManualAppointmentProposal) WeightedValue() float64 {
	return math.Round(float64(m.UpdatedAt)*float64(m.StartsAt)*100) / 100
}

func (m *ManualAppointmentProposal) Copy() *ManualAppointmentProposal {
	return &ManualAppointmentProposal{
		Code:         m.Code,
		Name:         m.Name,
		ContactEmail: m.ContactEmail,
		StoreID:      m.StoreID,
		Region:       m.Region,
		Pinned:       m.Pinned,
		Unit:         m.Unit,
		Visible:      m.Visible,
		StartsAt:     m.StartsAt,
		UpdatedAt:    m.UpdatedAt,
		Status:       m.Status,
	}
}

func (m *ManualAppointmentProposal) GroupKey() string {
	return text.Normalize(m.Region)
}

// NewManualAppointmentProposal starts a manual appointment proposal in status proposed.
func NewManualAppointmentProposal(code string, name string) *ManualAppointmentProposal {
	return &ManualAppointmentProposal{
		Code:         code,
		Name:         name,
		ContactEmail: "",
		StoreID:      "",
		Region:       "",
		Pinned:       false,
		Unit:         "",
		Visible:      false,
		StartsAt:     0,
		UpdatedAt:    0,
		Status:       ManualAppointmentProposalStatusProposed,
	}
}

// ManualAppointmentProposalRule is a rule a manual appointment proposal must pass. Check returns its
// problems, or none.
type ManualAppointmentProposalRule interface {
	Check(item *ManualAppointmentProposal) []string
}

type ManualAppointmentProposalStartsAtRangeRule struct {
	Min int
	Max int
}

var _ ManualAppointmentProposalRule = (*ManualAppointmentProposalStartsAtRangeRule)(nil)

func (m *ManualAppointmentProposalStartsAtRangeRule) Check(item *ManualAppointmentProposal) []string {
	value := item.StartsAt
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("starts at %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("starts at %v is above %v", value, m.Max))
	}
	return problems
}

type ManualAppointmentProposalRequiredContactEmailRule struct {
	Message string
}

var _ ManualAppointmentProposalRule = (*ManualAppointmentProposalRequiredContactEmailRule)(nil)

func (m *ManualAppointmentProposalRequiredContactEmailRule) Check(item *ManualAppointmentProposal) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualAppointmentProposalPinnedGuardRule struct {
	Limit int
}

var _ ManualAppointmentProposalRule = (*ManualAppointmentProposalPinnedGuardRule)(nil)

func (m *ManualAppointmentProposalPinnedGuardRule) Check(item *ManualAppointmentProposal) []string {
	if item.Pinned && item.StartsAt > m.Limit {
		return []string{fmt.Sprintf("starts at %v exceeds %v while pinned", item.StartsAt, m.Limit)}
	}
	return []string{}
}

// ManualAppointmentProposalValidator runs every rule of a manual appointment proposal.
type ManualAppointmentProposalValidator struct {
	Rules []ManualAppointmentProposalRule
}

func (m *ManualAppointmentProposalValidator) Validate(item *ManualAppointmentProposal) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualAppointmentProposalValidator) RequireValid(item *ManualAppointmentProposal) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualAppointmentProposalValidator) ValidateAll(items []*ManualAppointmentProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualAppointmentProposalValidator() *ManualAppointmentProposalValidator {
	return &ManualAppointmentProposalValidator{
		Rules: []ManualAppointmentProposalRule{
			&ManualAppointmentProposalStartsAtRangeRule{Min: 80, Max: 3600},
			&ManualAppointmentProposalRequiredContactEmailRule{
				Message: "manual appointment proposal needs an entry",
			},
			&ManualAppointmentProposalPinnedGuardRule{Limit: 3600},
		},
	}
}

// ManualAppointmentProposalStore keeps manual appointment proposals by code.
type ManualAppointmentProposalStore interface {
	Find(code string) (*ManualAppointmentProposal, bool)
	Save(item *ManualAppointmentProposal)
	Remove(code string) bool
	List() []*ManualAppointmentProposal
}

// MemoryManualAppointmentProposalStore keeps records in memory, in the order they were first saved.
type MemoryManualAppointmentProposalStore struct {
	Items map[string]*ManualAppointmentProposal
	Order []string
}

var _ ManualAppointmentProposalStore = (*MemoryManualAppointmentProposalStore)(nil)

func (m *MemoryManualAppointmentProposalStore) Find(code string) (*ManualAppointmentProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualAppointmentProposalStore) Save(item *ManualAppointmentProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualAppointmentProposalStore) Remove(code string) bool {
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

func (m *MemoryManualAppointmentProposalStore) List() []*ManualAppointmentProposal {
	out := []*ManualAppointmentProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualAppointmentProposalStore() ManualAppointmentProposalStore {
	return &MemoryManualAppointmentProposalStore{
		Items: map[string]*ManualAppointmentProposal{},
		Order: []string{},
	}
}

// CachedManualAppointmentProposalStore serves reads from a short-lived cache in front of another store.
type CachedManualAppointmentProposalStore struct {
	Inner  ManualAppointmentProposalStore
	Cache  *cache.TTLCache[*ManualAppointmentProposal]
	Hits   int
	Misses int
}

var _ ManualAppointmentProposalStore = (*CachedManualAppointmentProposalStore)(nil)

func (c *CachedManualAppointmentProposalStore) Find(code string) (*ManualAppointmentProposal, bool) {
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

func (c *CachedManualAppointmentProposalStore) Save(item *ManualAppointmentProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualAppointmentProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualAppointmentProposalStore) List() []*ManualAppointmentProposal {
	return c.Inner.List()
}

func NewCachedManualAppointmentProposalStore(inner ManualAppointmentProposalStore, ttl int, clockValue clock.Clock) ManualAppointmentProposalStore {
	return &CachedManualAppointmentProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualAppointmentProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualAppointmentProposalQuery selects manual appointment proposals. Empty fields match all.
type ManualAppointmentProposalQuery struct {
	Region       string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (m *ManualAppointmentProposalQuery) Matches(item *ManualAppointmentProposal) bool {
	if m.Region != "" && text.Normalize(item.Region) != text.Normalize(m.Region) {
		return false
	}
	if item.UpdatedAt < m.MinUpdatedAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualAppointmentProposalQuery) Apply(items []*ManualAppointmentProposal) []*ManualAppointmentProposal {
	matched := collections.Filter(items, func(candidate *ManualAppointmentProposal) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualAppointmentProposals(store ManualAppointmentProposalStore, query *ManualAppointmentProposalQuery) []*ManualAppointmentProposal {
	return query.Apply(store.List())
}

// ManualAppointmentProposalModifier is one step of the manual appointment proposal calculation.
type ManualAppointmentProposalModifier interface {
	Describe() string
	Adjust(item *ManualAppointmentProposal, value float64) float64
}

type RoundingManualAppointmentProposalAdjuster struct {
	Step float64
}

var _ ManualAppointmentProposalModifier = (*RoundingManualAppointmentProposalAdjuster)(nil)

func (r *RoundingManualAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingManualAppointmentProposalAdjuster) Adjust(item *ManualAppointmentProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumManualAppointmentProposalAdjuster struct {
	Minimum float64
}

var _ ManualAppointmentProposalModifier = (*MinimumManualAppointmentProposalAdjuster)(nil)

func (m *MinimumManualAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualAppointmentProposalAdjuster) Adjust(item *ManualAppointmentProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentManualAppointmentProposalAdjuster struct {
	Percent float64
}

var _ ManualAppointmentProposalModifier = (*PercentManualAppointmentProposalAdjuster)(nil)

func (p *PercentManualAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualAppointmentProposalAdjuster) Adjust(item *ManualAppointmentProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedManualAppointmentProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualAppointmentProposalModifier = (*FlaggedManualAppointmentProposalAdjuster)(nil)

func (f *FlaggedManualAppointmentProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualAppointmentProposalAdjuster) Adjust(item *ManualAppointmentProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// ManualAppointmentProposalEngine runs the manual appointment proposal steps in order and keeps a trace of
// each.
type ManualAppointmentProposalEngine struct {
	Steps   []ManualAppointmentProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualAppointmentProposalEngine) Price(item *ManualAppointmentProposal) float64 {
	current := item.WeightedValue()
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

func (m *ManualAppointmentProposalEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualAppointmentProposalEngine) EvaluateAll(items []*ManualAppointmentProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Price(item)
	}
	return results
}

func DefaultManualAppointmentProposalEngine(flagsValue *flags.Registry) *ManualAppointmentProposalEngine {
	return &ManualAppointmentProposalEngine{
		Steps: []ManualAppointmentProposalModifier{
			&RoundingManualAppointmentProposalAdjuster{Step: 0.5},
			&MinimumManualAppointmentProposalAdjuster{Minimum: 29.6},
			&PercentManualAppointmentProposalAdjuster{Percent: -10.4},
			&FlaggedManualAppointmentProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-appointment-proposal-batched",
				Percent: -9.9,
			},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 28013.8,
	}
}

// ManualAppointmentProposalReport totals of manual appointment proposals by region.
type ManualAppointmentProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (m *ManualAppointmentProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(m.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return m.Totals[key] })
	return collections.Take(ranked, count)
}

func (m *ManualAppointmentProposalReport) Render() string {
	tableValue := table.NewTable(m.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(m.Totals)) {
		total := m.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(m.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildManualAppointmentProposalReport(title string, items []*ManualAppointmentProposal, clockValue clock.Clock) *ManualAppointmentProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &ManualAppointmentProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ManualAppointmentProposalWorkflow moves manual appointment proposals through their life cycle and keeps a
// journal of what it did.
type ManualAppointmentProposalWorkflow struct {
	Store     ManualAppointmentProposalStore
	Validator *ManualAppointmentProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualAppointmentProposalEngine
}

func (m *ManualAppointmentProposalWorkflow) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualAppointmentProposalWorkflow) Submit(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual appointment proposal %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualAppointmentProposalStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (m *ManualAppointmentProposalWorkflow) Settle(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual appointment proposal %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualAppointmentProposalStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (m *ManualAppointmentProposalWorkflow) Estimate(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual appointment proposal %v not found", code)
	}
	result := m.Engine.Price(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualAppointmentProposalWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.StartsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualAppointmentProposalWorkflow(store ManualAppointmentProposalStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualAppointmentProposalWorkflow {
	return &ManualAppointmentProposalWorkflow{
		Store:     store,
		Validator: DefaultManualAppointmentProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualAppointmentProposalEngine(flagsValue),
	}
}

func MergeManualAppointmentProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeManualAppointmentProposalCode puts a manual appointment proposal code in its canonical MAP- form.
func NormalizeManualAppointmentProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MAP-") {
		return clean
	}
	return fmt.Sprintf("MAP-%v", strings.ReplaceAll(clean, " ", "-"))
}
