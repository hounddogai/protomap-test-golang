package agreement

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// OnboardingRequestStatus where a onboarding request is in its life cycle.
type OnboardingRequestStatus string

const (
	OnboardingRequestStatusPlanned    OnboardingRequestStatus = "planned"
	OnboardingRequestStatusScheduled  OnboardingRequestStatus = "scheduled"
	OnboardingRequestStatusInProgress OnboardingRequestStatus = "in_progress"
	OnboardingRequestStatusCompleted  OnboardingRequestStatus = "completed"
	OnboardingRequestStatusCancelled  OnboardingRequestStatus = "cancelled"
)

// OnboardingRequest is one onboarding request, with what the planners need to act on it.
type OnboardingRequest struct {
	Code      string
	Name      string
	UpdatedAt int
	Margin    float64
	CreatedAt int
	Title     string
	Status    OnboardingRequestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingRequest) IsTerminal() bool {
	switch o.Status {
	case OnboardingRequestStatusCancelled:
		return true
	}
	return false
}

func (o *OnboardingRequest) CanMoveTo(next OnboardingRequestStatus) bool {
	switch o.Status {
	case OnboardingRequestStatusPlanned:
		return next == OnboardingRequestStatusScheduled || next == OnboardingRequestStatusInProgress
	case OnboardingRequestStatusScheduled:
		switch next {
		case OnboardingRequestStatusInProgress, OnboardingRequestStatusCompleted:
			return true
		}
		return false
	case OnboardingRequestStatusInProgress:
		switch next {
		case OnboardingRequestStatusCompleted, OnboardingRequestStatusCancelled:
			return true
		}
		return false
	case OnboardingRequestStatusCompleted:
		switch next {
		case OnboardingRequestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingRequest) MoveTo(next OnboardingRequestStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding request %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	o.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (o *OnboardingRequest) Label() string {
	return fmt.Sprintf("%v (%v)", o.Code, o.Name)
}

func (o *OnboardingRequest) NetExposure() float64 {
	return math.Round(o.Margin*float64(o.UpdatedAt)*100) / 100
}

func (o *OnboardingRequest) Copy() *OnboardingRequest {
	return &OnboardingRequest{
		Code:      o.Code,
		Name:      o.Name,
		UpdatedAt: o.UpdatedAt,
		Margin:    o.Margin,
		CreatedAt: o.CreatedAt,
		Title:     o.Title,
		Status:    o.Status,
	}
}

func (o *OnboardingRequest) GroupKey() string {
	return text.Normalize(o.Name)
}

// NewOnboardingRequest starts a onboarding request in status planned.
func NewOnboardingRequest(code string, name string) *OnboardingRequest {
	return &OnboardingRequest{
		Code:      code,
		Name:      name,
		UpdatedAt: 0,
		Margin:    0.0,
		CreatedAt: 0,
		Title:     "",
		Status:    OnboardingRequestStatusPlanned,
	}
}

// OnboardingRequestStore keeps onboarding requests by code.
type OnboardingRequestStore interface {
	Find(code string) (*OnboardingRequest, bool)
	Save(item *OnboardingRequest)
	Remove(code string) bool
	List() []*OnboardingRequest
}

// MemoryOnboardingRequestStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingRequestStore struct {
	Items map[string]*OnboardingRequest
	Order []string
}

var _ OnboardingRequestStore = (*MemoryOnboardingRequestStore)(nil)

func (m *MemoryOnboardingRequestStore) Find(code string) (*OnboardingRequest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingRequestStore) Save(item *OnboardingRequest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingRequestStore) Remove(code string) bool {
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

func (m *MemoryOnboardingRequestStore) List() []*OnboardingRequest {
	out := []*OnboardingRequest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingRequestStore() OnboardingRequestStore {
	return &MemoryOnboardingRequestStore{Items: map[string]*OnboardingRequest{}, Order: []string{}}
}

// CachedOnboardingRequestStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingRequestStore struct {
	Inner  OnboardingRequestStore
	Cache  *cache.TTLCache[*OnboardingRequest]
	Hits   int
	Misses int
}

var _ OnboardingRequestStore = (*CachedOnboardingRequestStore)(nil)

func (c *CachedOnboardingRequestStore) Find(code string) (*OnboardingRequest, bool) {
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

func (c *CachedOnboardingRequestStore) Save(item *OnboardingRequest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingRequestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingRequestStore) List() []*OnboardingRequest {
	return c.Inner.List()
}

func NewCachedOnboardingRequestStore(inner OnboardingRequestStore, ttl int, clockValue clock.Clock) OnboardingRequestStore {
	return &CachedOnboardingRequestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingRequest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingRequestQuery selects onboarding requests. Empty fields match all.
type OnboardingRequestQuery struct {
	Name         string
	MinUpdatedAt int
	Statuses     []string
	Limit        int
}

func (o *OnboardingRequestQuery) Matches(item *OnboardingRequest) bool {
	if o.Name != "" && text.Normalize(item.Name) != text.Normalize(o.Name) {
		return false
	}
	if item.UpdatedAt < o.MinUpdatedAt {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingRequestQuery) Apply(items []*OnboardingRequest) []*OnboardingRequest {
	matched := collections.Filter(items, func(candidate *OnboardingRequest) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingRequests(store OnboardingRequestStore, query *OnboardingRequestQuery) []*OnboardingRequest {
	return query.Apply(store.List())
}

// OnboardingRequestAdjuster is one step of the onboarding request calculation.
type OnboardingRequestAdjuster interface {
	Describe() string
	Adjust(item *OnboardingRequest, value float64) float64
}

type MinimumOnboardingRequestAdjuster struct {
	Minimum float64
}

var _ OnboardingRequestAdjuster = (*MinimumOnboardingRequestAdjuster)(nil)

func (m *MinimumOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type NameOnboardingRequestAdjuster struct {
	Factors map[string]float64
}

var _ OnboardingRequestAdjuster = (*NameOnboardingRequestAdjuster)(nil)

func (n *NameOnboardingRequestAdjuster) Describe() string {
	return "by name"
}

func (n *NameOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentOnboardingRequestAdjuster struct {
	Percent float64
}

var _ OnboardingRequestAdjuster = (*PercentOnboardingRequestAdjuster)(nil)

func (p *PercentOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingOnboardingRequestAdjuster struct {
	Step float64
}

var _ OnboardingRequestAdjuster = (*RoundingOnboardingRequestAdjuster)(nil)

func (r *RoundingOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapOnboardingRequestAdjuster struct {
	Cap float64
}

var _ OnboardingRequestAdjuster = (*CapOnboardingRequestAdjuster)(nil)

func (c *CapOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	return min(value, c.Cap)
}

type TieredOnboardingRequestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OnboardingRequestAdjuster = (*TieredOnboardingRequestAdjuster)(nil)

func (tora *TieredOnboardingRequestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tora.Bounds))
}

func (tora *TieredOnboardingRequestAdjuster) Adjust(item *OnboardingRequest, value float64) float64 {
	for index := range len(tora.Bounds) {
		if value <= tora.Bounds[index] && index < len(tora.Rates) {
			return value * tora.Rates[index]
		}
	}
	return value
}

// OnboardingRequestEngine runs the onboarding request steps in order and keeps a trace of each.
type OnboardingRequestEngine struct {
	Steps   []OnboardingRequestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OnboardingRequestEngine) Evaluate(item *OnboardingRequest) float64 {
	current := item.NetExposure()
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

func (o *OnboardingRequestEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OnboardingRequestEngine) EvaluateAll(items []*OnboardingRequest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Evaluate(item)
	}
	return results
}

func DefaultOnboardingRequestEngine() *OnboardingRequestEngine {
	return &OnboardingRequestEngine{
		Steps: []OnboardingRequestAdjuster{
			&MinimumOnboardingRequestAdjuster{Minimum: 49.4},
			&NameOnboardingRequestAdjuster{Factors: map[string]float64{"west": 0.93}},
			&PercentOnboardingRequestAdjuster{Percent: 13.7},
			&RoundingOnboardingRequestAdjuster{Step: 5.0},
			&CapOnboardingRequestAdjuster{Cap: 48400.0},
			&TieredOnboardingRequestAdjuster{
				Bounds: []float64{4920.0, 5281.0, 9911.0},
				Rates:  []float64{0.89, 0.94, 1.11},
			},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 62395.8,
	}
}

// OnboardingRequestView how screens and exports show a onboarding request.
type OnboardingRequestView struct {
	CodeText    string
	Name        string
	UpdatedAt   string
	Margin      string
	CreatedAt   string
	TitleText   string
	StatusLabel string
}

func ToOnboardingRequestView(item *OnboardingRequest) *OnboardingRequestView {
	return &OnboardingRequestView{
		CodeText:    text.Truncate(item.Code, 80),
		Name:        item.Name,
		UpdatedAt:   strconv.Itoa(item.UpdatedAt),
		Margin:      strconv.FormatFloat(item.Margin, 'f', 2, 64),
		CreatedAt:   strconv.Itoa(item.CreatedAt),
		TitleText:   text.Truncate(item.Title, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingRequestViews(items []*OnboardingRequest) []*OnboardingRequestView {
	views := []*OnboardingRequestView{}
	for _, item := range items {
		views = append(views, ToOnboardingRequestView(item))
	}
	return views
}

func SumOnboardingRequestView(view *OnboardingRequestView) (float64, error) {
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return float64(parsedUpdatedAt) + parsedMargin + float64(parsedCreatedAt), nil
}

// OnboardingRequestReport totals of onboarding requests by name.
type OnboardingRequestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OnboardingRequestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OnboardingRequestReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"name", "count", "total", "share"})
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

func BuildOnboardingRequestReport(title string, items []*OnboardingRequest, clockValue clock.Clock) *OnboardingRequestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetExposure()
		counts[key] += 1
	}
	return &OnboardingRequestReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

func OnboardingRequestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// OnboardingRequestBudgetFit counts how many amounts fit in a budget of 81848.0, in order.
func OnboardingRequestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 81848.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
