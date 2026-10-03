package quota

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachThresholdStatus where a outreach threshold is in its life cycle.
type OutreachThresholdStatus string

const (
	OutreachThresholdStatusNew     OutreachThresholdStatus = "new"
	OutreachThresholdStatusQueued  OutreachThresholdStatus = "queued"
	OutreachThresholdStatusRunning OutreachThresholdStatus = "running"
	OutreachThresholdStatusDone    OutreachThresholdStatus = "done"
	OutreachThresholdStatusFailed  OutreachThresholdStatus = "failed"
)

// OutreachThreshold is a outreach threshold as the outreach team keeps it.
type OutreachThreshold struct {
	Code     string
	Title    string
	Aisle    string
	Discount float64
	Quantity int
	Unit     string
	Status   OutreachThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachThreshold) IsTerminal() bool {
	switch o.Status {
	case OutreachThresholdStatusFailed:
		return true
	}
	return false
}

func (o *OutreachThreshold) CanMoveTo(next OutreachThresholdStatus) bool {
	switch o.Status {
	case OutreachThresholdStatusNew:
		return next == OutreachThresholdStatusQueued || next == OutreachThresholdStatusFailed
	case OutreachThresholdStatusQueued:
		return next == OutreachThresholdStatusFailed
	case OutreachThresholdStatusRunning:
		switch next {
		case OutreachThresholdStatusDone, OutreachThresholdStatusFailed:
			return true
		}
		return false
	case OutreachThresholdStatusDone:
		return next == OutreachThresholdStatusFailed
	}
	return false
}

func (o *OutreachThreshold) MoveTo(next OutreachThresholdStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach threshold %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachThreshold) Label() string {
	return fmt.Sprintf("%v: %v", o.Code, o.Title)
}

func (o *OutreachThreshold) EffectiveLoad() float64 {
	return math.Round((float64(o.Quantity)-o.Discount)*100) / 100
}

func (o *OutreachThreshold) Copy() *OutreachThreshold {
	return &OutreachThreshold{
		Code:     o.Code,
		Title:    o.Title,
		Aisle:    o.Aisle,
		Discount: o.Discount,
		Quantity: o.Quantity,
		Unit:     o.Unit,
		Status:   o.Status,
	}
}

func (o *OutreachThreshold) GroupKey() string {
	return text.Normalize(o.Unit)
}

// NewOutreachThreshold starts a outreach threshold in status new.
func NewOutreachThreshold(code string, title string) *OutreachThreshold {
	return &OutreachThreshold{
		Code:     code,
		Title:    title,
		Aisle:    "",
		Discount: 0.0,
		Quantity: 0,
		Unit:     "",
		Status:   OutreachThresholdStatusNew,
	}
}

// OutreachThresholdRule is a rule a outreach threshold must pass. Check returns its problems, or none.
type OutreachThresholdRule interface {
	Check(item *OutreachThreshold) []string
}

type OutreachThresholdAisleLengthRule struct {
	MaxLength int
}

var _ OutreachThresholdRule = (*OutreachThresholdAisleLengthRule)(nil)

func (o *OutreachThresholdAisleLengthRule) Check(item *OutreachThreshold) []string {
	size := len(item.Aisle)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("aisle is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachThresholdUnitLengthRule struct {
	MaxLength int
}

var _ OutreachThresholdRule = (*OutreachThresholdUnitLengthRule)(nil)

func (o *OutreachThresholdUnitLengthRule) Check(item *OutreachThreshold) []string {
	size := len(item.Unit)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachThresholdRequiredCodeRule struct {
	Message string
}

var _ OutreachThresholdRule = (*OutreachThresholdRequiredCodeRule)(nil)

func (o *OutreachThresholdRequiredCodeRule) Check(item *OutreachThreshold) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachThresholdRequiredAisleRule struct {
	Message string
}

var _ OutreachThresholdRule = (*OutreachThresholdRequiredAisleRule)(nil)

func (o *OutreachThresholdRequiredAisleRule) Check(item *OutreachThreshold) []string {
	if strings.TrimSpace(item.Aisle) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachThresholdCodeLengthRule struct {
	MaxLength int
}

var _ OutreachThresholdRule = (*OutreachThresholdCodeLengthRule)(nil)

func (o *OutreachThresholdCodeLengthRule) Check(item *OutreachThreshold) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachThresholdRequiredTitleRule struct {
	Message string
}

var _ OutreachThresholdRule = (*OutreachThresholdRequiredTitleRule)(nil)

func (o *OutreachThresholdRequiredTitleRule) Check(item *OutreachThreshold) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OutreachThresholdValidator runs every rule of a outreach threshold.
type OutreachThresholdValidator struct {
	Rules []OutreachThresholdRule
}

func (o *OutreachThresholdValidator) Validate(item *OutreachThreshold) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachThresholdValidator) RequireValid(item *OutreachThreshold) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachThresholdValidator) ValidateAll(items []*OutreachThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachThresholdValidator() *OutreachThresholdValidator {
	return &OutreachThresholdValidator{
		Rules: []OutreachThresholdRule{
			&OutreachThresholdAisleLengthRule{MaxLength: 86400},
			&OutreachThresholdUnitLengthRule{MaxLength: 16},
			&OutreachThresholdRequiredCodeRule{Message: "outreach threshold needs this field"},
			&OutreachThresholdRequiredAisleRule{Message: "outreach threshold needs this field"},
			&OutreachThresholdCodeLengthRule{MaxLength: 80},
			&OutreachThresholdRequiredTitleRule{Message: "outreach threshold needs a value"},
		},
	}
}

// OutreachThresholdStore keeps outreach thresholds by code.
type OutreachThresholdStore interface {
	Find(code string) (*OutreachThreshold, bool)
	Save(item *OutreachThreshold)
	Remove(code string) bool
	List() []*OutreachThreshold
}

// MemoryOutreachThresholdStore keeps records in memory, in the order they were first saved.
type MemoryOutreachThresholdStore struct {
	Items map[string]*OutreachThreshold
	Order []string
}

var _ OutreachThresholdStore = (*MemoryOutreachThresholdStore)(nil)

func (m *MemoryOutreachThresholdStore) Find(code string) (*OutreachThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachThresholdStore) Save(item *OutreachThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachThresholdStore) Remove(code string) bool {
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

func (m *MemoryOutreachThresholdStore) List() []*OutreachThreshold {
	out := []*OutreachThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachThresholdStore() OutreachThresholdStore {
	return &MemoryOutreachThresholdStore{Items: map[string]*OutreachThreshold{}, Order: []string{}}
}

// CachedOutreachThresholdStore serves reads from a short-lived cache in front of another store.
type CachedOutreachThresholdStore struct {
	Inner  OutreachThresholdStore
	Cache  *cache.TTLCache[*OutreachThreshold]
	Hits   int
	Misses int
}

var _ OutreachThresholdStore = (*CachedOutreachThresholdStore)(nil)

func (c *CachedOutreachThresholdStore) Find(code string) (*OutreachThreshold, bool) {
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

func (c *CachedOutreachThresholdStore) Save(item *OutreachThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachThresholdStore) List() []*OutreachThreshold {
	return c.Inner.List()
}

func NewCachedOutreachThresholdStore(inner OutreachThresholdStore, ttl int, clockValue clock.Clock) OutreachThresholdStore {
	return &CachedOutreachThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachThreshold](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachThresholdQuery selects outreach thresholds. Empty fields match all.
type OutreachThresholdQuery struct {
	Unit        string
	MinQuantity int
	Statuses    []string
	Limit       int
}

func (o *OutreachThresholdQuery) Matches(item *OutreachThreshold) bool {
	if o.Unit != "" && text.Normalize(item.Unit) != text.Normalize(o.Unit) {
		return false
	}
	if item.Quantity < o.MinQuantity {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachThresholdQuery) Apply(items []*OutreachThreshold) []*OutreachThreshold {
	matched := collections.Filter(items, func(candidate *OutreachThreshold) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachThresholds(store OutreachThresholdStore, query *OutreachThresholdQuery) []*OutreachThreshold {
	return query.Apply(store.List())
}

// OutreachThresholdFactor is one step of the outreach threshold calculation.
type OutreachThresholdFactor interface {
	Describe() string
	Adjust(item *OutreachThreshold, value float64) float64
}

type FlaggedOutreachThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachThresholdFactor = (*FlaggedOutreachThresholdAdjuster)(nil)

func (f *FlaggedOutreachThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachThresholdAdjuster) Adjust(item *OutreachThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type UnitOutreachThresholdAdjuster struct {
	Factors map[string]float64
}

var _ OutreachThresholdFactor = (*UnitOutreachThresholdAdjuster)(nil)

func (u *UnitOutreachThresholdAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitOutreachThresholdAdjuster) Adjust(item *OutreachThreshold, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapOutreachThresholdAdjuster struct {
	Cap float64
}

var _ OutreachThresholdFactor = (*CapOutreachThresholdAdjuster)(nil)

func (c *CapOutreachThresholdAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOutreachThresholdAdjuster) Adjust(item *OutreachThreshold, value float64) float64 {
	return min(value, c.Cap)
}

// OutreachThresholdEngine runs the outreach threshold steps in order and keeps a trace of each.
type OutreachThresholdEngine struct {
	Steps   []OutreachThresholdFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachThresholdEngine) Price(item *OutreachThreshold) float64 {
	current := item.EffectiveLoad()
	o.Trace = []string{}
	for index := range len(o.Steps) {
		step := o.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			o.Trace = append(o.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < o.Floor {
		return o.Floor
	}
	if current > o.Ceiling {
		return o.Ceiling
	}
	return current
}

func (o *OutreachThresholdEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachThresholdEngine) EvaluateAll(items []*OutreachThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Price(item)
	}
	return results
}

func DefaultOutreachThresholdEngine(flagsValue *flags.Registry) *OutreachThresholdEngine {
	return &OutreachThresholdEngine{
		Steps: []OutreachThresholdFactor{
			&FlaggedOutreachThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "outreach-threshold-regional",
				Percent: -7.9,
			},
			&UnitOutreachThresholdAdjuster{Factors: map[string]float64{"west": 0.99}},
			&CapOutreachThresholdAdjuster{Cap: 27781.0},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 18326.1,
	}
}

// OutreachThresholdReport totals of outreach thresholds by unit.
type OutreachThresholdReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachThresholdReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachThresholdReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"unit", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(o.Totals)) {
		total := o.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(o.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildOutreachThresholdReport(title string, items []*OutreachThreshold, clockValue clock.Clock) *OutreachThresholdReport {
	groups := collections.GroupBy(items, func(entry *OutreachThreshold) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachThreshold) float64 { return entry.EffectiveLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachThresholdReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// OutreachThresholdDesk moves outreach thresholds through their life cycle and keeps a journal of what it
// did.
type OutreachThresholdDesk struct {
	Store     OutreachThresholdStore
	Validator *OutreachThresholdValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachThresholdEngine
}

func (o *OutreachThresholdDesk) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachThresholdDesk) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach threshold %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachThresholdStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (o *OutreachThresholdDesk) Complete(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach threshold %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachThresholdStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (o *OutreachThresholdDesk) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach threshold %v not found", code)
	}
	result := o.Engine.Price(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachThresholdDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachThresholdDesk(store OutreachThresholdStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachThresholdDesk {
	return &OutreachThresholdDesk{
		Store:     store,
		Validator: DefaultOutreachThresholdValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachThresholdEngine(flagsValue),
	}
}

func OutreachThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ClassifyOutreachThreshold names the band a outreach threshold score falls in.
func ClassifyOutreachThreshold(score float64) string {
	if score < 11.2 {
		return "medium"
	}
	if score < 33.1 {
		return "high"
	}
	if score < 81.2 {
		return "watch"
	}
	return "low"
}

func OutreachThresholdSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeOutreachThresholdCode puts a outreach threshold code in its canonical OT- form.
func NormalizeOutreachThresholdCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OT-") {
		return clean
	}
	return fmt.Sprintf("OT-%v", strings.ReplaceAll(clean, " ", "-"))
}
