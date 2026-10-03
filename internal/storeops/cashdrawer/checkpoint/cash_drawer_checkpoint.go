// Package checkpoint holds the cash drawer checkpoint records of storeops's cash drawer work, and the rules,
// stores, and calculations around them.
package checkpoint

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

// CashDrawerCheckpointStatus where a cash drawer checkpoint is in its life cycle.
type CashDrawerCheckpointStatus string

const (
	CashDrawerCheckpointStatusPlanned    CashDrawerCheckpointStatus = "planned"
	CashDrawerCheckpointStatusScheduled  CashDrawerCheckpointStatus = "scheduled"
	CashDrawerCheckpointStatusInProgress CashDrawerCheckpointStatus = "in_progress"
	CashDrawerCheckpointStatusCompleted  CashDrawerCheckpointStatus = "completed"
	CashDrawerCheckpointStatusCancelled  CashDrawerCheckpointStatus = "cancelled"
)

// CashDrawerCheckpoint is one cash drawer checkpoint, with what the planners need to act on it.
type CashDrawerCheckpoint struct {
	Code        string
	Label       string
	ExternalRef string
	Rate        float64
	Cost        float64
	Amount      float64
	Status      CashDrawerCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CashDrawerCheckpoint) IsTerminal() bool {
	switch c.Status {
	case CashDrawerCheckpointStatusCancelled:
		return true
	}
	return false
}

func (c *CashDrawerCheckpoint) CanMoveTo(next CashDrawerCheckpointStatus) bool {
	switch c.Status {
	case CashDrawerCheckpointStatusPlanned:
		return next == CashDrawerCheckpointStatusCompleted
	case CashDrawerCheckpointStatusScheduled:
		return next == CashDrawerCheckpointStatusInProgress
	case CashDrawerCheckpointStatusInProgress:
		return next == CashDrawerCheckpointStatusCancelled
	case CashDrawerCheckpointStatusCompleted:
		switch next {
		case CashDrawerCheckpointStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (c *CashDrawerCheckpoint) MoveTo(next CashDrawerCheckpointStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("cash drawer checkpoint %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CashDrawerCheckpoint) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", c.Code, c.Label)
}

func (c *CashDrawerCheckpoint) EffectiveValue() float64 {
	return math.Round(c.Cost*c.Rate*100) / 100
}

func (c *CashDrawerCheckpoint) Copy() *CashDrawerCheckpoint {
	return &CashDrawerCheckpoint{
		Code:        c.Code,
		Label:       c.Label,
		ExternalRef: c.ExternalRef,
		Rate:        c.Rate,
		Cost:        c.Cost,
		Amount:      c.Amount,
		Status:      c.Status,
	}
}

func (c *CashDrawerCheckpoint) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCashDrawerCheckpoint starts a cash drawer checkpoint in status planned.
func NewCashDrawerCheckpoint(code string, label string) *CashDrawerCheckpoint {
	return &CashDrawerCheckpoint{
		Code:        code,
		Label:       label,
		ExternalRef: "",
		Rate:        0.0,
		Cost:        0.0,
		Amount:      0.0,
		Status:      CashDrawerCheckpointStatusPlanned,
	}
}

// CashDrawerCheckpointRule is a rule a cash drawer checkpoint must pass. Check returns its problems, or none.
type CashDrawerCheckpointRule interface {
	Check(item *CashDrawerCheckpoint) []string
}

type CashDrawerCheckpointAllowedCodeRule struct {
	Allowed []string
}

var _ CashDrawerCheckpointRule = (*CashDrawerCheckpointAllowedCodeRule)(nil)

func (c *CashDrawerCheckpointAllowedCodeRule) Check(item *CashDrawerCheckpoint) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is unknown", item.Code)}
	}
	return []string{}
}

type CashDrawerCheckpointRateRangeRule struct {
	Min float64
	Max float64
}

var _ CashDrawerCheckpointRule = (*CashDrawerCheckpointRateRangeRule)(nil)

func (c *CashDrawerCheckpointRateRangeRule) Check(item *CashDrawerCheckpoint) []string {
	value := item.Rate
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("rate %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type CashDrawerCheckpointRequiredExternalRefRule struct {
	Message string
}

var _ CashDrawerCheckpointRule = (*CashDrawerCheckpointRequiredExternalRefRule)(nil)

func (c *CashDrawerCheckpointRequiredExternalRefRule) Check(item *CashDrawerCheckpoint) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CashDrawerCheckpointLabelLengthRule struct {
	MaxLength int
}

var _ CashDrawerCheckpointRule = (*CashDrawerCheckpointLabelLengthRule)(nil)

func (c *CashDrawerCheckpointLabelLengthRule) Check(item *CashDrawerCheckpoint) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CashDrawerCheckpointExternalRefLengthRule struct {
	MaxLength int
}

var _ CashDrawerCheckpointRule = (*CashDrawerCheckpointExternalRefLengthRule)(nil)

func (c *CashDrawerCheckpointExternalRefLengthRule) Check(item *CashDrawerCheckpoint) []string {
	size := len(item.ExternalRef)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

// CashDrawerCheckpointValidator runs every rule of a cash drawer checkpoint.
type CashDrawerCheckpointValidator struct {
	Rules []CashDrawerCheckpointRule
}

func (c *CashDrawerCheckpointValidator) Validate(item *CashDrawerCheckpoint) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CashDrawerCheckpointValidator) RequireValid(item *CashDrawerCheckpoint) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CashDrawerCheckpointValidator) ValidateAll(items []*CashDrawerCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCashDrawerCheckpointValidator() *CashDrawerCheckpointValidator {
	return &CashDrawerCheckpointValidator{
		Rules: []CashDrawerCheckpointRule{
			&CashDrawerCheckpointAllowedCodeRule{Allowed: []string{"strict"}},
			&CashDrawerCheckpointRateRangeRule{Min: 6.0, Max: 4768.1},
			&CashDrawerCheckpointRequiredExternalRefRule{Message: "cash drawer checkpoint needs this field"},
			&CashDrawerCheckpointLabelLengthRule{MaxLength: 16},
			&CashDrawerCheckpointExternalRefLengthRule{MaxLength: 64},
		},
	}
}

// CashDrawerCheckpointStore keeps cash drawer checkpoints by code.
type CashDrawerCheckpointStore interface {
	Find(code string) (*CashDrawerCheckpoint, bool)
	Save(item *CashDrawerCheckpoint)
	Remove(code string) bool
	List() []*CashDrawerCheckpoint
}

// MemoryCashDrawerCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryCashDrawerCheckpointStore struct {
	Items map[string]*CashDrawerCheckpoint
	Order []string
}

var _ CashDrawerCheckpointStore = (*MemoryCashDrawerCheckpointStore)(nil)

func (m *MemoryCashDrawerCheckpointStore) Find(code string) (*CashDrawerCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryCashDrawerCheckpointStore) Save(item *CashDrawerCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryCashDrawerCheckpointStore) Remove(code string) bool {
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

func (m *MemoryCashDrawerCheckpointStore) List() []*CashDrawerCheckpoint {
	out := []*CashDrawerCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryCashDrawerCheckpointStore() CashDrawerCheckpointStore {
	return &MemoryCashDrawerCheckpointStore{Items: map[string]*CashDrawerCheckpoint{}, Order: []string{}}
}

// CachedCashDrawerCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedCashDrawerCheckpointStore struct {
	Inner  CashDrawerCheckpointStore
	Cache  *cache.TTLCache[*CashDrawerCheckpoint]
	Hits   int
	Misses int
}

var _ CashDrawerCheckpointStore = (*CachedCashDrawerCheckpointStore)(nil)

func (c *CachedCashDrawerCheckpointStore) Find(code string) (*CashDrawerCheckpoint, bool) {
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

func (c *CachedCashDrawerCheckpointStore) Save(item *CashDrawerCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedCashDrawerCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedCashDrawerCheckpointStore) List() []*CashDrawerCheckpoint {
	return c.Inner.List()
}

func NewCachedCashDrawerCheckpointStore(inner CashDrawerCheckpointStore, ttl int, clockValue clock.Clock) CashDrawerCheckpointStore {
	return &CachedCashDrawerCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*CashDrawerCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// CashDrawerCheckpointQuery selects cash drawer checkpoints. Empty fields match all.
type CashDrawerCheckpointQuery struct {
	Label     string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (c *CashDrawerCheckpointQuery) Matches(item *CashDrawerCheckpoint) bool {
	if c.Label != "" && text.Normalize(item.Label) != text.Normalize(c.Label) {
		return false
	}
	if item.Amount < c.MinAmount {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *CashDrawerCheckpointQuery) Apply(items []*CashDrawerCheckpoint) []*CashDrawerCheckpoint {
	matched := collections.Filter(items, func(candidate *CashDrawerCheckpoint) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindCashDrawerCheckpoints(store CashDrawerCheckpointStore, query *CashDrawerCheckpointQuery) []*CashDrawerCheckpoint {
	return query.Apply(store.List())
}

// CashDrawerCheckpointView how screens and exports show a cash drawer checkpoint.
type CashDrawerCheckpointView struct {
	CodeText    string
	LabelText   string
	ExternalRef string
	Rate        string
	Cost        string
	Amount      string
	StatusLabel string
}

func ToCashDrawerCheckpointView(item *CashDrawerCheckpoint) *CashDrawerCheckpointView {
	return &CashDrawerCheckpointView{
		CodeText:    item.Code,
		LabelText:   item.Label,
		ExternalRef: text.Truncate(item.ExternalRef, 120),
		Rate:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Amount:      strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToCashDrawerCheckpointViews(items []*CashDrawerCheckpoint) []*CashDrawerCheckpointView {
	views := []*CashDrawerCheckpointView{}
	for _, item := range items {
		views = append(views, ToCashDrawerCheckpointView(item))
	}
	return views
}

func SumCashDrawerCheckpointView(view *CashDrawerCheckpointView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.Rate, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedAmount, err := strconv.ParseFloat(view.Amount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedRate + parsedCost + parsedAmount, nil
}

// CashDrawerCheckpointReport totals of cash drawer checkpoints by label.
type CashDrawerCheckpointReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *CashDrawerCheckpointReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *CashDrawerCheckpointReport) Render() string {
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

func BuildCashDrawerCheckpointReport(title string, items []*CashDrawerCheckpoint, clockValue clock.Clock) *CashDrawerCheckpointReport {
	groups := collections.GroupBy(items, func(entry *CashDrawerCheckpoint) string { return entry.GroupKey() })
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		members := groups[key]
		totals[key] = math.Round(collections.SumBy(members, func(entry *CashDrawerCheckpoint) float64 { return entry.EffectiveValue() })*100) / 100
		counts[key] = len(members)
	}
	return &CashDrawerCheckpointReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// CashDrawerCheckpointService moves cash drawer checkpoints through their life cycle and keeps a journal of
// what it did.
type CashDrawerCheckpointService struct {
	Store     CashDrawerCheckpointStore
	Validator *CashDrawerCheckpointValidator
	Clock     clock.Clock
	Journal   []string
}

func (c *CashDrawerCheckpointService) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *CashDrawerCheckpointService) Start(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer checkpoint %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(CashDrawerCheckpointStatusScheduled); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is scheduled", code))
	return nil
}

func (c *CashDrawerCheckpointService) Close(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("cash drawer checkpoint %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(CashDrawerCheckpointStatusCancelled); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is cancelled: %v", code, reason))
	return nil
}

func (c *CashDrawerCheckpointService) Sweep(cutoff int) int {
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

func NewCashDrawerCheckpointService(store CashDrawerCheckpointStore, clockValue clock.Clock) *CashDrawerCheckpointService {
	return &CashDrawerCheckpointService{
		Store:     store,
		Validator: DefaultCashDrawerCheckpointValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ClassifyCashDrawerCheckpoint names the band a cash drawer checkpoint score falls in.
func ClassifyCashDrawerCheckpoint(score float64) string {
	if score < 10.3 {
		return "high"
	}
	if score < 49.3 {
		return "ok"
	}
	if score < 91.8 {
		return "watch"
	}
	return "critical"
}

// NormalizeCashDrawerCheckpointCode puts a cash drawer checkpoint code in its canonical CDC- form.
func NormalizeCashDrawerCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CDC-") {
		return clean
	}
	return fmt.Sprintf("CDC-%v", strings.ReplaceAll(clean, " ", "-"))
}

// CashDrawerCheckpointBudgetFit counts how many amounts fit in a budget of 15125.0, in order.
func CashDrawerCheckpointBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 15125.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func CashDrawerCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
