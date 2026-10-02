package digest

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

// CappedDemandAssignmentStatus where a capped demand assignment is in its life cycle.
type CappedDemandAssignmentStatus string

const (
	CappedDemandAssignmentStatusRequested CappedDemandAssignmentStatus = "requested"
	CappedDemandAssignmentStatusGranted   CappedDemandAssignmentStatus = "granted"
	CappedDemandAssignmentStatusRevoked   CappedDemandAssignmentStatus = "revoked"
	CappedDemandAssignmentStatusExpired   CappedDemandAssignmentStatus = "expired"
)

// CappedDemandAssignment is one capped demand assignment, with what the planners need to act on it.
type CappedDemandAssignment struct {
	Code         string
	Label        string
	Name         string
	Sequence     int
	Margin       float64
	Minimum      float64
	LeadTimeDays int
	Description  string
	MarginRate   float64
	Status       CappedDemandAssignmentStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CappedDemandAssignment) IsTerminal() bool {
	switch c.Status {
	case CappedDemandAssignmentStatusExpired:
		return true
	}
	return false
}

func (c *CappedDemandAssignment) CanMoveTo(next CappedDemandAssignmentStatus) bool {
	switch c.Status {
	case CappedDemandAssignmentStatusRequested:
		return next == CappedDemandAssignmentStatusRevoked || next == CappedDemandAssignmentStatusExpired
	case CappedDemandAssignmentStatusGranted:
		switch next {
		case CappedDemandAssignmentStatusRevoked, CappedDemandAssignmentStatusExpired:
			return true
		}
		return false
	case CappedDemandAssignmentStatusRevoked:
		switch next {
		case CappedDemandAssignmentStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (c *CappedDemandAssignment) MoveTo(next CappedDemandAssignmentStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("capped demand assignment %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CappedDemandAssignment) DisplayLabel() string {
	return fmt.Sprintf("%v [%v]", c.Code, c.Label)
}

func (c *CappedDemandAssignment) NetVolume() float64 {
	return math.Round((c.Margin-c.MarginRate)*100) / 100
}

func (c *CappedDemandAssignment) Copy() *CappedDemandAssignment {
	return &CappedDemandAssignment{
		Code:         c.Code,
		Label:        c.Label,
		Name:         c.Name,
		Sequence:     c.Sequence,
		Margin:       c.Margin,
		Minimum:      c.Minimum,
		LeadTimeDays: c.LeadTimeDays,
		Description:  c.Description,
		MarginRate:   c.MarginRate,
		Status:       c.Status,
	}
}

func (c *CappedDemandAssignment) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCappedDemandAssignment starts a capped demand assignment in status requested.
func NewCappedDemandAssignment(code string, label string) *CappedDemandAssignment {
	return &CappedDemandAssignment{
		Code:         code,
		Label:        label,
		Name:         "",
		Sequence:     0,
		Margin:       0.0,
		Minimum:      0.0,
		LeadTimeDays: 0,
		Description:  "",
		MarginRate:   0.0,
		Status:       CappedDemandAssignmentStatusRequested,
	}
}

// CappedDemandAssignmentStore keeps capped demand assignments by code.
type CappedDemandAssignmentStore interface {
	Find(code string) (*CappedDemandAssignment, bool)
	Save(item *CappedDemandAssignment)
	Remove(code string) bool
	List() []*CappedDemandAssignment
}

// MemoryCappedDemandAssignmentStore keeps records in memory, in the order they were first saved.
type MemoryCappedDemandAssignmentStore struct {
	Items map[string]*CappedDemandAssignment
	Order []string
}

var _ CappedDemandAssignmentStore = (*MemoryCappedDemandAssignmentStore)(nil)

func (m *MemoryCappedDemandAssignmentStore) Find(code string) (*CappedDemandAssignment, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCappedDemandAssignmentStore) Save(item *CappedDemandAssignment) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCappedDemandAssignmentStore) Remove(code string) bool {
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

func (m *MemoryCappedDemandAssignmentStore) List() []*CappedDemandAssignment {
	out := []*CappedDemandAssignment{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCappedDemandAssignmentStore() CappedDemandAssignmentStore {
	return &MemoryCappedDemandAssignmentStore{Items: map[string]*CappedDemandAssignment{}, Order: []string{}}
}

// CachedCappedDemandAssignmentStore serves reads from a short-lived cache in front of another store.
type CachedCappedDemandAssignmentStore struct {
	Inner  CappedDemandAssignmentStore
	Cache  *cache.TTLCache[*CappedDemandAssignment]
	Hits   int
	Misses int
}

var _ CappedDemandAssignmentStore = (*CachedCappedDemandAssignmentStore)(nil)

func (c *CachedCappedDemandAssignmentStore) Find(code string) (*CappedDemandAssignment, bool) {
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

func (c *CachedCappedDemandAssignmentStore) Save(item *CappedDemandAssignment) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCappedDemandAssignmentStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCappedDemandAssignmentStore) List() []*CappedDemandAssignment {
	return c.Inner.List()
}

func NewCachedCappedDemandAssignmentStore(inner CappedDemandAssignmentStore, ttl int, clockValue clock.Clock) CappedDemandAssignmentStore {
	return &CachedCappedDemandAssignmentStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CappedDemandAssignment](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CappedDemandAssignmentQuery selects capped demand assignments. Empty fields match all.
type CappedDemandAssignmentQuery struct {
	Label     string
	MinMargin float64
	Statuses  []string
	Limit     int
}

func (c *CappedDemandAssignmentQuery) Matches(item *CappedDemandAssignment) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Margin < c.MinMargin {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CappedDemandAssignmentQuery) Apply(items []*CappedDemandAssignment) []*CappedDemandAssignment {
	matched := collections.Filter(items, func(candidate *CappedDemandAssignment) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCappedDemandAssignments(store CappedDemandAssignmentStore, query *CappedDemandAssignmentQuery) []*CappedDemandAssignment {
	return query.Apply(store.List())
}

// CappedDemandAssignmentAdjuster is one step of the capped demand assignment calculation.
type CappedDemandAssignmentAdjuster interface {
	Describe() string
	Adjust(item *CappedDemandAssignment, value float64) float64
}

type CapCappedDemandAssignmentAdjuster struct {
	Cap float64
}

var _ CappedDemandAssignmentAdjuster = (*CapCappedDemandAssignmentAdjuster)(nil)

func (c *CapCappedDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCappedDemandAssignmentAdjuster) Adjust(item *CappedDemandAssignment, value float64) float64 {
	return min(value, c.Cap)
}

type CappedDemandAssignmentMarginRateOffsetAdjuster struct {
	Weight float64
}

var _ CappedDemandAssignmentAdjuster = (*CappedDemandAssignmentMarginRateOffsetAdjuster)(nil)

func (c *CappedDemandAssignmentMarginRateOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus margin rate times %v", c.Weight)
}

func (c *CappedDemandAssignmentMarginRateOffsetAdjuster) Adjust(item *CappedDemandAssignment, value float64) float64 {
	return value + item.MarginRate*c.Weight
}

type MinimumCappedDemandAssignmentAdjuster struct {
	Minimum float64
}

var _ CappedDemandAssignmentAdjuster = (*MinimumCappedDemandAssignmentAdjuster)(nil)

func (m *MinimumCappedDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCappedDemandAssignmentAdjuster) Adjust(item *CappedDemandAssignment, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedCappedDemandAssignmentAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ CappedDemandAssignmentAdjuster = (*FlaggedCappedDemandAssignmentAdjuster)(nil)

func (f *FlaggedCappedDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedCappedDemandAssignmentAdjuster) Adjust(item *CappedDemandAssignment, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredCappedDemandAssignmentAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CappedDemandAssignmentAdjuster = (*TieredCappedDemandAssignmentAdjuster)(nil)

func (tcdaa *TieredCappedDemandAssignmentAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcdaa.Bounds))
}

func (tcdaa *TieredCappedDemandAssignmentAdjuster) Adjust(item *CappedDemandAssignment, value float64) float64 {
	for index := range len(tcdaa.Bounds) {
		if value <= tcdaa.Bounds[index] && index < len(tcdaa.Rates) {
			return value * tcdaa.Rates[index]
		}
	}
	return value
}

// CappedDemandAssignmentEngine runs the capped demand assignment steps in order and keeps a trace of each.
type CappedDemandAssignmentEngine struct {
	Steps   []CappedDemandAssignmentAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CappedDemandAssignmentEngine) Compute(item *CappedDemandAssignment) float64 {
	current := item.NetVolume()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CappedDemandAssignmentEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CappedDemandAssignmentEngine) EvaluateAll(items []*CappedDemandAssignment) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Compute(item)
	}
	return results
}

func DefaultCappedDemandAssignmentEngine(flagsValue *flags.Registry) *CappedDemandAssignmentEngine {
	return &CappedDemandAssignmentEngine{
		Steps: []CappedDemandAssignmentAdjuster{
			&CapCappedDemandAssignmentAdjuster{Cap: 26274.0},
			&CappedDemandAssignmentMarginRateOffsetAdjuster{Weight: 0.08},
			&MinimumCappedDemandAssignmentAdjuster{Minimum: 4.8},
			&FlaggedCappedDemandAssignmentAdjuster{
				Flags:   flagsValue,
				Flag:    "capped-demand-assignment-pending",
				Percent: 8.1,
			},
			&TieredCappedDemandAssignmentAdjuster{
				Bounds: []float64{555.0, 6090.0, 8992.0, 9925.0},
				Rates:  []float64{1.1, 0.94, 1.0, 1.16},
			},
		},
		Trace:   []string{},
		Floor:   4.4,
		Ceiling: 45946.3,
	}
}

// CappedDemandAssignmentView how screens and exports show a capped demand assignment.
type CappedDemandAssignmentView struct {
	Code             string
	LabelText        string
	Name             string
	Sequence         string
	Margin           string
	Minimum          string
	LeadTimeDaysText string
	DescriptionText  string
	MarginRateText   string
	StatusLabel      string
}

func ToCappedDemandAssignmentView(item *CappedDemandAssignment) *CappedDemandAssignmentView {
	return &CappedDemandAssignmentView{
		Code:             item.Code,
		LabelText:        item.Label,
		Name:             text.Truncate(item.Name, 120),
		Sequence:         strconv.Itoa(item.Sequence),
		Margin:           strconv.FormatFloat(item.Margin, 'f', 2, 64),
		Minimum:          strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		LeadTimeDaysText: strconv.Itoa(item.LeadTimeDays),
		DescriptionText:  item.Description,
		MarginRateText:   strconv.FormatFloat(item.MarginRate, 'f', 2, 64),
		StatusLabel:      strings.ToUpper(string(item.Status)),
	}
}

func ToCappedDemandAssignmentViews(items []*CappedDemandAssignment) []*CappedDemandAssignmentView {
	views := []*CappedDemandAssignmentView{}
	for _, item := range items {
		views = append(views, ToCappedDemandAssignmentView(item))
	}
	return views
}

func SumCappedDemandAssignmentView(view *CappedDemandAssignmentView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	return float64(parsedSequence) + parsedMargin + parsedMinimum, nil
}

// CappedDemandAssignmentBudgetFit counts how many amounts fit in a budget of 43005.0, in order.
func CappedDemandAssignmentBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 43005.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeCappedDemandAssignmentCode puts a capped demand assignment code in its canonical CDA- form.
func NormalizeCappedDemandAssignmentCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDA-") {
		return clean
	}
	return fmt.Sprintf("CDA-%v", strings.ReplaceAll(clean, " ", "-"))
}
