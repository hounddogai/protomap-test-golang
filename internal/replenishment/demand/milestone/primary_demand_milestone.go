// Package milestone holds the primary demand milestone records of replenishment's demand work, and the rules,
// stores, and calculations around them.
package milestone

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryDemandMilestoneStatus where a primary demand milestone is in its life cycle.
type PrimaryDemandMilestoneStatus string

const (
	PrimaryDemandMilestoneStatusProposed  PrimaryDemandMilestoneStatus = "proposed"
	PrimaryDemandMilestoneStatusApproved  PrimaryDemandMilestoneStatus = "approved"
	PrimaryDemandMilestoneStatusRejected  PrimaryDemandMilestoneStatus = "rejected"
	PrimaryDemandMilestoneStatusWithdrawn PrimaryDemandMilestoneStatus = "withdrawn"
)

// PrimaryDemandMilestone is the record of a primary demand milestone and its current status.
type PrimaryDemandMilestone struct {
	Code      string
	Label     string
	Sequence  int
	Timezone  string
	Discount  float64
	BatchSize int
	Budget    float64
	Rate      float64
	Status    PrimaryDemandMilestoneStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryDemandMilestone) IsTerminal() bool {
	switch p.Status {
	case PrimaryDemandMilestoneStatusWithdrawn:
		return true
	}
	return false
}

func (p *PrimaryDemandMilestone) CanMoveTo(next PrimaryDemandMilestoneStatus) bool {
	switch p.Status {
	case PrimaryDemandMilestoneStatusProposed:
		switch next {
		case PrimaryDemandMilestoneStatusApproved, PrimaryDemandMilestoneStatusWithdrawn:
			return true
		}
		return false
	case PrimaryDemandMilestoneStatusApproved:
		switch next {
		case PrimaryDemandMilestoneStatusRejected, PrimaryDemandMilestoneStatusWithdrawn:
			return true
		}
		return false
	case PrimaryDemandMilestoneStatusRejected:
		switch next {
		case PrimaryDemandMilestoneStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryDemandMilestone) MoveTo(next PrimaryDemandMilestoneStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary demand milestone %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryDemandMilestone) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Label)
}

func (p *PrimaryDemandMilestone) WeightedLoad() float64 {
	return math.Round(p.Budget*p.Discount*100) / 100
}

func (p *PrimaryDemandMilestone) Copy() *PrimaryDemandMilestone {
	return &PrimaryDemandMilestone{
		Code:      p.Code,
		Label:     p.Label,
		Sequence:  p.Sequence,
		Timezone:  p.Timezone,
		Discount:  p.Discount,
		BatchSize: p.BatchSize,
		Budget:    p.Budget,
		Rate:      p.Rate,
		Status:    p.Status,
	}
}

func (p *PrimaryDemandMilestone) GroupKey() string {
	return text.Normalize(p.Label)
}

// NewPrimaryDemandMilestone starts a primary demand milestone in status proposed.
func NewPrimaryDemandMilestone(code string, label string) *PrimaryDemandMilestone {
	return &PrimaryDemandMilestone{
		Code:      code,
		Label:     label,
		Sequence:  0,
		Timezone:  "",
		Discount:  0.0,
		BatchSize: 0,
		Budget:    0.0,
		Rate:      0.0,
		Status:    PrimaryDemandMilestoneStatusProposed,
	}
}

// PrimaryDemandMilestoneRule is a rule a primary demand milestone must pass. Check returns its problems, or
// none.
type PrimaryDemandMilestoneRule interface {
	Check(item *PrimaryDemandMilestone) []string
}

type PrimaryDemandMilestoneTimezoneLengthRule struct {
	MaxLength int
}

var _ PrimaryDemandMilestoneRule = (*PrimaryDemandMilestoneTimezoneLengthRule)(nil)

func (p *PrimaryDemandMilestoneTimezoneLengthRule) Check(item *PrimaryDemandMilestone) []string {
	size := len(item.Timezone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("timezone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryDemandMilestoneCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryDemandMilestoneRule = (*PrimaryDemandMilestoneCodeLengthRule)(nil)

func (p *PrimaryDemandMilestoneCodeLengthRule) Check(item *PrimaryDemandMilestone) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryDemandMilestoneCodePrefixRule struct {
	Prefix string
}

var _ PrimaryDemandMilestoneRule = (*PrimaryDemandMilestoneCodePrefixRule)(nil)

func (p *PrimaryDemandMilestoneCodePrefixRule) Check(item *PrimaryDemandMilestone) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

type PrimaryDemandMilestoneSequenceRangeRule struct {
	Min int
	Max int
}

var _ PrimaryDemandMilestoneRule = (*PrimaryDemandMilestoneSequenceRangeRule)(nil)

func (p *PrimaryDemandMilestoneSequenceRangeRule) Check(item *PrimaryDemandMilestone) []string {
	value := item.Sequence
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("sequence %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

// PrimaryDemandMilestoneValidator runs every rule of a primary demand milestone.
type PrimaryDemandMilestoneValidator struct {
	Rules []PrimaryDemandMilestoneRule
}

func (p *PrimaryDemandMilestoneValidator) Validate(item *PrimaryDemandMilestone) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryDemandMilestoneValidator) RequireValid(item *PrimaryDemandMilestone) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryDemandMilestoneValidator) ValidateAll(items []*PrimaryDemandMilestone) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryDemandMilestoneValidator() *PrimaryDemandMilestoneValidator {
	return &PrimaryDemandMilestoneValidator{
		Rules: []PrimaryDemandMilestoneRule{
			&PrimaryDemandMilestoneTimezoneLengthRule{MaxLength: 32},
			&PrimaryDemandMilestoneCodeLengthRule{MaxLength: 1000},
			&PrimaryDemandMilestoneCodePrefixRule{Prefix: "REF"},
			&PrimaryDemandMilestoneSequenceRangeRule{Min: 255, Max: 1000},
		},
	}
}

// PrimaryDemandMilestoneStore keeps primary demand milestones by code.
type PrimaryDemandMilestoneStore interface {
	Find(code string) (*PrimaryDemandMilestone, bool)
	Save(item *PrimaryDemandMilestone)
	Remove(code string) bool
	List() []*PrimaryDemandMilestone
}

// MemoryPrimaryDemandMilestoneStore keeps records in memory, in the order they were first saved.
type MemoryPrimaryDemandMilestoneStore struct {
	Items map[string]*PrimaryDemandMilestone
	Order []string
}

var _ PrimaryDemandMilestoneStore = (*MemoryPrimaryDemandMilestoneStore)(nil)

func (m *MemoryPrimaryDemandMilestoneStore) Find(code string) (*PrimaryDemandMilestone, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPrimaryDemandMilestoneStore) Save(item *PrimaryDemandMilestone) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPrimaryDemandMilestoneStore) Remove(code string) bool {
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

func (m *MemoryPrimaryDemandMilestoneStore) List() []*PrimaryDemandMilestone {
	out := []*PrimaryDemandMilestone{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPrimaryDemandMilestoneStore() PrimaryDemandMilestoneStore {
	return &MemoryPrimaryDemandMilestoneStore{Items: map[string]*PrimaryDemandMilestone{}, Order: []string{}}
}

// CachedPrimaryDemandMilestoneStore serves reads from a short-lived cache in front of another store.
type CachedPrimaryDemandMilestoneStore struct {
	Inner  PrimaryDemandMilestoneStore
	Cache  *cache.TTLCache[*PrimaryDemandMilestone]
	Hits   int
	Misses int
}

var _ PrimaryDemandMilestoneStore = (*CachedPrimaryDemandMilestoneStore)(nil)

func (c *CachedPrimaryDemandMilestoneStore) Find(code string) (*PrimaryDemandMilestone, bool) {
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

func (c *CachedPrimaryDemandMilestoneStore) Save(item *PrimaryDemandMilestone) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPrimaryDemandMilestoneStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPrimaryDemandMilestoneStore) List() []*PrimaryDemandMilestone {
	return c.Inner.List()
}

func NewCachedPrimaryDemandMilestoneStore(inner PrimaryDemandMilestoneStore, ttl int, clockValue clock.Clock) PrimaryDemandMilestoneStore {
	return &CachedPrimaryDemandMilestoneStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PrimaryDemandMilestone](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PrimaryDemandMilestoneQuery selects primary demand milestones. Empty fields match all.
type PrimaryDemandMilestoneQuery struct {
	Label        string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (p *PrimaryDemandMilestoneQuery) Matches(item *PrimaryDemandMilestone) bool {
	if p.Label != "" && text.Normalize(item.Label) != text.Normalize(p.Label) {
		return false
	}
	if item.BatchSize < p.MinBatchSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PrimaryDemandMilestoneQuery) Apply(items []*PrimaryDemandMilestone) []*PrimaryDemandMilestone {
	matched := collections.Filter(items, func(candidate *PrimaryDemandMilestone) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPrimaryDemandMilestones(store PrimaryDemandMilestoneStore, query *PrimaryDemandMilestoneQuery) []*PrimaryDemandMilestone {
	return query.Apply(store.List())
}

// PrimaryDemandMilestoneView how screens and exports show a primary demand milestone.
type PrimaryDemandMilestoneView struct {
	CodeText     string
	Label        string
	SequenceText string
	Timezone     string
	Discount     string
	BatchSize    string
	Budget       string
	RateText     string
	StatusLabel  string
}

func ToPrimaryDemandMilestoneView(item *PrimaryDemandMilestone) *PrimaryDemandMilestoneView {
	return &PrimaryDemandMilestoneView{
		CodeText:     item.Code,
		Label:        text.Truncate(item.Label, 80),
		SequenceText: strconv.Itoa(item.Sequence),
		Timezone:     item.Timezone,
		Discount:     strconv.FormatFloat(item.Discount, 'f', 2, 64),
		BatchSize:    strconv.Itoa(item.BatchSize),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		RateText:     strconv.FormatFloat(item.Rate, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryDemandMilestoneViews(items []*PrimaryDemandMilestone) []*PrimaryDemandMilestoneView {
	views := []*PrimaryDemandMilestoneView{}
	for _, item := range items {
		views = append(views, ToPrimaryDemandMilestoneView(item))
	}
	return views
}

func SumPrimaryDemandMilestoneView(view *PrimaryDemandMilestoneView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedSequence) + parsedDiscount + float64(parsedBatchSize), nil
}

// PrimaryDemandMilestoneReport totals of primary demand milestones by label.
type PrimaryDemandMilestoneReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PrimaryDemandMilestoneReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PrimaryDemandMilestoneReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"label", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPrimaryDemandMilestoneReport(title string, items []*PrimaryDemandMilestone, clockValue clock.Clock) *PrimaryDemandMilestoneReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PrimaryDemandMilestoneReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PrimaryDemandMilestoneManager moves primary demand milestones through their life cycle and keeps a journal
// of what it did.
type PrimaryDemandMilestoneManager struct {
	Store     PrimaryDemandMilestoneStore
	Validator *PrimaryDemandMilestoneValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PrimaryDemandMilestoneManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PrimaryDemandMilestoneManager) Advance(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary demand milestone %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PrimaryDemandMilestoneStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (p *PrimaryDemandMilestoneManager) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("primary demand milestone %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PrimaryDemandMilestoneStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (p *PrimaryDemandMilestoneManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPrimaryDemandMilestoneManager(store PrimaryDemandMilestoneStore, clockValue clock.Clock) *PrimaryDemandMilestoneManager {
	return &PrimaryDemandMilestoneManager{
		Store:     store,
		Validator: DefaultPrimaryDemandMilestoneValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

func PrimaryDemandMilestoneWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.5
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PrimaryDemandMilestoneSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

// ClassifyPrimaryDemandMilestone names the band a primary demand milestone score falls in.
func ClassifyPrimaryDemandMilestone(score float64) string {
	if score < 2.3 {
		return "medium"
	}
	if score < 56.0 {
		return "watch"
	}
	if score < 68.7 {
		return "ok"
	}
	return "high"
}

func PrimaryDemandMilestoneBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}
