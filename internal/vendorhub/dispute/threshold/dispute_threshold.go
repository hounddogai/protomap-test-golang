// Package threshold holds the dispute threshold records of vendorhub's dispute work, and the rules, stores,
// and calculations around them.
package threshold

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DisputeThresholdStatus where a dispute threshold is in its life cycle.
type DisputeThresholdStatus string

const (
	DisputeThresholdStatusRequested DisputeThresholdStatus = "requested"
	DisputeThresholdStatusGranted   DisputeThresholdStatus = "granted"
	DisputeThresholdStatusRevoked   DisputeThresholdStatus = "revoked"
	DisputeThresholdStatusExpired   DisputeThresholdStatus = "expired"
)

// DisputeThreshold is a dispute threshold as the dispute team keeps it.
type DisputeThreshold struct {
	Code         string
	Label        string
	Approved     bool
	Archived     bool
	LeadTimeDays int
	Phone        string
	Segment      string
	Region       string
	Checksum     string
	Reviewer     string
	Status       DisputeThresholdStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DisputeThreshold) IsTerminal() bool {
	switch d.Status {
	case DisputeThresholdStatusExpired:
		return true
	}
	return false
}

func (d *DisputeThreshold) CanMoveTo(next DisputeThresholdStatus) bool {
	switch d.Status {
	case DisputeThresholdStatusRequested:
		return next == DisputeThresholdStatusGranted || next == DisputeThresholdStatusExpired
	case DisputeThresholdStatusGranted:
		switch next {
		case DisputeThresholdStatusRevoked, DisputeThresholdStatusExpired:
			return true
		}
		return false
	case DisputeThresholdStatusRevoked:
		return next == DisputeThresholdStatusExpired
	}
	return false
}

func (d *DisputeThreshold) MoveTo(next DisputeThresholdStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("dispute threshold %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DisputeThreshold) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Label)
}

func (d *DisputeThreshold) MeasuredValue() float64 {
	return float64(d.LeadTimeDays)
}

func (d *DisputeThreshold) Copy() *DisputeThreshold {
	return &DisputeThreshold{
		Code:         d.Code,
		Label:        d.Label,
		Approved:     d.Approved,
		Archived:     d.Archived,
		LeadTimeDays: d.LeadTimeDays,
		Phone:        d.Phone,
		Segment:      d.Segment,
		Region:       d.Region,
		Checksum:     d.Checksum,
		Reviewer:     d.Reviewer,
		Status:       d.Status,
	}
}

func (d *DisputeThreshold) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDisputeThreshold starts a dispute threshold in status requested.
func NewDisputeThreshold(code string, label string) *DisputeThreshold {
	return &DisputeThreshold{
		Code:         code,
		Label:        label,
		Approved:     false,
		Archived:     false,
		LeadTimeDays: 0,
		Phone:        "",
		Segment:      "",
		Region:       "",
		Checksum:     "",
		Reviewer:     "",
		Status:       DisputeThresholdStatusRequested,
	}
}

// DisputeThresholdRule is a rule a dispute threshold must pass. Check returns its problems, or none.
type DisputeThresholdRule interface {
	Check(item *DisputeThreshold) []string
}

type DisputeThresholdAllowedRegionRule struct {
	Allowed []string
}

var _ DisputeThresholdRule = (*DisputeThresholdAllowedRegionRule)(nil)

func (d *DisputeThresholdAllowedRegionRule) Check(item *DisputeThreshold) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Region)) {
		return []string{fmt.Sprintf("region %v is stale", item.Region)}
	}
	return []string{}
}

type DisputeThresholdApprovedGuardRule struct {
	Limit int
}

var _ DisputeThresholdRule = (*DisputeThresholdApprovedGuardRule)(nil)

func (d *DisputeThresholdApprovedGuardRule) Check(item *DisputeThreshold) []string {
	if item.Approved && item.LeadTimeDays > d.Limit {
		return []string{fmt.Sprintf("lead time days %v exceeds %v while approved", item.LeadTimeDays, d.Limit)}
	}
	return []string{}
}

type DisputeThresholdSegmentLengthRule struct {
	MaxLength int
}

var _ DisputeThresholdRule = (*DisputeThresholdSegmentLengthRule)(nil)

func (d *DisputeThresholdSegmentLengthRule) Check(item *DisputeThreshold) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DisputeThresholdRequiredPhoneRule struct {
	Message string
}

var _ DisputeThresholdRule = (*DisputeThresholdRequiredPhoneRule)(nil)

func (d *DisputeThresholdRequiredPhoneRule) Check(item *DisputeThreshold) []string {
	if strings.TrimSpace(item.Phone) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DisputeThresholdValidator runs every rule of a dispute threshold.
type DisputeThresholdValidator struct {
	Rules []DisputeThresholdRule
}

func (d *DisputeThresholdValidator) Validate(item *DisputeThreshold) []string {
	problems := []string{}
	for _, rule := range d.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (d *DisputeThresholdValidator) RequireValid(item *DisputeThreshold) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DisputeThresholdValidator) ValidateAll(items []*DisputeThreshold) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDisputeThresholdValidator() *DisputeThresholdValidator {
	return &DisputeThresholdValidator{
		Rules: []DisputeThresholdRule{
			&DisputeThresholdAllowedRegionRule{Allowed: []string{"scheduled", "capped"}},
			&DisputeThresholdApprovedGuardRule{Limit: 64},
			&DisputeThresholdSegmentLengthRule{MaxLength: 64},
			&DisputeThresholdRequiredPhoneRule{Message: "dispute threshold needs this field"},
		},
	}
}

// DisputeThresholdStore keeps dispute thresholds by code.
type DisputeThresholdStore interface {
	Find(code string) (*DisputeThreshold, bool)
	Save(item *DisputeThreshold)
	Remove(code string) bool
	List() []*DisputeThreshold
}

// MemoryDisputeThresholdStore keeps records in memory, in the order they were first saved.
type MemoryDisputeThresholdStore struct {
	Items map[string]*DisputeThreshold
	Order []string
}

var _ DisputeThresholdStore = (*MemoryDisputeThresholdStore)(nil)

func (m *MemoryDisputeThresholdStore) Find(code string) (*DisputeThreshold, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDisputeThresholdStore) Save(item *DisputeThreshold) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDisputeThresholdStore) Remove(code string) bool {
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

func (m *MemoryDisputeThresholdStore) List() []*DisputeThreshold {
	out := []*DisputeThreshold{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDisputeThresholdStore() DisputeThresholdStore {
	return &MemoryDisputeThresholdStore{Items: map[string]*DisputeThreshold{}, Order: []string{}}
}

// CachedDisputeThresholdStore serves reads from a short-lived cache in front of another store.
type CachedDisputeThresholdStore struct {
	Inner  DisputeThresholdStore
	Cache  *cache.TTLCache[*DisputeThreshold]
	Hits   int
	Misses int
}

var _ DisputeThresholdStore = (*CachedDisputeThresholdStore)(nil)

func (c *CachedDisputeThresholdStore) Find(code string) (*DisputeThreshold, bool) {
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

func (c *CachedDisputeThresholdStore) Save(item *DisputeThreshold) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDisputeThresholdStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDisputeThresholdStore) List() []*DisputeThreshold {
	return c.Inner.List()
}

func NewCachedDisputeThresholdStore(inner DisputeThresholdStore, ttl int, clockValue clock.Clock) DisputeThresholdStore {
	return &CachedDisputeThresholdStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DisputeThreshold](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DisputeThresholdQuery selects dispute thresholds. Empty fields match all.
type DisputeThresholdQuery struct {
	Segment         string
	MinLeadTimeDays int
	Statuses        []string
	Limit           int
}

func (d *DisputeThresholdQuery) Matches(item *DisputeThreshold) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.LeadTimeDays < d.MinLeadTimeDays {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DisputeThresholdQuery) Apply(items []*DisputeThreshold) []*DisputeThreshold {
	matched := collections.Filter(items, func(candidate *DisputeThreshold) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDisputeThresholds(store DisputeThresholdStore, query *DisputeThresholdQuery) []*DisputeThreshold {
	return query.Apply(store.List())
}

// DisputeThresholdStep is one step of the dispute threshold calculation.
type DisputeThresholdStep interface {
	Describe() string
	Adjust(item *DisputeThreshold, value float64) float64
}

type TieredDisputeThresholdAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DisputeThresholdStep = (*TieredDisputeThresholdAdjuster)(nil)

func (tdta *TieredDisputeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdta.Bounds))
}

func (tdta *TieredDisputeThresholdAdjuster) Adjust(item *DisputeThreshold, value float64) float64 {
	for index := range len(tdta.Bounds) {
		if value <= tdta.Bounds[index] && index < len(tdta.Rates) {
			return value * tdta.Rates[index]
		}
	}
	return value
}

type RoundingDisputeThresholdAdjuster struct {
	Step float64
}

var _ DisputeThresholdStep = (*RoundingDisputeThresholdAdjuster)(nil)

func (r *RoundingDisputeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDisputeThresholdAdjuster) Adjust(item *DisputeThreshold, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedDisputeThresholdAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ DisputeThresholdStep = (*FlaggedDisputeThresholdAdjuster)(nil)

func (f *FlaggedDisputeThresholdAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedDisputeThresholdAdjuster) Adjust(item *DisputeThreshold, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type SegmentDisputeThresholdAdjuster struct {
	Factors map[string]float64
}

var _ DisputeThresholdStep = (*SegmentDisputeThresholdAdjuster)(nil)

func (s *SegmentDisputeThresholdAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDisputeThresholdAdjuster) Adjust(item *DisputeThreshold, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// DisputeThresholdEngine runs the dispute threshold steps in order and keeps a trace of each.
type DisputeThresholdEngine struct {
	Steps   []DisputeThresholdStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DisputeThresholdEngine) Evaluate(item *DisputeThreshold) float64 {
	current := item.MeasuredValue()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DisputeThresholdEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DisputeThresholdEngine) EvaluateAll(items []*DisputeThreshold) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDisputeThresholdEngine(flagsValue *flags.Registry) *DisputeThresholdEngine {
	return &DisputeThresholdEngine{
		Steps: []DisputeThresholdStep{
			&TieredDisputeThresholdAdjuster{
				Bounds: []float64{154.0, 776.0, 5743.0},
				Rates:  []float64{1.01, 1.11, 1.12},
			},
			&RoundingDisputeThresholdAdjuster{Step: 0.25},
			&FlaggedDisputeThresholdAdjuster{
				Flags:   flagsValue,
				Flag:    "dispute-threshold-weighted",
				Percent: -7.1,
			},
			&SegmentDisputeThresholdAdjuster{Factors: map[string]float64{"online": 0.8, "central": 1.33}},
		},
		Trace:   []string{},
		Floor:   1.1,
		Ceiling: 86140.6,
	}
}

// DisputeThresholdView how screens and exports show a dispute threshold.
type DisputeThresholdView struct {
	Code             string
	Label            string
	Approved         string
	Archived         string
	LeadTimeDaysText string
	Phone            string
	Segment          string
	RegionText       string
	ChecksumText     string
	Reviewer         string
	StatusLabel      string
}

func ToDisputeThresholdView(item *DisputeThreshold) *DisputeThresholdView {
	return &DisputeThresholdView{
		Code:             item.Code,
		Label:            item.Label,
		Approved:         fmt.Sprintf("%v", item.Approved),
		Archived:         fmt.Sprintf("%v", item.Archived),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		Phone:            text.Truncate(item.Phone, 120),
		Segment:          text.Truncate(item.Segment, 120),
		RegionText:       text.Truncate(item.Region, 120),
		ChecksumText:     item.Checksum,
		Reviewer:         item.Reviewer,
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToDisputeThresholdViews(items []*DisputeThreshold) []*DisputeThresholdView {
	views := []*DisputeThresholdView{}
	for _, item := range items {
		views = append(views, ToDisputeThresholdView(item))
	}
	return views
}

func SumDisputeThresholdView(view *DisputeThresholdView) (float64, error) {
	parsedLeadTimeDays, err := strconv.Atoi(view.LeadTimeDaysText)
	if err != nil {
		return 0, fmt.Errorf("parse lead time days: %w", err)
	}
	return float64(parsedLeadTimeDays), nil
}

// ClassifyDisputeThreshold names the band a dispute threshold score falls in.
func ClassifyDisputeThreshold(score float64) string {
	if score < 23.8 {
		return "critical"
	}
	if score < 27.2 {
		return "high"
	}
	if score < 58.8 {
		return "elevated"
	}
	return "low"
}

func DisputeThresholdBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

func DisputeThresholdWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 2.73
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeDisputeThresholdLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
