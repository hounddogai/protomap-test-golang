package profile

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FeeAuditStatus where a fee audit is in its life cycle.
type FeeAuditStatus string

const (
	FeeAuditStatusCreated   FeeAuditStatus = "created"
	FeeAuditStatusValidated FeeAuditStatus = "validated"
	FeeAuditStatusPublished FeeAuditStatus = "published"
	FeeAuditStatusRetired   FeeAuditStatus = "retired"
)

// FeeAudit is a fee audit. Its code is unique within a tenant.
type FeeAudit struct {
	Code    string
	Title   string
	Active  bool
	Ceiling float64
	Cost    float64
	Status  FeeAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FeeAudit) IsTerminal() bool {
	switch f.Status {
	case FeeAuditStatusRetired:
		return true
	}
	return false
}

func (f *FeeAudit) CanMoveTo(next FeeAuditStatus) bool {
	switch f.Status {
	case FeeAuditStatusCreated:
		return next == FeeAuditStatusRetired
	case FeeAuditStatusValidated:
		return next == FeeAuditStatusPublished || next == FeeAuditStatusRetired
	case FeeAuditStatusPublished:
		return next == FeeAuditStatusRetired
	}
	return false
}

func (f *FeeAudit) MoveTo(next FeeAuditStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("fee audit %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FeeAudit) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Title)
}

func (f *FeeAudit) ProjectedTotal() float64 {
	return math.Round((f.Cost+f.Ceiling)*100) / 100
}

func (f *FeeAudit) Copy() *FeeAudit {
	return &FeeAudit{
		Code:    f.Code,
		Title:   f.Title,
		Active:  f.Active,
		Ceiling: f.Ceiling,
		Cost:    f.Cost,
		Status:  f.Status,
	}
}

func (f *FeeAudit) GroupKey() string {
	return text.Normalize(f.Title)
}

// NewFeeAudit starts a fee audit in status created.
func NewFeeAudit(code string, title string) *FeeAudit {
	return &FeeAudit{
		Code:    code,
		Title:   title,
		Active:  false,
		Ceiling: 0.0,
		Cost:    0.0,
		Status:  FeeAuditStatusCreated,
	}
}

// FeeAuditStore keeps fee audits by code.
type FeeAuditStore interface {
	Find(code string) (*FeeAudit, bool)
	Save(item *FeeAudit)
	Remove(code string) bool
	List() []*FeeAudit
}

// MemoryFeeAuditStore keeps records in memory, in the order they were first saved.
type MemoryFeeAuditStore struct {
	Items map[string]*FeeAudit
	Order []string
}

var _ FeeAuditStore = (*MemoryFeeAuditStore)(nil)

func (m *MemoryFeeAuditStore) Find(code string) (*FeeAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFeeAuditStore) Save(item *FeeAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFeeAuditStore) Remove(code string) bool {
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

func (m *MemoryFeeAuditStore) List() []*FeeAudit {
	out := []*FeeAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFeeAuditStore() FeeAuditStore {
	return &MemoryFeeAuditStore{Items: map[string]*FeeAudit{}, Order: []string{}}
}

// CachedFeeAuditStore serves reads from a short-lived cache in front of another store.
type CachedFeeAuditStore struct {
	Inner  FeeAuditStore
	Cache  *cache.TTLCache[*FeeAudit]
	Hits   int
	Misses int
}

var _ FeeAuditStore = (*CachedFeeAuditStore)(nil)

func (c *CachedFeeAuditStore) Find(code string) (*FeeAudit, bool) {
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

func (c *CachedFeeAuditStore) Save(item *FeeAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFeeAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFeeAuditStore) List() []*FeeAudit {
	return c.Inner.List()
}

func NewCachedFeeAuditStore(inner FeeAuditStore, ttl int, clockValue clock.Clock) FeeAuditStore {
	return &CachedFeeAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FeeAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FeeAuditQuery selects fee audits. Empty fields match all.
type FeeAuditQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (f *FeeAuditQuery) Matches(item *FeeAudit) bool {
	if f.Title != "" && text.Normalize(item.Title) != text.Normalize(f.Title) {
		return false
	}
	if item.Ceiling < f.MinCeiling {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FeeAuditQuery) Apply(items []*FeeAudit) []*FeeAudit {
	matched := collections.Filter(items, func(candidate *FeeAudit) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFeeAudits(store FeeAuditStore, query *FeeAuditQuery) []*FeeAudit {
	return query.Apply(store.List())
}

// FeeAuditAdjuster is one step of the fee audit calculation.
type FeeAuditAdjuster interface {
	Describe() string
	Adjust(item *FeeAudit, value float64) float64
}

type FlaggedFeeAuditAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ FeeAuditAdjuster = (*FlaggedFeeAuditAdjuster)(nil)

func (f *FlaggedFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedFeeAuditAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RoundingFeeAuditAdjuster struct {
	Step float64
}

var _ FeeAuditAdjuster = (*RoundingFeeAuditAdjuster)(nil)

func (r *RoundingFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingFeeAuditAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FeeAuditCeilingOffsetAdjuster struct {
	Weight float64
}

var _ FeeAuditAdjuster = (*FeeAuditCeilingOffsetAdjuster)(nil)

func (f *FeeAuditCeilingOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus ceiling times %v", f.Weight)
}

func (f *FeeAuditCeilingOffsetAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	return value + item.Ceiling*f.Weight
}

type PercentFeeAuditAdjuster struct {
	Percent float64
}

var _ FeeAuditAdjuster = (*PercentFeeAuditAdjuster)(nil)

func (p *PercentFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentFeeAuditAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type TieredFeeAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ FeeAuditAdjuster = (*TieredFeeAuditAdjuster)(nil)

func (tfaa *TieredFeeAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tfaa.Bounds))
}

func (tfaa *TieredFeeAuditAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	for index := range len(tfaa.Bounds) {
		if value <= tfaa.Bounds[index] && index < len(tfaa.Rates) {
			return value * tfaa.Rates[index]
		}
	}
	return value
}

type TitleFeeAuditAdjuster struct {
	Factors map[string]float64
}

var _ FeeAuditAdjuster = (*TitleFeeAuditAdjuster)(nil)

func (tfaa *TitleFeeAuditAdjuster) Describe() string {
	return "by title"
}

func (tfaa *TitleFeeAuditAdjuster) Adjust(item *FeeAudit, value float64) float64 {
	factor, ok := tfaa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// FeeAuditEngine runs the fee audit steps in order and keeps a trace of each.
type FeeAuditEngine struct {
	Steps   []FeeAuditAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (f *FeeAuditEngine) Evaluate(item *FeeAudit) float64 {
	current := item.ProjectedTotal()
	f.Trace = []string{}
	for _, step := range f.Steps {
		next := step.Adjust(item, current)
		f.Trace = append(f.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, f.Floor, f.Ceiling)
}

func (f *FeeAuditEngine) Explain() string {
	return strings.Join(f.Trace, "\n")
}

func (f *FeeAuditEngine) EvaluateAll(items []*FeeAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = f.Evaluate(item)
	}
	return results
}

func DefaultFeeAuditEngine(flagsValue *flags.Registry) *FeeAuditEngine {
	return &FeeAuditEngine{
		Steps: []FeeAuditAdjuster{
			&FlaggedFeeAuditAdjuster{Flags: flagsValue, Flag: "fee-audit-strict", Percent: -1.0},
			&RoundingFeeAuditAdjuster{Step: 0.05},
			&FeeAuditCeilingOffsetAdjuster{Weight: 1.04},
			&PercentFeeAuditAdjuster{Percent: 3.9},
			&TieredFeeAuditAdjuster{
				Bounds: []float64{2381.0, 2690.0, 9660.0},
				Rates:  []float64{0.92, 1.17, 1.05},
			},
			&TitleFeeAuditAdjuster{Factors: map[string]float64{"east": 1.37, "online": 1.2}},
		},
		Trace:   []string{},
		Floor:   3.2,
		Ceiling: 11691.0,
	}
}

// FeeAuditView how screens and exports show a fee audit.
type FeeAuditView struct {
	Code        string
	TitleText   string
	Active      string
	Ceiling     string
	CostText    string
	StatusLabel string
}

func ToFeeAuditView(item *FeeAudit) *FeeAuditView {
	return &FeeAuditView{
		Code:        item.Code,
		TitleText:   item.Title,
		Active:      fmt.Sprintf("%v", item.Active),
		Ceiling:     strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		CostText:    strconv.FormatFloat(item.Cost, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToFeeAuditViews(items []*FeeAudit) []*FeeAuditView {
	views := []*FeeAuditView{}
	for _, item := range items {
		views = append(views, ToFeeAuditView(item))
	}
	return views
}

func SumFeeAuditView(view *FeeAuditView) (float64, error) {
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.CostText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedCeiling + parsedCost, nil
}

// ProbeFeeAudit runs the default retry policy against a probe that succeeds late.
func ProbeFeeAudit() int {
	policy := retry.DefaultPolicy("fee-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeFeeAuditCode puts a fee audit code in its canonical FA- form.
func NormalizeFeeAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FA-") {
		return clean
	}
	return fmt.Sprintf("FA-%v", strings.ReplaceAll(clean, " ", "-"))
}
