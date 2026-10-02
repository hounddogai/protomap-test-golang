package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingSegmentStatus where a delisting segment is in its life cycle.
type DelistingSegmentStatus string

const (
	DelistingSegmentStatusRequested DelistingSegmentStatus = "requested"
	DelistingSegmentStatusGranted   DelistingSegmentStatus = "granted"
	DelistingSegmentStatusRevoked   DelistingSegmentStatus = "revoked"
	DelistingSegmentStatusExpired   DelistingSegmentStatus = "expired"
)

// DelistingSegment is a delisting segment as the delisting team keeps it.
type DelistingSegment struct {
	Code        string
	Label       string
	Ratio       float64
	CreatedAt   int
	Visible     bool
	Description string
	Segment     string
	Phone       string
	SKU         string
	Status      DelistingSegmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingSegment) IsTerminal() bool {
	switch d.Status {
	case DelistingSegmentStatusExpired:
		return true
	}
	return false
}

func (d *DelistingSegment) CanMoveTo(next DelistingSegmentStatus) bool {
	switch d.Status {
	case DelistingSegmentStatusRequested:
		return next == DelistingSegmentStatusGranted || next == DelistingSegmentStatusRevoked
	case DelistingSegmentStatusGranted:
		return next == DelistingSegmentStatusRevoked || next == DelistingSegmentStatusExpired
	case DelistingSegmentStatusRevoked:
		switch next {
		case DelistingSegmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (d *DelistingSegment) MoveTo(next DelistingSegmentStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting segment %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	d.CreatedAt = int(time.Now().Unix())
	return nil
}

func (d *DelistingSegment) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "delisting segment", d.Code)
}

func (d *DelistingSegment) WeightedExposure() float64 {
	return math.Round((float64(d.CreatedAt)-d.Ratio)*100) / 100
}

func (d *DelistingSegment) Copy() *DelistingSegment {
	return &DelistingSegment{
		Code:        d.Code,
		Label:       d.Label,
		Ratio:       d.Ratio,
		CreatedAt:   d.CreatedAt,
		Visible:     d.Visible,
		Description: d.Description,
		Segment:     d.Segment,
		Phone:       d.Phone,
		SKU:         d.SKU,
		Status:      d.Status,
	}
}

func (d *DelistingSegment) GroupKey() string {
	return text.Normalize(d.Segment)
}

// NewDelistingSegment starts a delisting segment in status requested.
func NewDelistingSegment(code string, label string) *DelistingSegment {
	return &DelistingSegment{
		Code:        code,
		Label:       label,
		Ratio:       0.0,
		CreatedAt:   0,
		Visible:     false,
		Description: "",
		Segment:     "",
		Phone:       "",
		SKU:         "",
		Status:      DelistingSegmentStatusRequested,
	}
}

// DelistingSegmentRule is a rule a delisting segment must pass. Check returns its problems, or none.
type DelistingSegmentRule interface {
	Check(item *DelistingSegment) []string
}

type DelistingSegmentSegmentLengthRule struct {
	MaxLength int
}

var _ DelistingSegmentRule = (*DelistingSegmentSegmentLengthRule)(nil)

func (d *DelistingSegmentSegmentLengthRule) Check(item *DelistingSegment) []string {
	size := len(item.Segment)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingSegmentRequiredCodeRule struct {
	Message string
}

var _ DelistingSegmentRule = (*DelistingSegmentRequiredCodeRule)(nil)

func (d *DelistingSegmentRequiredCodeRule) Check(item *DelistingSegment) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingSegmentVisibleGuardRule struct {
	Limit float64
}

var _ DelistingSegmentRule = (*DelistingSegmentVisibleGuardRule)(nil)

func (d *DelistingSegmentVisibleGuardRule) Check(item *DelistingSegment) []string {
	if item.Visible && item.Ratio > d.Limit {
		return []string{fmt.Sprintf("ratio %v exceeds %v while visible", item.Ratio, d.Limit)}
	}
	return []string{}
}

type DelistingSegmentRequiredSegmentRule struct {
	Message string
}

var _ DelistingSegmentRule = (*DelistingSegmentRequiredSegmentRule)(nil)

func (d *DelistingSegmentRequiredSegmentRule) Check(item *DelistingSegment) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{d.Message}
	}
	return []string{}
}

// DelistingSegmentValidator runs every rule of a delisting segment.
type DelistingSegmentValidator struct {
	Rules []DelistingSegmentRule
}

func (d *DelistingSegmentValidator) Validate(item *DelistingSegment) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingSegmentValidator) RequireValid(item *DelistingSegment) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingSegmentValidator) ValidateAll(items []*DelistingSegment) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingSegmentValidator() *DelistingSegmentValidator {
	return &DelistingSegmentValidator{
		Rules: []DelistingSegmentRule{
			&DelistingSegmentSegmentLengthRule{MaxLength: 86400},
			&DelistingSegmentRequiredCodeRule{Message: "delisting segment needs a value"},
			&DelistingSegmentVisibleGuardRule{Limit: 4.7},
			&DelistingSegmentRequiredSegmentRule{Message: "delisting segment needs a value"},
		},
	}
}

// DelistingSegmentStore keeps delisting segments by code.
type DelistingSegmentStore interface {
	Find(code string) (*DelistingSegment, bool)
	Save(item *DelistingSegment)
	Remove(code string) bool
	List() []*DelistingSegment
}

// MemoryDelistingSegmentStore keeps records in memory, in the order they were first saved.
type MemoryDelistingSegmentStore struct {
	Items map[string]*DelistingSegment
	Order []string
}

var _ DelistingSegmentStore = (*MemoryDelistingSegmentStore)(nil)

func (m *MemoryDelistingSegmentStore) Find(code string) (*DelistingSegment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingSegmentStore) Save(item *DelistingSegment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingSegmentStore) Remove(code string) bool {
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

func (m *MemoryDelistingSegmentStore) List() []*DelistingSegment {
	out := []*DelistingSegment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingSegmentStore() DelistingSegmentStore {
	return &MemoryDelistingSegmentStore{Items: map[string]*DelistingSegment{}, Order: []string{}}
}

// CachedDelistingSegmentStore serves reads from a short-lived cache in front of another store.
type CachedDelistingSegmentStore struct {
	Inner  DelistingSegmentStore
	Cache  *cache.TTLCache[*DelistingSegment]
	Hits   int
	Misses int
}

var _ DelistingSegmentStore = (*CachedDelistingSegmentStore)(nil)

func (c *CachedDelistingSegmentStore) Find(code string) (*DelistingSegment, bool) {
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

func (c *CachedDelistingSegmentStore) Save(item *DelistingSegment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingSegmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingSegmentStore) List() []*DelistingSegment {
	return c.Inner.List()
}

func NewCachedDelistingSegmentStore(inner DelistingSegmentStore, ttl int, clockValue clock.Clock) DelistingSegmentStore {
	return &CachedDelistingSegmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingSegment](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingSegmentQuery selects delisting segments. Empty fields match all.
type DelistingSegmentQuery struct {
	Segment  string
	MinRatio float64
	Statuses []string
	Limit    int
}

func (d *DelistingSegmentQuery) Matches(item *DelistingSegment) bool {
	if d.Segment != "" && text.Normalize(item.Segment) != text.Normalize(d.Segment) {
		return false
	}
	if item.Ratio < d.MinRatio {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingSegmentQuery) Apply(items []*DelistingSegment) []*DelistingSegment {
	matched := collections.Filter(items, func(candidate *DelistingSegment) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingSegments(store DelistingSegmentStore, query *DelistingSegmentQuery) []*DelistingSegment {
	return query.Apply(store.List())
}

// DelistingSegmentAdjuster is one step of the delisting segment calculation.
type DelistingSegmentAdjuster interface {
	Describe() string
	Adjust(item *DelistingSegment, value float64) float64
}

type CapDelistingSegmentAdjuster struct {
	Cap float64
}

var _ DelistingSegmentAdjuster = (*CapDelistingSegmentAdjuster)(nil)

func (c *CapDelistingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingSegmentAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingDelistingSegmentAdjuster struct {
	Step float64
}

var _ DelistingSegmentAdjuster = (*RoundingDelistingSegmentAdjuster)(nil)

func (r *RoundingDelistingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingSegmentAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type SegmentDelistingSegmentAdjuster struct {
	Factors map[string]float64
}

var _ DelistingSegmentAdjuster = (*SegmentDelistingSegmentAdjuster)(nil)

func (s *SegmentDelistingSegmentAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentDelistingSegmentAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DelistingSegmentRatioOffsetAdjuster struct {
	Weight float64
}

var _ DelistingSegmentAdjuster = (*DelistingSegmentRatioOffsetAdjuster)(nil)

func (d *DelistingSegmentRatioOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ratio times %v", d.Weight)
}

func (d *DelistingSegmentRatioOffsetAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	return value + item.Ratio*d.Weight
}

type PercentDelistingSegmentAdjuster struct {
	Percent float64
}

var _ DelistingSegmentAdjuster = (*PercentDelistingSegmentAdjuster)(nil)

func (p *PercentDelistingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentDelistingSegmentAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredDelistingSegmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ DelistingSegmentAdjuster = (*TieredDelistingSegmentAdjuster)(nil)

func (tdsa *TieredDelistingSegmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tdsa.Bounds))
}

func (tdsa *TieredDelistingSegmentAdjuster) Adjust(item *DelistingSegment, value float64) float64 {
	for index := range len(tdsa.Bounds) {
		if value <= tdsa.Bounds[index] && index < len(tdsa.Rates) {
			return value * tdsa.Rates[index]
		}
	}
	return value
}

// DelistingSegmentEngine runs the delisting segment steps in order and keeps a trace of each.
type DelistingSegmentEngine struct {
	Steps   []DelistingSegmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingSegmentEngine) Compute(item *DelistingSegment) float64 {
	current := item.WeightedExposure()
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

func (d *DelistingSegmentEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingSegmentEngine) EvaluateAll(items []*DelistingSegment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Compute(item)
	}
	return results
}

func DefaultDelistingSegmentEngine() *DelistingSegmentEngine {
	return &DelistingSegmentEngine{
		Steps: []DelistingSegmentAdjuster{
			&CapDelistingSegmentAdjuster{Cap: 21035.0},
			&RoundingDelistingSegmentAdjuster{Step: 0.05},
			&SegmentDelistingSegmentAdjuster{
				Factors: map[string]float64{"retail": 1.13, "central": 0.92, "north": 0.87},
			},
			&DelistingSegmentRatioOffsetAdjuster{Weight: 0.46},
			&PercentDelistingSegmentAdjuster{Percent: -1.2},
			&TieredDelistingSegmentAdjuster{
				Bounds: []float64{1392.0, 2872.0, 3885.0, 9746.0},
				Rates:  []float64{1.18, 0.95, 0.98, 0.93},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 20445.8,
	}
}

// DelistingSegmentView how screens and exports show a delisting segment.
type DelistingSegmentView struct {
	Code        string
	LabelText   string
	Ratio       string
	CreatedAt   string
	Visible     string
	Description string
	Segment     string
	PhoneText   string
	SKU         string
	StatusLabel string
}

func ToDelistingSegmentView(item *DelistingSegment) *DelistingSegmentView {
	return &DelistingSegmentView{
		Code:        item.Code,
		LabelText:   item.Label,
		Ratio:       strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		Visible:     fmt.Sprintf("%v", item.Visible),
		Description: item.Description,
		Segment:     item.Segment,
		PhoneText:   item.Phone,
		SKU:         item.SKU,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToDelistingSegmentViews(items []*DelistingSegment) []*DelistingSegmentView {
	views := []*DelistingSegmentView{}
	for _, item := range items {
		views = append(views, ToDelistingSegmentView(item))
	}
	return views
}

func SumDelistingSegmentView(view *DelistingSegmentView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedRatio + float64(parsedCreatedAt), nil
}

func DelistingSegmentBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

// ProbeDelistingSegment runs the default retry policy against a probe that succeeds late.
func ProbeDelistingSegment() int {
	policy := retry.DefaultPolicy("delisting-segment")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyDelistingSegment names the band a delisting segment score falls in.
func ClassifyDelistingSegment(score float64) string {
	if score < 14.1 {
		return "watch"
	}
	if score < 74.7 {
		return "high"
	}
	if score < 83.7 {
		return "low"
	}
	return "elevated"
}
