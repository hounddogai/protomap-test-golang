package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualAccrualBundleStatus where a manual accrual bundle is in its life cycle.
type ManualAccrualBundleStatus string

const (
	ManualAccrualBundleStatusNew     ManualAccrualBundleStatus = "new"
	ManualAccrualBundleStatusQueued  ManualAccrualBundleStatus = "queued"
	ManualAccrualBundleStatusRunning ManualAccrualBundleStatus = "running"
	ManualAccrualBundleStatusDone    ManualAccrualBundleStatus = "done"
	ManualAccrualBundleStatusFailed  ManualAccrualBundleStatus = "failed"
)

// ManualAccrualBundle is the record of a manual accrual bundle and its current status.
type ManualAccrualBundle struct {
	Code     string
	Name     string
	Segment  string
	VendorID string
	Ratio    float64
	Attempts int
	Phone    string
	Status   ManualAccrualBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualAccrualBundle) IsTerminal() bool {
	switch m.Status {
	case ManualAccrualBundleStatusFailed:
		return true
	}
	return false
}

func (m *ManualAccrualBundle) CanMoveTo(next ManualAccrualBundleStatus) bool {
	switch m.Status {
	case ManualAccrualBundleStatusNew:
		return next == ManualAccrualBundleStatusRunning
	case ManualAccrualBundleStatusQueued:
		switch next {
		case ManualAccrualBundleStatusRunning, ManualAccrualBundleStatusDone:
			return true
		}
		return false
	case ManualAccrualBundleStatusRunning:
		return next == ManualAccrualBundleStatusFailed
	case ManualAccrualBundleStatusDone:
		return next == ManualAccrualBundleStatusFailed
	}
	return false
}

func (m *ManualAccrualBundle) MoveTo(next ManualAccrualBundleStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual accrual bundle %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	return nil
}

func (m *ManualAccrualBundle) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Name)
}

func (m *ManualAccrualBundle) AdjustedExposure() float64 {
	return math.Round((float64(m.Attempts)+m.Ratio)*100) / 100
}

func (m *ManualAccrualBundle) Copy() *ManualAccrualBundle {
	return &ManualAccrualBundle{
		Code:     m.Code,
		Name:     m.Name,
		Segment:  m.Segment,
		VendorID: m.VendorID,
		Ratio:    m.Ratio,
		Attempts: m.Attempts,
		Phone:    m.Phone,
		Status:   m.Status,
	}
}

func (m *ManualAccrualBundle) GroupKey() string {
	return text.Normalize(m.Segment)
}

// NewManualAccrualBundle starts a manual accrual bundle in status new.
func NewManualAccrualBundle(code string, name string) *ManualAccrualBundle {
	return &ManualAccrualBundle{
		Code:     code,
		Name:     name,
		Segment:  "",
		VendorID: "",
		Ratio:    0.0,
		Attempts: 0,
		Phone:    "",
		Status:   ManualAccrualBundleStatusNew,
	}
}

// ManualAccrualBundleRule is a rule a manual accrual bundle must pass. Check returns its problems, or none.
type ManualAccrualBundleRule interface {
	Check(item *ManualAccrualBundle) []string
}

type ManualAccrualBundleRequiredNameRule struct {
	Message string
}

var _ ManualAccrualBundleRule = (*ManualAccrualBundleRequiredNameRule)(nil)

func (m *ManualAccrualBundleRequiredNameRule) Check(item *ManualAccrualBundle) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type ManualAccrualBundleCodeLengthRule struct {
	MaxLength int
}

var _ ManualAccrualBundleRule = (*ManualAccrualBundleCodeLengthRule)(nil)

func (m *ManualAccrualBundleCodeLengthRule) Check(item *ManualAccrualBundle) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualAccrualBundleVendorIDLengthRule struct {
	MaxLength int
}

var _ ManualAccrualBundleRule = (*ManualAccrualBundleVendorIDLengthRule)(nil)

func (m *ManualAccrualBundleVendorIDLengthRule) Check(item *ManualAccrualBundle) []string {
	size := len(item.VendorID)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// ManualAccrualBundleValidator runs every rule of a manual accrual bundle.
type ManualAccrualBundleValidator struct {
	Rules []ManualAccrualBundleRule
}

func (m *ManualAccrualBundleValidator) Validate(item *ManualAccrualBundle) []string {
	problems := []string{}
	for _, rule := range m.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (m *ManualAccrualBundleValidator) RequireValid(item *ManualAccrualBundle) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualAccrualBundleValidator) ValidateAll(items []*ManualAccrualBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualAccrualBundleValidator() *ManualAccrualBundleValidator {
	return &ManualAccrualBundleValidator{
		Rules: []ManualAccrualBundleRule{
			&ManualAccrualBundleRequiredNameRule{Message: "manual accrual bundle needs an entry"},
			&ManualAccrualBundleCodeLengthRule{MaxLength: 16},
			&ManualAccrualBundleVendorIDLengthRule{MaxLength: 32},
		},
	}
}

// ManualAccrualBundleStore keeps manual accrual bundles by code.
type ManualAccrualBundleStore interface {
	Find(code string) (*ManualAccrualBundle, bool)
	Save(item *ManualAccrualBundle)
	Remove(code string) bool
	List() []*ManualAccrualBundle
}

// MemoryManualAccrualBundleStore keeps records in memory, in the order they were first saved.
type MemoryManualAccrualBundleStore struct {
	Items map[string]*ManualAccrualBundle
	Order []string
}

var _ ManualAccrualBundleStore = (*MemoryManualAccrualBundleStore)(nil)

func (m *MemoryManualAccrualBundleStore) Find(code string) (*ManualAccrualBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualAccrualBundleStore) Save(item *ManualAccrualBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualAccrualBundleStore) Remove(code string) bool {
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

func (m *MemoryManualAccrualBundleStore) List() []*ManualAccrualBundle {
	out := []*ManualAccrualBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualAccrualBundleStore() ManualAccrualBundleStore {
	return &MemoryManualAccrualBundleStore{Items: map[string]*ManualAccrualBundle{}, Order: []string{}}
}

// CachedManualAccrualBundleStore serves reads from a short-lived cache in front of another store.
type CachedManualAccrualBundleStore struct {
	Inner  ManualAccrualBundleStore
	Cache  *cache.TTLCache[*ManualAccrualBundle]
	Hits   int
	Misses int
}

var _ ManualAccrualBundleStore = (*CachedManualAccrualBundleStore)(nil)

func (c *CachedManualAccrualBundleStore) Find(code string) (*ManualAccrualBundle, bool) {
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

func (c *CachedManualAccrualBundleStore) Save(item *ManualAccrualBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualAccrualBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualAccrualBundleStore) List() []*ManualAccrualBundle {
	return c.Inner.List()
}

func NewCachedManualAccrualBundleStore(inner ManualAccrualBundleStore, ttl int, clockValue clock.Clock) ManualAccrualBundleStore {
	return &CachedManualAccrualBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualAccrualBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualAccrualBundleQuery selects manual accrual bundles. Empty fields match all.
type ManualAccrualBundleQuery struct {
	Segment     string
	MinAttempts int
	Statuses    []string
	Limit       int
}

func (m *ManualAccrualBundleQuery) Matches(item *ManualAccrualBundle) bool {
	if m.Segment != "" && text.Normalize(item.Segment) != text.Normalize(m.Segment) {
		return false
	}
	if item.Attempts < m.MinAttempts {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualAccrualBundleQuery) Apply(items []*ManualAccrualBundle) []*ManualAccrualBundle {
	matched := collections.Filter(items, func(candidate *ManualAccrualBundle) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualAccrualBundles(store ManualAccrualBundleStore, query *ManualAccrualBundleQuery) []*ManualAccrualBundle {
	return query.Apply(store.List())
}

// ManualAccrualBundleStep is one step of the manual accrual bundle calculation.
type ManualAccrualBundleStep interface {
	Describe() string
	Adjust(item *ManualAccrualBundle, value float64) float64
}

type PercentManualAccrualBundleAdjuster struct {
	Percent float64
}

var _ ManualAccrualBundleStep = (*PercentManualAccrualBundleAdjuster)(nil)

func (p *PercentManualAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualAccrualBundleAdjuster) Adjust(item *ManualAccrualBundle, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type SegmentManualAccrualBundleAdjuster struct {
	Factors map[string]float64
}

var _ ManualAccrualBundleStep = (*SegmentManualAccrualBundleAdjuster)(nil)

func (s *SegmentManualAccrualBundleAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentManualAccrualBundleAdjuster) Adjust(item *ManualAccrualBundle, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type MinimumManualAccrualBundleAdjuster struct {
	Minimum float64
}

var _ ManualAccrualBundleStep = (*MinimumManualAccrualBundleAdjuster)(nil)

func (m *MinimumManualAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumManualAccrualBundleAdjuster) Adjust(item *ManualAccrualBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type TieredManualAccrualBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ManualAccrualBundleStep = (*TieredManualAccrualBundleAdjuster)(nil)

func (tmaba *TieredManualAccrualBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tmaba.Bounds))
}

func (tmaba *TieredManualAccrualBundleAdjuster) Adjust(item *ManualAccrualBundle, value float64) float64 {
	for index := range len(tmaba.Bounds) {
		if value <= tmaba.Bounds[index] && index < len(tmaba.Rates) {
			return value * tmaba.Rates[index]
		}
	}
	return value
}

// ManualAccrualBundleEngine runs the manual accrual bundle steps in order and keeps a trace of each.
type ManualAccrualBundleEngine struct {
	Steps   []ManualAccrualBundleStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualAccrualBundleEngine) Compute(item *ManualAccrualBundle) float64 {
	current := item.AdjustedExposure()
	m.Trace = []string{}
	for _, step := range m.Steps {
		next := step.Adjust(item, current)
		m.Trace = append(m.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, m.Floor, m.Ceiling)
}

func (m *ManualAccrualBundleEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualAccrualBundleEngine) EvaluateAll(items []*ManualAccrualBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Compute(item)
	}
	return results
}

func DefaultManualAccrualBundleEngine() *ManualAccrualBundleEngine {
	return &ManualAccrualBundleEngine{
		Steps: []ManualAccrualBundleStep{
			&PercentManualAccrualBundleAdjuster{Percent: 16.7},
			&SegmentManualAccrualBundleAdjuster{
				Factors: map[string]float64{"retail": 1.09, "north": 1.38, "west": 0.78},
			},
			&MinimumManualAccrualBundleAdjuster{Minimum: 20.7},
			&TieredManualAccrualBundleAdjuster{
				Bounds: []float64{555.0, 5488.0, 7735.0, 9124.0},
				Rates:  []float64{1.04, 1.0, 1.06, 1.1},
			},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 58933.4,
	}
}

// ManualAccrualBundleView how screens and exports show a manual accrual bundle.
type ManualAccrualBundleView struct {
	Code        string
	NameText    string
	Segment     string
	VendorID    string
	RatioText   string
	Attempts    string
	PhoneText   string
	StatusLabel string
}

func ToManualAccrualBundleView(item *ManualAccrualBundle) *ManualAccrualBundleView {
	return &ManualAccrualBundleView{
		Code:        item.Code,
		NameText:    item.Name,
		Segment:     item.Segment,
		VendorID:    text.Truncate(item.VendorID, 40),
		RatioText:   strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Attempts:    strconv.Itoa(item.Attempts),
		PhoneText:   item.Phone,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToManualAccrualBundleViews(items []*ManualAccrualBundle) []*ManualAccrualBundleView {
	views := []*ManualAccrualBundleView{}
	for _, item := range items {
		views = append(views, ToManualAccrualBundleView(item))
	}
	return views
}

func SumManualAccrualBundleView(view *ManualAccrualBundleView) (float64, error) {
	parsedRatio, err := strconv.ParseFloat(view.RatioText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedAttempts, err := strconv.Atoi(view.Attempts)
	if err != nil {
		return 0, fmt.Errorf("parse attempts: %w", err)
	}
	return parsedRatio + float64(parsedAttempts), nil
}

// ManualAccrualBundleBudgetFit counts how many amounts fit in a budget of 69853.0, in order.
func ManualAccrualBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69853.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeManualAccrualBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyManualAccrualBundle names the band a manual accrual bundle score falls in.
func ClassifyManualAccrualBundle(score float64) string {
	if score < 25.8 {
		return "low"
	}
	if score < 66.0 {
		return "watch"
	}
	return "minimal"
}

// ProbeManualAccrualBundle runs the default retry policy against a probe that succeeds late.
func ProbeManualAccrualBundle() int {
	policy := retry.DefaultPolicy("manual-accrual-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
