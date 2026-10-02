package checkpoint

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

// JournalEntryStatus where a journal entry is in its life cycle.
type JournalEntryStatus string

const (
	JournalEntryStatusProposed  JournalEntryStatus = "proposed"
	JournalEntryStatusApproved  JournalEntryStatus = "approved"
	JournalEntryStatusRejected  JournalEntryStatus = "rejected"
	JournalEntryStatusWithdrawn JournalEntryStatus = "withdrawn"
)

// JournalEntry is a journal entry. Its code is unique within a tenant.
type JournalEntry struct {
	Code         string
	Title        string
	Minimum      float64
	Ratio        float64
	ContactEmail string
	DiscountRate float64
	Region       string
	Margin       float64
	GraceDays    int
	Weight       float64
	Timezone     string
	Status       JournalEntryStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalEntry) IsTerminal() bool {
	switch j.Status {
	case JournalEntryStatusWithdrawn:
		return true
	}
	return false
}

func (j *JournalEntry) CanMoveTo(next JournalEntryStatus) bool {
	switch j.Status {
	case JournalEntryStatusProposed:
		return next == JournalEntryStatusApproved || next == JournalEntryStatusRejected
	case JournalEntryStatusApproved:
		return next == JournalEntryStatusWithdrawn
	case JournalEntryStatusRejected:
		switch next {
		case JournalEntryStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (j *JournalEntry) MoveTo(next JournalEntryStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal entry %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalEntry) Label() string {
	return fmt.Sprintf("%v %v", "journal entry", j.Code)
}

func (j *JournalEntry) NetVolume() float64 {
	return math.Round(j.Margin*float64(j.GraceDays)*100) / 100
}

func (j *JournalEntry) Copy() *JournalEntry {
	return &JournalEntry{
		Code:         j.Code,
		Title:        j.Title,
		Minimum:      j.Minimum,
		Ratio:        j.Ratio,
		ContactEmail: j.ContactEmail,
		DiscountRate: j.DiscountRate,
		Region:       j.Region,
		Margin:       j.Margin,
		GraceDays:    j.GraceDays,
		Weight:       j.Weight,
		Timezone:     j.Timezone,
		Status:       j.Status,
	}
}

func (j *JournalEntry) GroupKey() string {
	return text.Normalize(j.Region)
}

// NewJournalEntry starts a journal entry in status proposed.
func NewJournalEntry(code string, title string) *JournalEntry {
	return &JournalEntry{
		Code:         code,
		Title:        title,
		Minimum:      0.0,
		Ratio:        0.0,
		ContactEmail: "",
		DiscountRate: 0.0,
		Region:       "",
		Margin:       0.0,
		GraceDays:    0,
		Weight:       0.0,
		Timezone:     "",
		Status:       JournalEntryStatusProposed,
	}
}

// JournalEntryRule is a rule a journal entry must pass. Check returns its problems, or none.
type JournalEntryRule interface {
	Check(item *JournalEntry) []string
}

type JournalEntryContactEmailLengthRule struct {
	MaxLength int
}

var _ JournalEntryRule = (*JournalEntryContactEmailLengthRule)(nil)

func (j *JournalEntryContactEmailLengthRule) Check(item *JournalEntry) []string {
	size := len(item.ContactEmail)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalEntryCodePrefixRule struct {
	Prefix string
}

var _ JournalEntryRule = (*JournalEntryCodePrefixRule)(nil)

func (j *JournalEntryCodePrefixRule) Check(item *JournalEntry) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

type JournalEntryRequiredContactEmailRule struct {
	Message string
}

var _ JournalEntryRule = (*JournalEntryRequiredContactEmailRule)(nil)

func (j *JournalEntryRequiredContactEmailRule) Check(item *JournalEntry) []string {
	if strings.TrimSpace(item.ContactEmail) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalEntryMarginRangeRule struct {
	Min float64
	Max float64
}

var _ JournalEntryRule = (*JournalEntryMarginRangeRule)(nil)

func (j *JournalEntryMarginRangeRule) Check(item *JournalEntry) []string {
	value := item.Margin
	if value < j.Min || value > j.Max {
		return []string{fmt.Sprintf("margin %v is outside %v to %v", value, j.Min, j.Max)}
	}
	return []string{}
}

// JournalEntryValidator runs every rule of a journal entry.
type JournalEntryValidator struct {
	Rules []JournalEntryRule
}

func (j *JournalEntryValidator) Validate(item *JournalEntry) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalEntryValidator) RequireValid(item *JournalEntry) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalEntryValidator) ValidateAll(items []*JournalEntry) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalEntryValidator() *JournalEntryValidator {
	return &JournalEntryValidator{
		Rules: []JournalEntryRule{
			&JournalEntryContactEmailLengthRule{MaxLength: 255},
			&JournalEntryCodePrefixRule{Prefix: "REF"},
			&JournalEntryRequiredContactEmailRule{Message: "journal entry needs an entry"},
			&JournalEntryMarginRangeRule{Min: 2.3, Max: 1035.9},
		},
	}
}

// JournalEntryStore keeps journal entries by code.
type JournalEntryStore interface {
	Find(code string) (*JournalEntry, bool)
	Save(item *JournalEntry)
	Remove(code string) bool
	List() []*JournalEntry
}

// MemoryJournalEntryStore keeps records in memory, in the order they were first saved.
type MemoryJournalEntryStore struct {
	Items map[string]*JournalEntry
	Order []string
}

var _ JournalEntryStore = (*MemoryJournalEntryStore)(nil)

func (m *MemoryJournalEntryStore) Find(code string) (*JournalEntry, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalEntryStore) Save(item *JournalEntry) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalEntryStore) Remove(code string) bool {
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

func (m *MemoryJournalEntryStore) List() []*JournalEntry {
	out := []*JournalEntry{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalEntryStore() JournalEntryStore {
	return &MemoryJournalEntryStore{Items: map[string]*JournalEntry{}, Order: []string{}}
}

// CachedJournalEntryStore serves reads from a short-lived cache in front of another store.
type CachedJournalEntryStore struct {
	Inner  JournalEntryStore
	Cache  *cache.TTLCache[*JournalEntry]
	Hits   int
	Misses int
}

var _ JournalEntryStore = (*CachedJournalEntryStore)(nil)

func (c *CachedJournalEntryStore) Find(code string) (*JournalEntry, bool) {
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

func (c *CachedJournalEntryStore) Save(item *JournalEntry) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalEntryStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalEntryStore) List() []*JournalEntry {
	return c.Inner.List()
}

func NewCachedJournalEntryStore(inner JournalEntryStore, ttl int, clockValue clock.Clock) JournalEntryStore {
	return &CachedJournalEntryStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalEntry](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalEntryQuery selects journal entries. Empty fields match all.
type JournalEntryQuery struct {
	Region    string
	MinWeight float64
	Statuses  []string
	Limit     int
}

func (j *JournalEntryQuery) Matches(item *JournalEntry) bool {
	if j.Region != "" && text.Normalize(item.Region) != text.Normalize(j.Region) {
		return false
	}
	if item.Weight < j.MinWeight {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalEntryQuery) Apply(items []*JournalEntry) []*JournalEntry {
	matched := collections.Filter(items, func(candidate *JournalEntry) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalEntries(store JournalEntryStore, query *JournalEntryQuery) []*JournalEntry {
	return query.Apply(store.List())
}

// JournalEntryStep is one step of the journal entry calculation.
type JournalEntryStep interface {
	Describe() string
	Adjust(item *JournalEntry, value float64) float64
}

type RegionJournalEntryAdjuster struct {
	Factors map[string]float64
}

var _ JournalEntryStep = (*RegionJournalEntryAdjuster)(nil)

func (r *RegionJournalEntryAdjuster) Describe() string {
	return "by region"
}

func (r *RegionJournalEntryAdjuster) Adjust(item *JournalEntry, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapJournalEntryAdjuster struct {
	Cap float64
}

var _ JournalEntryStep = (*CapJournalEntryAdjuster)(nil)

func (c *CapJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalEntryAdjuster) Adjust(item *JournalEntry, value float64) float64 {
	return min(value, c.Cap)
}

type PercentJournalEntryAdjuster struct {
	Percent float64
}

var _ JournalEntryStep = (*PercentJournalEntryAdjuster)(nil)

func (p *PercentJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentJournalEntryAdjuster) Adjust(item *JournalEntry, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingJournalEntryAdjuster struct {
	Step float64
}

var _ JournalEntryStep = (*RoundingJournalEntryAdjuster)(nil)

func (r *RoundingJournalEntryAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingJournalEntryAdjuster) Adjust(item *JournalEntry, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// JournalEntryEngine runs the journal entry steps in order and keeps a trace of each.
type JournalEntryEngine struct {
	Steps   []JournalEntryStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalEntryEngine) Run(item *JournalEntry) float64 {
	current := item.NetVolume()
	j.Trace = []string{}
	for _, step := range j.Steps {
		next := step.Adjust(item, current)
		j.Trace = append(j.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, j.Floor, j.Ceiling)
}

func (j *JournalEntryEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalEntryEngine) EvaluateAll(items []*JournalEntry) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Run(item)
	}
	return results
}

func DefaultJournalEntryEngine() *JournalEntryEngine {
	return &JournalEntryEngine{
		Steps: []JournalEntryStep{
			&RegionJournalEntryAdjuster{
				Factors: map[string]float64{"central": 0.75, "north": 1.13, "south": 0.74},
			},
			&CapJournalEntryAdjuster{Cap: 5640.0},
			&PercentJournalEntryAdjuster{Percent: 20.4},
			&RoundingJournalEntryAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   4.3,
		Ceiling: 74906.3,
	}
}

// JournalEntryReport totals of journal entries by region.
type JournalEntryReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (j *JournalEntryReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(j.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return j.Totals[key] })
	return collections.Take(ranked, count)
}

func (j *JournalEntryReport) Render() string {
	tableValue := table.NewTable(j.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(j.Totals)) {
		total := j.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(j.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildJournalEntryReport(title string, items []*JournalEntry, clockValue clock.Clock) *JournalEntryReport {
	groups := collections.GroupBy(items, func(entry *JournalEntry) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *JournalEntry) float64 { return entry.NetVolume() })*100) / 100
		counts[key] = len(members)
	}
	return &JournalEntryReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// JournalEntryWorkflow moves journal entries through their life cycle and keeps a journal of what it did.
type JournalEntryWorkflow struct {
	Store     JournalEntryStore
	Validator *JournalEntryValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalEntryEngine
}

func (j *JournalEntryWorkflow) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalEntryWorkflow) Advance(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal entry %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalEntryStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (j *JournalEntryWorkflow) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal entry %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalEntryStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (j *JournalEntryWorkflow) Quote(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal entry %v not found", code)
	}
	result := j.Engine.Run(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalEntryWorkflow) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalEntryWorkflow(store JournalEntryStore, clockValue clock.Clock) *JournalEntryWorkflow {
	return &JournalEntryWorkflow{
		Store:     store,
		Validator: DefaultJournalEntryValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalEntryEngine(),
	}
}

func MergeJournalEntryLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// NormalizeJournalEntryCode puts a journal entry code in its canonical JE- form.
func NormalizeJournalEntryCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "JE-") {
		return clean
	}
	return fmt.Sprintf("JE-%v", strings.ReplaceAll(clean, " ", "-"))
}

func JournalEntrySpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}

// ClassifyJournalEntry names the band a journal entry score falls in.
func ClassifyJournalEntry(score float64) string {
	if score < 2.6 {
		return "elevated"
	}
	if score < 68.2 {
		return "watch"
	}
	return "low"
}
