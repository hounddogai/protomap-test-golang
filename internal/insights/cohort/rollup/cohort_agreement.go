package rollup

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

// CohortAgreementStatus where a cohort agreement is in its life cycle.
type CohortAgreementStatus string

const (
	CohortAgreementStatusCreated   CohortAgreementStatus = "created"
	CohortAgreementStatusValidated CohortAgreementStatus = "validated"
	CohortAgreementStatusPublished CohortAgreementStatus = "published"
	CohortAgreementStatusRetired   CohortAgreementStatus = "retired"
)

// CohortAgreement is the record of a cohort agreement and its current status.
type CohortAgreement struct {
	Code     string
	Label    string
	Revision int
	Cost     float64
	Active   bool
	VendorID string
	PackSize int
	Pinned   bool
	Status   CohortAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CohortAgreement) IsTerminal() bool {
	switch c.Status {
	case CohortAgreementStatusRetired:
		return true
	}
	return false
}

func (c *CohortAgreement) CanMoveTo(next CohortAgreementStatus) bool {
	switch c.Status {
	case CohortAgreementStatusCreated:
		switch next {
		case CohortAgreementStatusValidated, CohortAgreementStatusPublished:
			return true
		}
		return false
	case CohortAgreementStatusValidated:
		return next == CohortAgreementStatusPublished || next == CohortAgreementStatusRetired
	case CohortAgreementStatusPublished:
		switch next {
		case CohortAgreementStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CohortAgreement) MoveTo(next CohortAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cohort agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.Revision += 1
	return nil
}

func (c *CohortAgreement) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "cohort agreement", c.Code)
}

func (c *CohortAgreement) EffectiveTotal() float64 {
	return math.Round(float64(c.PackSize)*float64(c.Revision)*100) / 100
}

func (c *CohortAgreement) Copy() *CohortAgreement {
	return &CohortAgreement{
		Code:     c.Code,
		Label:    c.Label,
		Revision: c.Revision,
		Cost:     c.Cost,
		Active:   c.Active,
		VendorID: c.VendorID,
		PackSize: c.PackSize,
		Pinned:   c.Pinned,
		Status:   c.Status,
	}
}

func (c *CohortAgreement) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCohortAgreement starts a cohort agreement in status created.
func NewCohortAgreement(code string, label string) *CohortAgreement {
	return &CohortAgreement{
		Code:     code,
		Label:    label,
		Revision: 0,
		Cost:     0.0,
		Active:   false,
		VendorID: "",
		PackSize: 0,
		Pinned:   false,
		Status:   CohortAgreementStatusCreated,
	}
}

// CohortAgreementRule is a rule a cohort agreement must pass. Check returns its problems, or none.
type CohortAgreementRule interface {
	Check(item *CohortAgreement) []string
}

type CohortAgreementRequiredLabelRule struct {
	Message string
}

var _ CohortAgreementRule = (*CohortAgreementRequiredLabelRule)(nil)

func (c *CohortAgreementRequiredLabelRule) Check(item *CohortAgreement) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CohortAgreementPackSizeRangeRule struct {
	Min int
	Max int
}

var _ CohortAgreementRule = (*CohortAgreementPackSizeRangeRule)(nil)

func (c *CohortAgreementPackSizeRangeRule) Check(item *CohortAgreement) []string {
	value := item.PackSize
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("pack size %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("pack size %v is above %v", value, c.Max))
	}
	return problems
}

type CohortAgreementActiveGuardRule struct {
	Limit int
}

var _ CohortAgreementRule = (*CohortAgreementActiveGuardRule)(nil)

func (c *CohortAgreementActiveGuardRule) Check(item *CohortAgreement) []string {
	if item.Active && item.Revision > c.Limit {
		return []string{fmt.Sprintf("revision %v exceeds %v while active", item.Revision, c.Limit)}
	}
	return []string{}
}

type CohortAgreementRequiredVendorIDRule struct {
	Message string
}

var _ CohortAgreementRule = (*CohortAgreementRequiredVendorIDRule)(nil)

func (c *CohortAgreementRequiredVendorIDRule) Check(item *CohortAgreement) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CohortAgreementValidator runs every rule of a cohort agreement.
type CohortAgreementValidator struct {
	Rules []CohortAgreementRule
}

func (c *CohortAgreementValidator) Validate(item *CohortAgreement) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CohortAgreementValidator) RequireValid(item *CohortAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CohortAgreementValidator) ValidateAll(items []*CohortAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCohortAgreementValidator() *CohortAgreementValidator {
	return &CohortAgreementValidator{
		Rules: []CohortAgreementRule{
			&CohortAgreementRequiredLabelRule{Message: "cohort agreement needs a value"},
			&CohortAgreementPackSizeRangeRule{Min: 32, Max: 255},
			&CohortAgreementActiveGuardRule{Limit: 64},
			&CohortAgreementRequiredVendorIDRule{Message: "cohort agreement needs an entry"},
		},
	}
}

// CohortAgreementStore keeps cohort agreements by code.
type CohortAgreementStore interface {
	Find(code string) (*CohortAgreement, bool)
	Save(item *CohortAgreement)
	Remove(code string) bool
	List() []*CohortAgreement
}

// MemoryCohortAgreementStore keeps records in memory, in the order they were first saved.
type MemoryCohortAgreementStore struct {
	Items map[string]*CohortAgreement
	Order []string
}

var _ CohortAgreementStore = (*MemoryCohortAgreementStore)(nil)

func (m *MemoryCohortAgreementStore) Find(code string) (*CohortAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCohortAgreementStore) Save(item *CohortAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCohortAgreementStore) Remove(code string) bool {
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

func (m *MemoryCohortAgreementStore) List() []*CohortAgreement {
	out := []*CohortAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCohortAgreementStore() CohortAgreementStore {
	return &MemoryCohortAgreementStore{Items: map[string]*CohortAgreement{}, Order: []string{}}
}

// CachedCohortAgreementStore serves reads from a short-lived cache in front of another store.
type CachedCohortAgreementStore struct {
	Inner  CohortAgreementStore
	Cache  *cache.TTLCache[*CohortAgreement]
	Hits   int
	Misses int
}

var _ CohortAgreementStore = (*CachedCohortAgreementStore)(nil)

func (c *CachedCohortAgreementStore) Find(code string) (*CohortAgreement, bool) {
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

func (c *CachedCohortAgreementStore) Save(item *CohortAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCohortAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCohortAgreementStore) List() []*CohortAgreement {
	return c.Inner.List()
}

func NewCachedCohortAgreementStore(inner CohortAgreementStore, ttl int, clockValue clock.Clock) CohortAgreementStore {
	return &CachedCohortAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CohortAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CohortAgreementQuery selects cohort agreements. Empty fields match all.
type CohortAgreementQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (c *CohortAgreementQuery) Matches(item *CohortAgreement) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Cost < c.MinCost {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CohortAgreementQuery) Apply(items []*CohortAgreement) []*CohortAgreement {
	matched := collections.Filter(items, func(candidate *CohortAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCohortAgreements(store CohortAgreementStore, query *CohortAgreementQuery) []*CohortAgreement {
	return query.Apply(store.List())
}

// CohortAgreementStep is one step of the cohort agreement calculation.
type CohortAgreementStep interface {
	Describe() string
	Adjust(item *CohortAgreement, value float64) float64
}

type CapCohortAgreementAdjuster struct {
	Cap float64
}

var _ CohortAgreementStep = (*CapCohortAgreementAdjuster)(nil)

func (c *CapCohortAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapCohortAgreementAdjuster) Adjust(item *CohortAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type CohortAgreementPackSizeOffsetAdjuster struct {
	Weight float64
}

var _ CohortAgreementStep = (*CohortAgreementPackSizeOffsetAdjuster)(nil)

func (c *CohortAgreementPackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", c.Weight)
}

func (c *CohortAgreementPackSizeOffsetAdjuster) Adjust(item *CohortAgreement, value float64) float64 {
	return value + float64(item.PackSize)*c.Weight
}

type MinimumCohortAgreementAdjuster struct {
	Minimum float64
}

var _ CohortAgreementStep = (*MinimumCohortAgreementAdjuster)(nil)

func (m *MinimumCohortAgreementAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumCohortAgreementAdjuster) Adjust(item *CohortAgreement, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// CohortAgreementEngine runs the cohort agreement steps in order and keeps a trace of each.
type CohortAgreementEngine struct {
	Steps   []CohortAgreementStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *CohortAgreementEngine) Run(item *CohortAgreement) float64 {
	current := item.EffectiveTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *CohortAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *CohortAgreementEngine) EvaluateAll(items []*CohortAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultCohortAgreementEngine() *CohortAgreementEngine {
	return &CohortAgreementEngine{
		Steps: []CohortAgreementStep{
			&CapCohortAgreementAdjuster{Cap: 9164.0},
			&CohortAgreementPackSizeOffsetAdjuster{Weight: 0.41},
			&MinimumCohortAgreementAdjuster{Minimum: 41.9},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 65922.3,
	}
}

// CohortAgreementView how screens and exports show a cohort agreement.
type CohortAgreementView struct {
	Code         string
	LabelText    string
	RevisionText string
	Cost         string
	ActiveText   string
	VendorIDText string
	PackSize     string
	Pinned       string
	StatusLabel  string
}

func ToCohortAgreementView(item *CohortAgreement) *CohortAgreementView {
	return &CohortAgreementView{
		Code:         text.Truncate(item.Code, 120),
		LabelText:    item.Label,
		RevisionText: strconv.Itoa(item.Revision),
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		ActiveText:   fmt.Sprintf("%v", item.Active),
		VendorIDText: item.VendorID,
		PackSize:     strconv.Itoa(item.PackSize),
		Pinned:       fmt.Sprintf("%v", item.Pinned),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToCohortAgreementViews(items []*CohortAgreement) []*CohortAgreementView {
	views := []*CohortAgreementView{}
	for _, item := range items {
		views = append(views, ToCohortAgreementView(item))
	}
	return views
}

func SumCohortAgreementView(view *CohortAgreementView) (float64, error) {
	parsedRevision, err := strconv.Atoi(view.RevisionText)
	if err != nil {
		return 0, fmt.Errorf("parse revision: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedPackSize, err := strconv.Atoi(view.PackSize)
	if err != nil {
		return 0, fmt.Errorf("parse pack size: %w", err)
	}
	return float64(parsedRevision) + parsedCost + float64(parsedPackSize), nil
}

// CohortAgreementReport totals of cohort agreements by label.
type CohortAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CohortAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CohortAgreementReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"label", "count", "total", "share"})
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

func BuildCohortAgreementReport(title string, items []*CohortAgreement, clockValue clock.Clock) *CohortAgreementReport {
	groups := collections.GroupBy(items, func(entry *CohortAgreement) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CohortAgreement) float64 { return entry.EffectiveTotal() })*100) / 100
		counts[key] = len(members)
	}
	return &CohortAgreementReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// CohortAgreementCoordinator moves cohort agreements through their life cycle and keeps a journal of what it
// did.
type CohortAgreementCoordinator struct {
	Store     CohortAgreementStore
	Validator *CohortAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *CohortAgreementEngine
}

func (c *CohortAgreementCoordinator) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CohortAgreementCoordinator) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort agreement %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CohortAgreementStatusValidated); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is validated", code))
	return nil
}

func (c *CohortAgreementCoordinator) Settle(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cohort agreement %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CohortAgreementStatusRetired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is retired: %v", code, reason))
	return nil
}

func (c *CohortAgreementCoordinator) Quote(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("cohort agreement %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *CohortAgreementCoordinator) Sweep(cutoff int) int {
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

func NewCohortAgreementCoordinator(store CohortAgreementStore, clockValue clock.Clock) *CohortAgreementCoordinator {
	return &CohortAgreementCoordinator{
		Store:     store,
		Validator: DefaultCohortAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultCohortAgreementEngine(),
	}
}

// CohortAgreementBudgetFit counts how many amounts fit in a budget of 8278.0, in order.
func CohortAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 8278.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CohortAgreementWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 2.31
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
