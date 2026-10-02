package planogramsummary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramVarianceStatus where a planogram variance is in its life cycle.
type PlanogramVarianceStatus string

const (
	PlanogramVarianceStatusRequested PlanogramVarianceStatus = "requested"
	PlanogramVarianceStatusGranted   PlanogramVarianceStatus = "granted"
	PlanogramVarianceStatusRevoked   PlanogramVarianceStatus = "revoked"
	PlanogramVarianceStatusExpired   PlanogramVarianceStatus = "expired"
)

// PlanogramVariance is a planogram variance as the planogram team keeps it.
type PlanogramVariance struct {
	Code      string
	Title     string
	BatchSize int
	GraceDays int
	Segment   string
	EndsAt    int
	OwnerID   string
	Aisle     string
	VendorID  string
	Status    PlanogramVarianceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramVariance) IsTerminal() bool {
	switch p.Status {
	case PlanogramVarianceStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramVariance) CanMoveTo(next PlanogramVarianceStatus) bool {
	switch p.Status {
	case PlanogramVarianceStatusRequested:
		switch next {
		case PlanogramVarianceStatusGranted, PlanogramVarianceStatusRevoked:
			return true
		}
		return false
	case PlanogramVarianceStatusGranted:
		return next == PlanogramVarianceStatusRevoked || next == PlanogramVarianceStatusExpired
	case PlanogramVarianceStatusRevoked:
		return next == PlanogramVarianceStatusExpired
	}
	return false
}

func (p *PlanogramVariance) MoveTo(next PlanogramVarianceStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram variance %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramVariance) Label() string {
	return fmt.Sprintf("%v (%v)", p.Code, p.Title)
}

func (p *PlanogramVariance) EffectiveExposure() float64 {
	return math.Round(float64(p.BatchSize)*float64(p.GraceDays)*100) / 100
}

func (p *PlanogramVariance) Copy() *PlanogramVariance {
	return &PlanogramVariance{
		Code:      p.Code,
		Title:     p.Title,
		BatchSize: p.BatchSize,
		GraceDays: p.GraceDays,
		Segment:   p.Segment,
		EndsAt:    p.EndsAt,
		OwnerID:   p.OwnerID,
		Aisle:     p.Aisle,
		VendorID:  p.VendorID,
		Status:    p.Status,
	}
}

func (p *PlanogramVariance) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPlanogramVariance starts a planogram variance in status requested.
func NewPlanogramVariance(code string, title string) *PlanogramVariance {
	return &PlanogramVariance{
		Code:      code,
		Title:     title,
		BatchSize: 0,
		GraceDays: 0,
		Segment:   "",
		EndsAt:    0,
		OwnerID:   "",
		Aisle:     "",
		VendorID:  "",
		Status:    PlanogramVarianceStatusRequested,
	}
}

// PlanogramVarianceRule is a rule a planogram variance must pass. Check returns its problems, or none.
type PlanogramVarianceRule interface {
	Check(item *PlanogramVariance) []string
}

type PlanogramVarianceCodeLengthRule struct {
	MaxLength int
}

var _ PlanogramVarianceRule = (*PlanogramVarianceCodeLengthRule)(nil)

func (p *PlanogramVarianceCodeLengthRule) Check(item *PlanogramVariance) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramVarianceOwnerIDLengthRule struct {
	MaxLength int
}

var _ PlanogramVarianceRule = (*PlanogramVarianceOwnerIDLengthRule)(nil)

func (p *PlanogramVarianceOwnerIDLengthRule) Check(item *PlanogramVariance) []string {
	size := len(item.OwnerID)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("owner id is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramVarianceRequiredTitleRule struct {
	Message string
}

var _ PlanogramVarianceRule = (*PlanogramVarianceRequiredTitleRule)(nil)

func (p *PlanogramVarianceRequiredTitleRule) Check(item *PlanogramVariance) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramVarianceEndsAtRangeRule struct {
	Min int
	Max int
}

var _ PlanogramVarianceRule = (*PlanogramVarianceEndsAtRangeRule)(nil)

func (p *PlanogramVarianceEndsAtRangeRule) Check(item *PlanogramVariance) []string {
	value := item.EndsAt
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("ends at %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("ends at %v is above %v", value, p.Max))
	}
	return problems
}

// PlanogramVarianceValidator runs every rule of a planogram variance.
type PlanogramVarianceValidator struct {
	Rules []PlanogramVarianceRule
}

func (p *PlanogramVarianceValidator) Validate(item *PlanogramVariance) []string {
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

func (p *PlanogramVarianceValidator) RequireValid(item *PlanogramVariance) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramVarianceValidator) ValidateAll(items []*PlanogramVariance) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramVarianceValidator() *PlanogramVarianceValidator {
	return &PlanogramVarianceValidator{
		Rules: []PlanogramVarianceRule{
			&PlanogramVarianceCodeLengthRule{MaxLength: 1000},
			&PlanogramVarianceOwnerIDLengthRule{MaxLength: 64},
			&PlanogramVarianceRequiredTitleRule{Message: "planogram variance needs a value"},
			&PlanogramVarianceEndsAtRangeRule{Min: 64, Max: 3600},
		},
	}
}

// PlanogramVarianceStore keeps planogram variances by code.
type PlanogramVarianceStore interface {
	Find(code string) (*PlanogramVariance, bool)
	Save(item *PlanogramVariance)
	Remove(code string) bool
	List() []*PlanogramVariance
}

// MemoryPlanogramVarianceStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramVarianceStore struct {
	Items map[string]*PlanogramVariance
	Order []string
}

var _ PlanogramVarianceStore = (*MemoryPlanogramVarianceStore)(nil)

func (m *MemoryPlanogramVarianceStore) Find(code string) (*PlanogramVariance, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramVarianceStore) Save(item *PlanogramVariance) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramVarianceStore) Remove(code string) bool {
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

func (m *MemoryPlanogramVarianceStore) List() []*PlanogramVariance {
	out := []*PlanogramVariance{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramVarianceStore() PlanogramVarianceStore {
	return &MemoryPlanogramVarianceStore{Items: map[string]*PlanogramVariance{}, Order: []string{}}
}

// CachedPlanogramVarianceStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramVarianceStore struct {
	Inner  PlanogramVarianceStore
	Cache  *cache.TTLCache[*PlanogramVariance]
	Hits   int
	Misses int
}

var _ PlanogramVarianceStore = (*CachedPlanogramVarianceStore)(nil)

func (c *CachedPlanogramVarianceStore) Find(code string) (*PlanogramVariance, bool) {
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

func (c *CachedPlanogramVarianceStore) Save(item *PlanogramVariance) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramVarianceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramVarianceStore) List() []*PlanogramVariance {
	return c.Inner.List()
}

func NewCachedPlanogramVarianceStore(inner PlanogramVarianceStore, ttl int, clockValue clock.Clock) PlanogramVarianceStore {
	return &CachedPlanogramVarianceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramVariance](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramVarianceQuery selects planogram variances. Empty fields match all.
type PlanogramVarianceQuery struct {
	Segment      string
	MinGraceDays int
	Statuses     []string
	Limit        int
}

func (p *PlanogramVarianceQuery) Matches(item *PlanogramVariance) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.GraceDays < p.MinGraceDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramVarianceQuery) Apply(items []*PlanogramVariance) []*PlanogramVariance {
	matched := collections.Filter(items, func(candidate *PlanogramVariance) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramVariances(store PlanogramVarianceStore, query *PlanogramVarianceQuery) []*PlanogramVariance {
	return query.Apply(store.List())
}

// PlanogramVarianceView how screens and exports show a planogram variance.
type PlanogramVarianceView struct {
	Code        string
	Title       string
	BatchSize   string
	GraceDays   string
	SegmentText string
	EndsAt      string
	OwnerID     string
	Aisle       string
	VendorID    string
	StatusLabel string
}

func ToPlanogramVarianceView(item *PlanogramVariance) *PlanogramVarianceView {
	return &PlanogramVarianceView{
		Code:        item.Code,
		Title:       text.Truncate(item.Title, 64),
		BatchSize:   strconv.Itoa(item.BatchSize),
		GraceDays:   strconv.Itoa(item.GraceDays),
		SegmentText: item.Segment,
		EndsAt:      strconv.Itoa(item.EndsAt),
		OwnerID:     item.OwnerID,
		Aisle:       text.Truncate(item.Aisle, 64),
		VendorID:    text.Truncate(item.VendorID, 120),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramVarianceViews(items []*PlanogramVariance) []*PlanogramVarianceView {
	views := []*PlanogramVarianceView{}
	for _, item := range items {
		views = append(views, ToPlanogramVarianceView(item))
	}
	return views
}

func SumPlanogramVarianceView(view *PlanogramVarianceView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedGraceDays, err := strconv.Atoi(view.GraceDays)
	if err != nil {
		return 0, fmt.Errorf("parse grace days: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedGraceDays) + float64(parsedEndsAt), nil
}

// PlanogramVarianceReport totals of planogram variances by segment.
type PlanogramVarianceReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PlanogramVarianceReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PlanogramVarianceReport) Render() string {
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

func BuildPlanogramVarianceReport(title string, items []*PlanogramVariance, clockValue clock.Clock) *PlanogramVarianceReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.EffectiveExposure()
		counts[key] += 1
	}
	return &PlanogramVarianceReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// PlanogramVarianceManager moves planogram variances through their life cycle and keeps a journal of what it
// did.
type PlanogramVarianceManager struct {
	Store     PlanogramVarianceStore
	Validator *PlanogramVarianceValidator
	Clock     clock.Clock
	Journal   []string
}

func (p *PlanogramVarianceManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramVarianceManager) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram variance %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramVarianceStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PlanogramVarianceManager) Finish(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram variance %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramVarianceStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PlanogramVarianceManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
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

func NewPlanogramVarianceManager(store PlanogramVarianceStore, clockValue clock.Clock) *PlanogramVarianceManager {
	return &PlanogramVarianceManager{
		Store:     store,
		Validator: DefaultPlanogramVarianceValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbePlanogramVariance runs the default retry policy against a probe that succeeds late.
func ProbePlanogramVariance() int {
	policy := retry.DefaultPolicy("planogram-variance")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// ClassifyPlanogramVariance names the band a planogram variance score falls in.
func ClassifyPlanogramVariance(score float64) string {
	if score < 29.7 {
		return "minimal"
	}
	if score < 72.2 {
		return "elevated"
	}
	if score < 85.8 {
		return "watch"
	}
	return "medium"
}

// PlanogramVarianceBudgetFit counts how many amounts fit in a budget of 74059.0, in order.
func PlanogramVarianceBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 74059.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergePlanogramVarianceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
