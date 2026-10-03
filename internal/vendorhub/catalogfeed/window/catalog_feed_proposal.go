package window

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

// CatalogFeedProposalStatus where a catalog feed proposal is in its life cycle.
type CatalogFeedProposalStatus string

const (
	CatalogFeedProposalStatusPlanned    CatalogFeedProposalStatus = "planned"
	CatalogFeedProposalStatusScheduled  CatalogFeedProposalStatus = "scheduled"
	CatalogFeedProposalStatusInProgress CatalogFeedProposalStatus = "in_progress"
	CatalogFeedProposalStatusCompleted  CatalogFeedProposalStatus = "completed"
	CatalogFeedProposalStatusCancelled  CatalogFeedProposalStatus = "cancelled"
)

// CatalogFeedProposal is the record of a catalog feed proposal and its current status.
type CatalogFeedProposal struct {
	Code         string
	Title        string
	Name         string
	ReorderPoint int
	Region       string
	Country      string
	Locale       string
	Sequence     int
	Status       CatalogFeedProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedProposal) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedProposalStatusCancelled:
		return true
	}
	return false
}

func (c *CatalogFeedProposal) CanMoveTo(next CatalogFeedProposalStatus) bool {
	switch c.Status {
	case CatalogFeedProposalStatusPlanned:
		switch next {
		case CatalogFeedProposalStatusScheduled, CatalogFeedProposalStatusCompleted:
			return true
		}
		return false
	case CatalogFeedProposalStatusScheduled:
		switch next {
		case CatalogFeedProposalStatusCompleted:
			return true
		}
		return false
	case CatalogFeedProposalStatusInProgress:
		return next == CatalogFeedProposalStatusCompleted
	case CatalogFeedProposalStatusCompleted:
		switch next {
		case CatalogFeedProposalStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedProposal) MoveTo(next CatalogFeedProposalStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed proposal %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedProposal) Label() string {
	return fmt.Sprintf("%v: %v", c.Code, c.Title)
}

func (c *CatalogFeedProposal) AdjustedExposure() float64 {
	return math.Round(float64(c.Sequence)*float64(c.ReorderPoint)*100) / 100
}

func (c *CatalogFeedProposal) Copy() *CatalogFeedProposal {
	return &CatalogFeedProposal{
		Code:         c.Code,
		Title:        c.Title,
		Name:         c.Name,
		ReorderPoint: c.ReorderPoint,
		Region:       c.Region,
		Country:      c.Country,
		Locale:       c.Locale,
		Sequence:     c.Sequence,
		Status:       c.Status,
	}
}

func (c *CatalogFeedProposal) GroupKey() string {
	return text.Normalize(c.Region)
}

// NewCatalogFeedProposal starts a catalog feed proposal in status planned.
func NewCatalogFeedProposal(code string, title string) *CatalogFeedProposal {
	return &CatalogFeedProposal{
		Code:         code,
		Title:        title,
		Name:         "",
		ReorderPoint: 0,
		Region:       "",
		Country:      "",
		Locale:       "",
		Sequence:     0,
		Status:       CatalogFeedProposalStatusPlanned,
	}
}

// CatalogFeedProposalRule is a rule a catalog feed proposal must pass. Check returns its problems, or none.
type CatalogFeedProposalRule interface {
	Check(item *CatalogFeedProposal) []string
}

type CatalogFeedProposalRegionLengthRule struct {
	MaxLength int
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalRegionLengthRule)(nil)

func (c *CatalogFeedProposalRegionLengthRule) Check(item *CatalogFeedProposal) []string {
	size := len(item.Region)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("region is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedProposalAllowedCodeRule struct {
	Allowed []string
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalAllowedCodeRule)(nil)

func (c *CatalogFeedProposalAllowedCodeRule) Check(item *CatalogFeedProposal) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is missing", item.Code)}
	}
	return []string{}
}

type CatalogFeedProposalRequiredNameRule struct {
	Message string
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalRequiredNameRule)(nil)

func (c *CatalogFeedProposalRequiredNameRule) Check(item *CatalogFeedProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedProposalCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalCodeLengthRule)(nil)

func (c *CatalogFeedProposalCodeLengthRule) Check(item *CatalogFeedProposal) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedProposalRequiredTitleRule struct {
	Message string
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalRequiredTitleRule)(nil)

func (c *CatalogFeedProposalRequiredTitleRule) Check(item *CatalogFeedProposal) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedProposalRequiredRegionRule struct {
	Message string
}

var _ CatalogFeedProposalRule = (*CatalogFeedProposalRequiredRegionRule)(nil)

func (c *CatalogFeedProposalRequiredRegionRule) Check(item *CatalogFeedProposal) []string {
	if strings.TrimSpace(item.Region) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedProposalValidator runs every rule of a catalog feed proposal.
type CatalogFeedProposalValidator struct {
	Rules []CatalogFeedProposalRule
}

func (c *CatalogFeedProposalValidator) Validate(item *CatalogFeedProposal) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedProposalValidator) RequireValid(item *CatalogFeedProposal) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedProposalValidator) ValidateAll(items []*CatalogFeedProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedProposalValidator() *CatalogFeedProposalValidator {
	return &CatalogFeedProposalValidator{
		Rules: []CatalogFeedProposalRule{
			&CatalogFeedProposalRegionLengthRule{MaxLength: 120},
			&CatalogFeedProposalAllowedCodeRule{Allowed: []string{}},
			&CatalogFeedProposalRequiredNameRule{Message: "catalog feed proposal needs an entry"},
			&CatalogFeedProposalCodeLengthRule{MaxLength: 32},
			&CatalogFeedProposalRequiredTitleRule{Message: "catalog feed proposal needs this field"},
			&CatalogFeedProposalRequiredRegionRule{Message: "catalog feed proposal needs a value"},
		},
	}
}

// CatalogFeedProposalStore keeps catalog feed proposals by code.
type CatalogFeedProposalStore interface {
	Find(code string) (*CatalogFeedProposal, bool)
	Save(item *CatalogFeedProposal)
	Remove(code string) bool
	List() []*CatalogFeedProposal
}

// MemoryCatalogFeedProposalStore keeps records in memory, in the order they were first saved.
type MemoryCatalogFeedProposalStore struct {
	Items map[string]*CatalogFeedProposal
	Order []string
}

var _ CatalogFeedProposalStore = (*MemoryCatalogFeedProposalStore)(nil)

func (m *MemoryCatalogFeedProposalStore) Find(code string) (*CatalogFeedProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCatalogFeedProposalStore) Save(item *CatalogFeedProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCatalogFeedProposalStore) Remove(code string) bool {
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

func (m *MemoryCatalogFeedProposalStore) List() []*CatalogFeedProposal {
	out := []*CatalogFeedProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCatalogFeedProposalStore() CatalogFeedProposalStore {
	return &MemoryCatalogFeedProposalStore{Items: map[string]*CatalogFeedProposal{}, Order: []string{}}
}

// CachedCatalogFeedProposalStore serves reads from a short-lived cache in front of another store.
type CachedCatalogFeedProposalStore struct {
	Inner  CatalogFeedProposalStore
	Cache  *cache.TTLCache[*CatalogFeedProposal]
	Hits   int
	Misses int
}

var _ CatalogFeedProposalStore = (*CachedCatalogFeedProposalStore)(nil)

func (c *CachedCatalogFeedProposalStore) Find(code string) (*CatalogFeedProposal, bool) {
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

func (c *CachedCatalogFeedProposalStore) Save(item *CatalogFeedProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCatalogFeedProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCatalogFeedProposalStore) List() []*CatalogFeedProposal {
	return c.Inner.List()
}

func NewCachedCatalogFeedProposalStore(inner CatalogFeedProposalStore, ttl int, clockValue clock.Clock) CatalogFeedProposalStore {
	return &CachedCatalogFeedProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CatalogFeedProposal](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CatalogFeedProposalQuery selects catalog feed proposals. Empty fields match all.
type CatalogFeedProposalQuery struct {
	Region      string
	MinSequence int
	Statuses    []string
	Limit       int
}

func (c *CatalogFeedProposalQuery) Matches(item *CatalogFeedProposal) bool {
	if c.Region != "" && text.Normalize(item.Region) != text.Normalize(c.Region) {
		return false
	}
	if item.Sequence < c.MinSequence {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CatalogFeedProposalQuery) Apply(items []*CatalogFeedProposal) []*CatalogFeedProposal {
	matched := collections.Filter(items, func(candidate *CatalogFeedProposal) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCatalogFeedProposals(store CatalogFeedProposalStore, query *CatalogFeedProposalQuery) []*CatalogFeedProposal {
	return query.Apply(store.List())
}

// CatalogFeedProposalModifier is one step of the catalog feed proposal calculation.
type CatalogFeedProposalModifier interface {
	Describe() string
	Adjust(item *CatalogFeedProposal, value float64) float64
}

type TieredCatalogFeedProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ CatalogFeedProposalModifier = (*TieredCatalogFeedProposalAdjuster)(nil)

func (tcfpa *TieredCatalogFeedProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcfpa.Bounds))
}

func (tcfpa *TieredCatalogFeedProposalAdjuster) Adjust(item *CatalogFeedProposal, value float64) float64 {
	for index := range len(tcfpa.Bounds) {
		if value <= tcfpa.Bounds[index] && index < len(tcfpa.Rates) {
			return value * tcfpa.Rates[index]
		}
	}
	return value
}

type RoundingCatalogFeedProposalAdjuster struct {
	Step float64
}

var _ CatalogFeedProposalModifier = (*RoundingCatalogFeedProposalAdjuster)(nil)

func (r *RoundingCatalogFeedProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingCatalogFeedProposalAdjuster) Adjust(item *CatalogFeedProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type PercentCatalogFeedProposalAdjuster struct {
	Percent float64
}

var _ CatalogFeedProposalModifier = (*PercentCatalogFeedProposalAdjuster)(nil)

func (p *PercentCatalogFeedProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentCatalogFeedProposalAdjuster) Adjust(item *CatalogFeedProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CatalogFeedProposalReorderPointOffsetAdjuster struct {
	Weight float64
}

var _ CatalogFeedProposalModifier = (*CatalogFeedProposalReorderPointOffsetAdjuster)(nil)

func (c *CatalogFeedProposalReorderPointOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus reorder point times %v", c.Weight)
}

func (c *CatalogFeedProposalReorderPointOffsetAdjuster) Adjust(item *CatalogFeedProposal, value float64) float64 {
	return value + float64(item.ReorderPoint)*c.Weight
}

type RegionCatalogFeedProposalAdjuster struct {
	Factors map[string]float64
}

var _ CatalogFeedProposalModifier = (*RegionCatalogFeedProposalAdjuster)(nil)

func (r *RegionCatalogFeedProposalAdjuster) Describe() string {
	return "by region"
}

func (r *RegionCatalogFeedProposalAdjuster) Adjust(item *CatalogFeedProposal, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// CatalogFeedProposalEngine runs the catalog feed proposal steps in order and keeps a trace of each.
type CatalogFeedProposalEngine struct {
	Steps   []CatalogFeedProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CatalogFeedProposalEngine) Run(item *CatalogFeedProposal) float64 {
	current := item.AdjustedExposure()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CatalogFeedProposalEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CatalogFeedProposalEngine) EvaluateAll(items []*CatalogFeedProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCatalogFeedProposalEngine() *CatalogFeedProposalEngine {
	return &CatalogFeedProposalEngine{
		Steps: []CatalogFeedProposalModifier{
			&TieredCatalogFeedProposalAdjuster{
				Bounds: []float64{2544.0, 5426.0, 9824.0},
				Rates:  []float64{0.81, 1.1, 0.95},
			},
			&RoundingCatalogFeedProposalAdjuster{Step: 0.25},
			&PercentCatalogFeedProposalAdjuster{Percent: 5.7},
			&CatalogFeedProposalReorderPointOffsetAdjuster{Weight: 0.83},
			&RegionCatalogFeedProposalAdjuster{Factors: map[string]float64{"south": 0.84}},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 60875.6,
	}
}

// CatalogFeedProposalReport totals of catalog feed proposals by region.
type CatalogFeedProposalReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CatalogFeedProposalReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CatalogFeedProposalReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"region", "count", "total", "share"})
	grand := 0.0
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		grand += total
	}
	for _, key := range slices.Sorted(maps.Keys(c.Totals)) {
		total := c.Totals[key]
		if err := tableValue.AddRow([]string{
			key,
			strconv.Itoa(c.Counts[key]),
			strconv.FormatFloat(total, 'f', 2, 64),
			fmt.Sprintf("%v%%", numbers.Percent(total, grand)),
		}); err != nil {
			continue
		}
	}
	return tableValue.Render()
}

func BuildCatalogFeedProposalReport(title string, items []*CatalogFeedProposal, clockValue clock.Clock) *CatalogFeedProposalReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedExposure()
		counts[key] += 1
	}
	return &CatalogFeedProposalReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CatalogFeedProposalCoordinator moves catalog feed proposals through their life cycle and keeps a journal of
// what it did.
type CatalogFeedProposalCoordinator struct {
	Store     CatalogFeedProposalStore
	Validator *CatalogFeedProposalValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CatalogFeedProposalEngine
}

func (c *CatalogFeedProposalCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CatalogFeedProposalCoordinator) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed proposal %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CatalogFeedProposalStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CatalogFeedProposalCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("catalog feed proposal %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CatalogFeedProposalStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CatalogFeedProposalCoordinator) Evaluate(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("catalog feed proposal %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CatalogFeedProposalCoordinator) Scan(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := c.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		c.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewCatalogFeedProposalCoordinator(store CatalogFeedProposalStore, clockValue clock.Clock) *CatalogFeedProposalCoordinator {
	return &CatalogFeedProposalCoordinator{
		Store:     store,
		Validator: DefaultCatalogFeedProposalValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCatalogFeedProposalEngine(),
	}
}

func CatalogFeedProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func CatalogFeedProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

// NormalizeCatalogFeedProposalCode puts a catalog feed proposal code in its canonical CFP- form.
func NormalizeCatalogFeedProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CFP-") {
		return clean
	}
	return fmt.Sprintf("CFP-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CatalogFeedProposalBudgetFit counts how many amounts fit in a budget of 71922.0, in order.
func CatalogFeedProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 71922.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
