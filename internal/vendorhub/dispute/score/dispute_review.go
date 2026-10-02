package score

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

// DisputeReviewStatus where a dispute review is in its life cycle.
type DisputeReviewStatus string

const (
	DisputeReviewStatusRequested DisputeReviewStatus = "requested"
	DisputeReviewStatusGranted   DisputeReviewStatus = "granted"
	DisputeReviewStatusRevoked   DisputeReviewStatus = "revoked"
	DisputeReviewStatusExpired   DisputeReviewStatus = "expired"
)

// DisputeReview is a dispute review. Its code is unique within a tenant.
type DisputeReview struct {
	Code       string
	Name       string
	Timezone   string
	ListPrice  float64
	FloorValue float64
	Source     string
	Retries    int
	Status     DisputeReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeReview) IsTerminal() bool {
	switch d.Status {
	case DisputeReviewStatusExpired:
		return true
	}
	return false
}

func (d *DisputeReview) CanMoveTo(next DisputeReviewStatus) bool {
	switch d.Status {
	case DisputeReviewStatusRequested:
		switch next {
		case DisputeReviewStatusGranted:
			return true
		}
		return false
	case DisputeReviewStatusGranted:
		return next == DisputeReviewStatusRevoked || next == DisputeReviewStatusExpired
	case DisputeReviewStatusRevoked:
		switch next {
		case DisputeReviewStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DisputeReview) MoveTo(next DisputeReviewStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute review %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeReview) Label() string {
	return fmt.Sprintf("%v: %v", d.Code, d.Name)
}

func (d *DisputeReview) EffectiveVolume() float64 {
	return math.Round((d.FloorValue-d.ListPrice)*100) / 100
}

func (d *DisputeReview) Copy() *DisputeReview {
	return &DisputeReview{
		Code:       d.Code,
		Name:       d.Name,
		Timezone:   d.Timezone,
		ListPrice:  d.ListPrice,
		FloorValue: d.FloorValue,
		Source:     d.Source,
		Retries:    d.Retries,
		Status:     d.Status,
	}
}

func (d *DisputeReview) GroupKey() string {
	return text.Normalize(d.Source)
}

// NewDisputeReview starts a dispute review in status requested.
func NewDisputeReview(code string, name string) *DisputeReview {
	return &DisputeReview{
		Code:       code,
		Name:       name,
		Timezone:   "",
		ListPrice:  0.0,
		FloorValue: 0.0,
		Source:     "",
		Retries:    0,
		Status:     DisputeReviewStatusRequested,
	}
}

// DisputeReviewRule is a rule a dispute review must pass. Check returns its problems, or none.
type DisputeReviewRule interface {
	Check(item *DisputeReview) []string
}

type DisputeReviewRequiredNameRule struct {
	Message string
}

var _ DisputeReviewRule = (*DisputeReviewRequiredNameRule)(nil)

func (d *DisputeReviewRequiredNameRule) Check(item *DisputeReview) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeReviewNameLengthRule struct {
	MaxLength int
}

var _ DisputeReviewRule = (*DisputeReviewNameLengthRule)(nil)

func (d *DisputeReviewNameLengthRule) Check(item *DisputeReview) []string {
	size := len(item.Name)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeReviewRequiredSourceRule struct {
	Message string
}

var _ DisputeReviewRule = (*DisputeReviewRequiredSourceRule)(nil)

func (d *DisputeReviewRequiredSourceRule) Check(item *DisputeReview) []string {
	if strings.TrimSpace(item.Source) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DisputeReviewSourceLengthRule struct {
	MaxLength int
}

var _ DisputeReviewRule = (*DisputeReviewSourceLengthRule)(nil)

func (d *DisputeReviewSourceLengthRule) Check(item *DisputeReview) []string {
	size := len(item.Source)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("source is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

// DisputeReviewValidator runs every rule of a dispute review.
type DisputeReviewValidator struct {
	Rules []DisputeReviewRule
}

func (d *DisputeReviewValidator) Validate(item *DisputeReview) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeReviewValidator) RequireValid(item *DisputeReview) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeReviewValidator) ValidateAll(items []*DisputeReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeReviewValidator() *DisputeReviewValidator {
	return &DisputeReviewValidator{
		Rules: []DisputeReviewRule{
			&DisputeReviewRequiredNameRule{Message: "dispute review needs a value"},
			&DisputeReviewNameLengthRule{MaxLength: 120},
			&DisputeReviewRequiredSourceRule{Message: "dispute review needs this field"},
			&DisputeReviewSourceLengthRule{MaxLength: 86400},
		},
	}
}

// DisputeReviewStore keeps dispute reviews by code.
type DisputeReviewStore interface {
	Find(code string) (*DisputeReview, bool)
	Save(item *DisputeReview)
	Remove(code string) bool
	List() []*DisputeReview
}

// MemoryDisputeReviewStore keeps records in memory, in the order they were first saved.
type MemoryDisputeReviewStore struct {
	Items map[string]*DisputeReview
	Order []string
}

var _ DisputeReviewStore = (*MemoryDisputeReviewStore)(nil)

func (m *MemoryDisputeReviewStore) Find(code string) (*DisputeReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeReviewStore) Save(item *DisputeReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeReviewStore) Remove(code string) bool {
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

func (m *MemoryDisputeReviewStore) List() []*DisputeReview {
	out := []*DisputeReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeReviewStore() DisputeReviewStore {
	return &MemoryDisputeReviewStore{Items: map[string]*DisputeReview{}, Order: []string{}}
}

// CachedDisputeReviewStore serves reads from a short-lived cache in front of another store.
type CachedDisputeReviewStore struct {
	Inner  DisputeReviewStore
	Cache  *cache.TTLCache[*DisputeReview]
	Hits   int
	Misses int
}

var _ DisputeReviewStore = (*CachedDisputeReviewStore)(nil)

func (c *CachedDisputeReviewStore) Find(code string) (*DisputeReview, bool) {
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

func (c *CachedDisputeReviewStore) Save(item *DisputeReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeReviewStore) List() []*DisputeReview {
	return c.Inner.List()
}

func NewCachedDisputeReviewStore(inner DisputeReviewStore, ttl int, clockValue clock.Clock) DisputeReviewStore {
	return &CachedDisputeReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeReview](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeReviewQuery selects dispute reviews. Empty fields match all.
type DisputeReviewQuery struct {
	Source        string
	MinFloorValue float64
	Statuses      []string
	Limit         int
}

func (d *DisputeReviewQuery) Matches(item *DisputeReview) bool {
	if d.Source != "" && text.Normalize(item.Source) != text.Normalize(d.Source) {
		return false
	}
	if item.FloorValue < d.MinFloorValue {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeReviewQuery) Apply(items []*DisputeReview) []*DisputeReview {
	matched := collections.Filter(items, func(candidate *DisputeReview) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeReviews(store DisputeReviewStore, query *DisputeReviewQuery) []*DisputeReview {
	return query.Apply(store.List())
}

// DisputeReviewFactor is one step of the dispute review calculation.
type DisputeReviewFactor interface {
	Describe() string
	Adjust(item *DisputeReview, value float64) float64
}

type CapDisputeReviewAdjuster struct {
	Cap float64
}

var _ DisputeReviewFactor = (*CapDisputeReviewAdjuster)(nil)

func (c *CapDisputeReviewAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDisputeReviewAdjuster) Adjust(item *DisputeReview, value float64) float64 {
	return min(value, c.Cap)
}

type PercentDisputeReviewAdjuster struct {
	Percent float64
}

var _ DisputeReviewFactor = (*PercentDisputeReviewAdjuster)(nil)

func (p *PercentDisputeReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDisputeReviewAdjuster) Adjust(item *DisputeReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingDisputeReviewAdjuster struct {
	Step float64
}

var _ DisputeReviewFactor = (*RoundingDisputeReviewAdjuster)(nil)

func (r *RoundingDisputeReviewAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeReviewAdjuster) Adjust(item *DisputeReview, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type DisputeReviewListPriceOffsetAdjuster struct {
	Weight float64
}

var _ DisputeReviewFactor = (*DisputeReviewListPriceOffsetAdjuster)(nil)

func (d *DisputeReviewListPriceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus list price times %v", d.Weight)
}

func (d *DisputeReviewListPriceOffsetAdjuster) Adjust(item *DisputeReview, value float64) float64 {
	return value + item.ListPrice*d.Weight
}

// DisputeReviewEngine runs the dispute review steps in order and keeps a trace of each.
type DisputeReviewEngine struct {
	Steps   []DisputeReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeReviewEngine) Compute(item *DisputeReview) float64 {
	current := item.EffectiveVolume()
	d.Trace = []string{}
	for index := range len(d.Steps) {
		step := d.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			d.Trace = append(d.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < d.Floor {
		return d.Floor
	}
	if current > d.Ceiling {
		return d.Ceiling
	}
	return current
}

func (d *DisputeReviewEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeReviewEngine) EvaluateAll(items []*DisputeReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDisputeReviewEngine() *DisputeReviewEngine {
	return &DisputeReviewEngine{
		Steps: []DisputeReviewFactor{
			&CapDisputeReviewAdjuster{Cap: 1698.0},
			&PercentDisputeReviewAdjuster{Percent: 8.0},
			&RoundingDisputeReviewAdjuster{Step: 0.05},
			&DisputeReviewListPriceOffsetAdjuster{Weight: 1.32},
		},
		Trace:   []string{},
		Floor:   4.2,
		Ceiling: 98203.9,
	}
}

// DisputeReviewReport totals of dispute reviews by source.
type DisputeReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (d *DisputeReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(d.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return d.Totals[key] })
	return collections.Take(ranked, count)
}

func (d *DisputeReviewReport) Render() string {
	tableValue := table.NewTable(d.Title, []string{"source", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(d.Totals)) {
		total := d.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(d.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildDisputeReviewReport(title string, items []*DisputeReview, clockValue clock.Clock) *DisputeReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.EffectiveVolume()
		counts[key] += 1
	}
	return &DisputeReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// DisputeReviewWorkflow moves dispute reviews through their life cycle and keeps a journal of what it did.
type DisputeReviewWorkflow struct {
	Store     DisputeReviewStore
	Validator *DisputeReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DisputeReviewEngine
}

func (d *DisputeReviewWorkflow) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DisputeReviewWorkflow) Open(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute review %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DisputeReviewStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DisputeReviewWorkflow) Retire(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("dispute review %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DisputeReviewStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DisputeReviewWorkflow) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("dispute review %v not found", code)
	}
	result := d.Engine.Compute(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DisputeReviewWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDisputeReviewWorkflow(store DisputeReviewStore, clockValue clock.Clock) *DisputeReviewWorkflow {
	return &DisputeReviewWorkflow{
		Store:     store,
		Validator: DefaultDisputeReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDisputeReviewEngine(),
	}
}

func DisputeReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// NormalizeDisputeReviewCode puts a dispute review code in its canonical DR- form.
func NormalizeDisputeReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "DR-") {
		return clean
	}
	return fmt.Sprintf("DR-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeDisputeReviewLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
