package baseline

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

// PendingFeeProfileStatus where a pending fee profile is in its life cycle.
type PendingFeeProfileStatus string

const (
	PendingFeeProfileStatusIdle     PendingFeeProfileStatus = "idle"
	PendingFeeProfileStatusWarming  PendingFeeProfileStatus = "warming"
	PendingFeeProfileStatusReady    PendingFeeProfileStatus = "ready"
	PendingFeeProfileStatusDraining PendingFeeProfileStatus = "draining"
	PendingFeeProfileStatusStopped  PendingFeeProfileStatus = "stopped"
)

// PendingFeeProfile is one pending fee profile, with what the planners need to act on it.
type PendingFeeProfile struct {
	Code      string
	Name      string
	SKU       string
	Segment   string
	Rate      float64
	Label     string
	Budget    float64
	UpdatedAt int
	UnitPrice float64
	StartsAt  int
	Checksum  string
	Status    PendingFeeProfileStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingFeeProfile) IsTerminal() bool {
	switch p.Status {
	case PendingFeeProfileStatusStopped:
		return true
	}
	return false
}

func (p *PendingFeeProfile) CanMoveTo(next PendingFeeProfileStatus) bool {
	switch p.Status {
	case PendingFeeProfileStatusIdle:
		switch next {
		case PendingFeeProfileStatusStopped:
			return true
		}
		return false
	case PendingFeeProfileStatusWarming:
		return next == PendingFeeProfileStatusReady
	case PendingFeeProfileStatusReady:
		return next == PendingFeeProfileStatusStopped
	case PendingFeeProfileStatusDraining:
		return next == PendingFeeProfileStatusStopped
	}
	return false
}

func (p *PendingFeeProfile) MoveTo(next PendingFeeProfileStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending fee profile %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.UpdatedAt = int(time.Now().Unix())
	return nil
}

func (p *PendingFeeProfile) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PendingFeeProfile) WeightedLoad() float64 {
	return math.Round((float64(p.UpdatedAt)+p.UnitPrice)*100) / 100
}

func (p *PendingFeeProfile) Copy() *PendingFeeProfile {
	return &PendingFeeProfile{
		Code:      p.Code,
		Name:      p.Name,
		SKU:       p.SKU,
		Segment:   p.Segment,
		Rate:      p.Rate,
		Label:     p.Label,
		Budget:    p.Budget,
		UpdatedAt: p.UpdatedAt,
		UnitPrice: p.UnitPrice,
		StartsAt:  p.StartsAt,
		Checksum:  p.Checksum,
		Status:    p.Status,
	}
}

func (p *PendingFeeProfile) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPendingFeeProfile starts a pending fee profile in status idle.
func NewPendingFeeProfile(code string, name string) *PendingFeeProfile {
	return &PendingFeeProfile{
		Code:      code,
		Name:      name,
		SKU:       "",
		Segment:   "",
		Rate:      0.0,
		Label:     "",
		Budget:    0.0,
		UpdatedAt: 0,
		UnitPrice: 0.0,
		StartsAt:  0,
		Checksum:  "",
		Status:    PendingFeeProfileStatusIdle,
	}
}

// PendingFeeProfileRule is a rule a pending fee profile must pass. Check returns its problems, or none.
type PendingFeeProfileRule interface {
	Check(item *PendingFeeProfile) []string
}

type PendingFeeProfileRequiredSegmentRule struct {
	Message string
}

var _ PendingFeeProfileRule = (*PendingFeeProfileRequiredSegmentRule)(nil)

func (p *PendingFeeProfileRequiredSegmentRule) Check(item *PendingFeeProfile) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingFeeProfileNameLengthRule struct {
	MaxLength int
}

var _ PendingFeeProfileRule = (*PendingFeeProfileNameLengthRule)(nil)

func (p *PendingFeeProfileNameLengthRule) Check(item *PendingFeeProfile) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingFeeProfileCodePrefixRule struct {
	Prefix string
}

var _ PendingFeeProfileRule = (*PendingFeeProfileCodePrefixRule)(nil)

func (p *PendingFeeProfileCodePrefixRule) Check(item *PendingFeeProfile) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PendingFeeProfileValidator runs every rule of a pending fee profile.
type PendingFeeProfileValidator struct {
	Rules []PendingFeeProfileRule
}

func (p *PendingFeeProfileValidator) Validate(item *PendingFeeProfile) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PendingFeeProfileValidator) RequireValid(item *PendingFeeProfile) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingFeeProfileValidator) ValidateAll(items []*PendingFeeProfile) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingFeeProfileValidator() *PendingFeeProfileValidator {
	return &PendingFeeProfileValidator{
		Rules: []PendingFeeProfileRule{
			&PendingFeeProfileRequiredSegmentRule{Message: "pending fee profile needs this field"},
			&PendingFeeProfileNameLengthRule{MaxLength: 16},
			&PendingFeeProfileCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// PendingFeeProfileStore keeps pending fee profiles by code.
type PendingFeeProfileStore interface {
	Find(code string) (*PendingFeeProfile, bool)
	Save(item *PendingFeeProfile)
	Remove(code string) bool
	List() []*PendingFeeProfile
}

// MemoryPendingFeeProfileStore keeps records in memory, in the order they were first saved.
type MemoryPendingFeeProfileStore struct {
	Items map[string]*PendingFeeProfile
	Order []string
}

var _ PendingFeeProfileStore = (*MemoryPendingFeeProfileStore)(nil)

func (m *MemoryPendingFeeProfileStore) Find(code string) (*PendingFeeProfile, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingFeeProfileStore) Save(item *PendingFeeProfile) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingFeeProfileStore) Remove(code string) bool {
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

func (m *MemoryPendingFeeProfileStore) List() []*PendingFeeProfile {
	out := []*PendingFeeProfile{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingFeeProfileStore() PendingFeeProfileStore {
	return &MemoryPendingFeeProfileStore{Items: map[string]*PendingFeeProfile{}, Order: []string{}}
}

// CachedPendingFeeProfileStore serves reads from a short-lived cache in front of another store.
type CachedPendingFeeProfileStore struct {
	Inner  PendingFeeProfileStore
	Cache  *cache.TTLCache[*PendingFeeProfile]
	Hits   int
	Misses int
}

var _ PendingFeeProfileStore = (*CachedPendingFeeProfileStore)(nil)

func (c *CachedPendingFeeProfileStore) Find(code string) (*PendingFeeProfile, bool) {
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

func (c *CachedPendingFeeProfileStore) Save(item *PendingFeeProfile) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingFeeProfileStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingFeeProfileStore) List() []*PendingFeeProfile {
	return c.Inner.List()
}

func NewCachedPendingFeeProfileStore(inner PendingFeeProfileStore, ttl int, clockValue clock.Clock) PendingFeeProfileStore {
	return &CachedPendingFeeProfileStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingFeeProfile](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingFeeProfileQuery selects pending fee profiles. Empty fields match all.
type PendingFeeProfileQuery struct {
	Segment     string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (p *PendingFeeProfileQuery) Matches(item *PendingFeeProfile) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.StartsAt < p.MinStartsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingFeeProfileQuery) Apply(items []*PendingFeeProfile) []*PendingFeeProfile {
	matched := collections.Filter(items, func(candidate *PendingFeeProfile) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingFeeProfiles(store PendingFeeProfileStore, query *PendingFeeProfileQuery) []*PendingFeeProfile {
	return query.Apply(store.List())
}

// PendingFeeProfileFactor is one step of the pending fee profile calculation.
type PendingFeeProfileFactor interface {
	Describe() string
	Adjust(item *PendingFeeProfile, value float64) float64
}

type PercentPendingFeeProfileAdjuster struct {
	Percent float64
}

var _ PendingFeeProfileFactor = (*PercentPendingFeeProfileAdjuster)(nil)

func (p *PercentPendingFeeProfileAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentPendingFeeProfileAdjuster) Adjust(item *PendingFeeProfile, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type PendingFeeProfileBudgetOffsetAdjuster struct {
	Weight float64
}

var _ PendingFeeProfileFactor = (*PendingFeeProfileBudgetOffsetAdjuster)(nil)

func (p *PendingFeeProfileBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", p.Weight)
}

func (p *PendingFeeProfileBudgetOffsetAdjuster) Adjust(item *PendingFeeProfile, value float64) float64 {
	return value + item.Budget*p.Weight
}

type SegmentPendingFeeProfileAdjuster struct {
	Factors map[string]float64
}

var _ PendingFeeProfileFactor = (*SegmentPendingFeeProfileAdjuster)(nil)

func (s *SegmentPendingFeeProfileAdjuster) Describe() string {
	return "by segment"
}

func (s *SegmentPendingFeeProfileAdjuster) Adjust(item *PendingFeeProfile, value float64) float64 {
	factor, ok := s.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// PendingFeeProfileEngine runs the pending fee profile steps in order and keeps a trace of each.
type PendingFeeProfileEngine struct {
	Steps   []PendingFeeProfileFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingFeeProfileEngine) Compute(item *PendingFeeProfile) float64 {
	current := item.WeightedLoad()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PendingFeeProfileEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingFeeProfileEngine) EvaluateAll(items []*PendingFeeProfile) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingFeeProfileEngine() *PendingFeeProfileEngine {
	return &PendingFeeProfileEngine{
		Steps: []PendingFeeProfileFactor{
			&PercentPendingFeeProfileAdjuster{Percent: -10.0},
			&PendingFeeProfileBudgetOffsetAdjuster{Weight: 0.18},
			&SegmentPendingFeeProfileAdjuster{
				Factors: map[string]float64{"central": 0.94, "south": 0.94, "retail": 0.82},
			},
		},
		Trace:   []string{},
		Floor:   3.3,
		Ceiling: 8464.9,
	}
}

// PendingFeeProfileView how screens and exports show a pending fee profile.
type PendingFeeProfileView struct {
	Code          string
	NameText      string
	SKU           string
	Segment       string
	Rate          string
	Label         string
	Budget        string
	UpdatedAt     string
	UnitPriceText string
	StartsAtText  string
	Checksum      string
	StatusLabel   string
}

func ToPendingFeeProfileView(item *PendingFeeProfile) *PendingFeeProfileView {
	return &PendingFeeProfileView{
		Code:          item.Code,
		NameText:      text.Truncate(item.Name, 40),
		SKU:           text.Truncate(item.SKU, 120),
		Segment:       item.Segment,
		Rate:          strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Label:         item.Label,
		Budget:        strconv.FormatFloat(item.Budget, 'f', 2, 64),
		UpdatedAt:     strconv.Itoa(item.UpdatedAt),
		UnitPriceText: strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StartsAtText:  strconv.Itoa(item.StartsAt),
		Checksum:      text.Truncate(item.Checksum, 40),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPendingFeeProfileViews(items []*PendingFeeProfile) []*PendingFeeProfileView {
	views := []*PendingFeeProfileView{}
	for _, item := range items {
		views = append(views, ToPendingFeeProfileView(item))
	}
	return views
}

func SumPendingFeeProfileView(view *PendingFeeProfileView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedUpdatedAt, err := strconv.Atoi(view.UpdatedAt)
	if err != nil {
		return 0, fmt.Errorf("parse updated at: %w", err)
	}
	return parsedRate + parsedBudget + float64(parsedUpdatedAt), nil
}

// PendingFeeProfileReport totals of pending fee profiles by segment.
type PendingFeeProfileReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PendingFeeProfileReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PendingFeeProfileReport) Render() string {
	tableValue := table.NewTable(p.Title, []string{"segment", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(p.Totals)) {
		total := p.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(p.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildPendingFeeProfileReport(title string, items []*PendingFeeProfile, clockValue clock.Clock) *PendingFeeProfileReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.WeightedLoad()
		counts[key] += 1
	}
	return &PendingFeeProfileReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PendingFeeProfileCoordinator moves pending fee profiles through their life cycle and keeps a journal of
// what it did.
type PendingFeeProfileCoordinator struct {
	Store     PendingFeeProfileStore
	Validator *PendingFeeProfileValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingFeeProfileEngine
}

func (p *PendingFeeProfileCoordinator) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingFeeProfileCoordinator) Start(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending fee profile %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingFeeProfileStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PendingFeeProfileCoordinator) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending fee profile %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingFeeProfileStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PendingFeeProfileCoordinator) Quote(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending fee profile %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingFeeProfileCoordinator) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.UpdatedAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPendingFeeProfileCoordinator(store PendingFeeProfileStore, clockValue clock.Clock) *PendingFeeProfileCoordinator {
	return &PendingFeeProfileCoordinator{
		Store:     store,
		Validator: DefaultPendingFeeProfileValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingFeeProfileEngine(),
	}
}

// PendingFeeProfileBudgetFit counts how many amounts fit in a budget of 15669.0, in order.
func PendingFeeProfileBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15669.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func PendingFeeProfileWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.58
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func PendingFeeProfileBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}

func PendingFeeProfileSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
