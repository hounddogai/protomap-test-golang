// Package digest holds the outreach digest records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package digest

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OutreachDigestStatus where a outreach digest is in its life cycle.
type OutreachDigestStatus string

const (
	OutreachDigestStatusProposed  OutreachDigestStatus = "proposed"
	OutreachDigestStatusApproved  OutreachDigestStatus = "approved"
	OutreachDigestStatusRejected  OutreachDigestStatus = "rejected"
	OutreachDigestStatusWithdrawn OutreachDigestStatus = "withdrawn"
)

// OutreachDigest is a outreach digest as the outreach team keeps it.
type OutreachDigest struct {
	Code       string
	Title      string
	Attributes map[string]string
	TaxCode    string
	Revision   int
	Attempts   int
	Minimum    float64
	Status     OutreachDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachDigest) IsTerminal() bool {
	switch o.Status {
	case OutreachDigestStatusWithdrawn:
		return true
	}
	return false
}

func (o *OutreachDigest) CanMoveTo(next OutreachDigestStatus) bool {
	switch o.Status {
	case OutreachDigestStatusProposed:
		switch next {
		case OutreachDigestStatusRejected:
			return true
		}
		return false
	case OutreachDigestStatusApproved:
		return next == OutreachDigestStatusRejected
	case OutreachDigestStatusRejected:
		return next == OutreachDigestStatusWithdrawn
	}
	return false
}

func (o *OutreachDigest) MoveTo(next OutreachDigestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach digest %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.Revision += 1
	return nil
}

func (o *OutreachDigest) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Title)
}

func (o *OutreachDigest) Attribute(key string, fallback string) string {
	found, ok := o.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (o *OutreachDigest) AdjustedLoad() float64 {
	return math.Round((float64(o.Attempts)+float64(o.Revision))*100) / 100
}

func (o *OutreachDigest) Copy() *OutreachDigest {
	return &OutreachDigest{
		Code:       o.Code,
		Title:      o.Title,
		Attributes: o.Attributes,
		TaxCode:    o.TaxCode,
		Revision:   o.Revision,
		Attempts:   o.Attempts,
		Minimum:    o.Minimum,
		Status:     o.Status,
	}
}

func (o *OutreachDigest) GroupKey() string {
	return text.Normalize(o.Title)
}

// NewOutreachDigest starts a outreach digest in status proposed.
func NewOutreachDigest(code string, title string) *OutreachDigest {
	return &OutreachDigest{
		Code:       code,
		Title:      title,
		Attributes: map[string]string{},
		TaxCode:    "",
		Revision:   0,
		Attempts:   0,
		Minimum:    0.0,
		Status:     OutreachDigestStatusProposed,
	}
}

// OutreachDigestRule is a rule a outreach digest must pass. Check returns its problems, or none.
type OutreachDigestRule interface {
	Check(item *OutreachDigest) []string
}

type OutreachDigestCodeLengthRule struct {
	MaxLength int
}

var _ OutreachDigestRule = (*OutreachDigestCodeLengthRule)(nil)

func (o *OutreachDigestCodeLengthRule) Check(item *OutreachDigest) []string {
	size := len(item.Code)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachDigestMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ OutreachDigestRule = (*OutreachDigestMinimumRangeRule)(nil)

func (o *OutreachDigestMinimumRangeRule) Check(item *OutreachDigest) []string {
	value := item.Minimum
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, o.Max))
	}
	return problems
}

type OutreachDigestRequiredTitleRule struct {
	Message string
}

var _ OutreachDigestRule = (*OutreachDigestRequiredTitleRule)(nil)

func (o *OutreachDigestRequiredTitleRule) Check(item *OutreachDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachDigestTitleLengthRule struct {
	MaxLength int
}

var _ OutreachDigestRule = (*OutreachDigestTitleLengthRule)(nil)

func (o *OutreachDigestTitleLengthRule) Check(item *OutreachDigest) []string {
	size := len(item.Title)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OutreachDigestCodePrefixRule struct {
	Prefix string
}

var _ OutreachDigestRule = (*OutreachDigestCodePrefixRule)(nil)

func (o *OutreachDigestCodePrefixRule) Check(item *OutreachDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(o.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", o.Prefix)}
	}
	return []string{}
}

type OutreachDigestAttemptsRangeRule struct {
	Min int
	Max int
}

var _ OutreachDigestRule = (*OutreachDigestAttemptsRangeRule)(nil)

func (o *OutreachDigestAttemptsRangeRule) Check(item *OutreachDigest) []string {
	value := item.Attempts
	problems := []string{}
	if value < o.Min {
		problems = append(problems, fmt.Sprintf("attempts %v is below %v", value, o.Min))
	}
	if value > o.Max {
		problems = append(problems, fmt.Sprintf("attempts %v is above %v", value, o.Max))
	}
	return problems
}

// OutreachDigestValidator runs every rule of a outreach digest.
type OutreachDigestValidator struct {
	Rules []OutreachDigestRule
}

func (o *OutreachDigestValidator) Validate(item *OutreachDigest) []string {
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

func (o *OutreachDigestValidator) RequireValid(item *OutreachDigest) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachDigestValidator) ValidateAll(items []*OutreachDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachDigestValidator() *OutreachDigestValidator {
	return &OutreachDigestValidator{
		Rules: []OutreachDigestRule{
			&OutreachDigestCodeLengthRule{MaxLength: 32},
			&OutreachDigestMinimumRangeRule{Min: 7.0, Max: 4827.3},
			&OutreachDigestRequiredTitleRule{Message: "outreach digest needs an entry"},
			&OutreachDigestTitleLengthRule{MaxLength: 64},
			&OutreachDigestCodePrefixRule{Prefix: "X"},
			&OutreachDigestAttemptsRangeRule{Min: 32, Max: 64},
		},
	}
}

// OutreachDigestStore keeps outreach digests by code.
type OutreachDigestStore interface {
	Find(code string) (*OutreachDigest, bool)
	Save(item *OutreachDigest)
	Remove(code string) bool
	List() []*OutreachDigest
}

// MemoryOutreachDigestStore keeps records in memory, in the order they were first saved.
type MemoryOutreachDigestStore struct {
	Items map[string]*OutreachDigest
	Order []string
}

var _ OutreachDigestStore = (*MemoryOutreachDigestStore)(nil)

func (m *MemoryOutreachDigestStore) Find(code string) (*OutreachDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachDigestStore) Save(item *OutreachDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachDigestStore) Remove(code string) bool {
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

func (m *MemoryOutreachDigestStore) List() []*OutreachDigest {
	out := []*OutreachDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachDigestStore() OutreachDigestStore {
	return &MemoryOutreachDigestStore{Items: map[string]*OutreachDigest{}, Order: []string{}}
}

// CachedOutreachDigestStore serves reads from a short-lived cache in front of another store.
type CachedOutreachDigestStore struct {
	Inner  OutreachDigestStore
	Cache  *cache.TTLCache[*OutreachDigest]
	Hits   int
	Misses int
}

var _ OutreachDigestStore = (*CachedOutreachDigestStore)(nil)

func (c *CachedOutreachDigestStore) Find(code string) (*OutreachDigest, bool) {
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

func (c *CachedOutreachDigestStore) Save(item *OutreachDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachDigestStore) List() []*OutreachDigest {
	return c.Inner.List()
}

func NewCachedOutreachDigestStore(inner OutreachDigestStore, ttl int, clockValue clock.Clock) OutreachDigestStore {
	return &CachedOutreachDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachDigest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachDigestQuery selects outreach digests. Empty fields match all.
type OutreachDigestQuery struct {
	Title       string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (o *OutreachDigestQuery) Matches(item *OutreachDigest) bool {
	if o.Title != "" && text.Normalize(item.Title) != text.Normalize(o.Title) {
		return false
	}
	if item.Attempts < o.MinAttempts {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachDigestQuery) Apply(items []*OutreachDigest) []*OutreachDigest {
	matched := collections.Filter(items, func(candidate *OutreachDigest) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachDigests(store OutreachDigestStore, query *OutreachDigestQuery) []*OutreachDigest {
	return query.Apply(store.List())
}

// OutreachDigestAdjuster is one step of the outreach digest calculation.
type OutreachDigestAdjuster interface {
	Describe() string
	Adjust(item *OutreachDigest, value float64) float64
}

type OutreachDigestAttemptsOffsetAdjuster struct {
	Weight float64
}

var _ OutreachDigestAdjuster = (*OutreachDigestAttemptsOffsetAdjuster)(nil)

func (o *OutreachDigestAttemptsOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus attempts times %v", o.Weight)
}

func (o *OutreachDigestAttemptsOffsetAdjuster) Adjust(item *OutreachDigest, value float64) float64 {
	return value + float64(item.Attempts)*o.Weight
}

type FlaggedOutreachDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ OutreachDigestAdjuster = (*FlaggedOutreachDigestAdjuster)(nil)

func (f *FlaggedOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedOutreachDigestAdjuster) Adjust(item *OutreachDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredOutreachDigestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachDigestAdjuster = (*TieredOutreachDigestAdjuster)(nil)

func (toda *TieredOutreachDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(toda.Bounds))
}

func (toda *TieredOutreachDigestAdjuster) Adjust(item *OutreachDigest, value float64) float64 {
	for index := range len(toda.Bounds) {
		if value <= toda.Bounds[index] && index < len(toda.Rates) {
			return value * toda.Rates[index]
		}
	}
	return value
}

// OutreachDigestEngine runs the outreach digest steps in order and keeps a trace of each.
type OutreachDigestEngine struct {
	Steps   []OutreachDigestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachDigestEngine) Evaluate(item *OutreachDigest) float64 {
	current := item.AdjustedLoad()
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

func (o *OutreachDigestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachDigestEngine) EvaluateAll(items []*OutreachDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOutreachDigestEngine(flagsValue *flags.Registry) *OutreachDigestEngine {
	return &OutreachDigestEngine{
		Steps: []OutreachDigestAdjuster{
			&OutreachDigestAttemptsOffsetAdjuster{Weight: 1.71},
			&FlaggedOutreachDigestAdjuster{Flags: flagsValue, Flag: "outreach-digest-batched", Percent: 6.4},
			&TieredOutreachDigestAdjuster{
				Bounds: []float64{26.0, 4874.0, 5639.0, 8335.0},
				Rates:  []float64{0.89, 1.2, 0.88, 0.9},
			},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 25271.0,
	}
}

// OutreachDigestReport totals of outreach digests by title.
type OutreachDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachDigestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"title", "count", "total", "share"})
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

func BuildOutreachDigestReport(title string, items []*OutreachDigest, clockValue clock.Clock) *OutreachDigestReport {
	groups := collections.GroupBy(items, func(entry *OutreachDigest) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *OutreachDigest) float64 { return entry.AdjustedLoad() })*100) / 100
		counts[key] = len(members)
	}
	return &OutreachDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OutreachDigestService moves outreach digests through their life cycle and keeps a journal of what it did.
type OutreachDigestService struct {
	Store     OutreachDigestStore
	Validator *OutreachDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachDigestEngine
}

func (o *OutreachDigestService) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachDigestService) Open(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach digest %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachDigestStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OutreachDigestService) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach digest %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachDigestStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OutreachDigestService) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach digest %v not found", code)
	}
	result := o.Engine.Evaluate(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachDigestService) Sweep(cutoff int) int {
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

func NewOutreachDigestService(store OutreachDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *OutreachDigestService {
	return &OutreachDigestService{
		Store:     store,
		Validator: DefaultOutreachDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachDigestEngine(flagsValue),
	}
}

func OutreachDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 86400
}

func OutreachDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.68
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func OutreachDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ProbeOutreachDigest runs the default retry policy against a probe that succeeds late.
func ProbeOutreachDigest() int {
	policy := retry.DefaultPolicy("outreach-digest")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
