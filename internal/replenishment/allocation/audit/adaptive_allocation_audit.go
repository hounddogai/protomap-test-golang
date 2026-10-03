package audit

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

// AdaptiveAllocationAuditStatus where a adaptive allocation audit is in its life cycle.
type AdaptiveAllocationAuditStatus string

const (
	AdaptiveAllocationAuditStatusRequested AdaptiveAllocationAuditStatus = "requested"
	AdaptiveAllocationAuditStatusGranted   AdaptiveAllocationAuditStatus = "granted"
	AdaptiveAllocationAuditStatusRevoked   AdaptiveAllocationAuditStatus = "revoked"
	AdaptiveAllocationAuditStatusExpired   AdaptiveAllocationAuditStatus = "expired"
)

// AdaptiveAllocationAudit is a adaptive allocation audit as the allocation team keeps it.
type AdaptiveAllocationAudit struct {
	Code     string
	Label    string
	Quantity int
	Cost     float64
	Name     string
	Status   AdaptiveAllocationAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (a *AdaptiveAllocationAudit) IsTerminal() bool {
	switch a.Status {
	case AdaptiveAllocationAuditStatusExpired:
		return true
	}
	return false
}

func (a *AdaptiveAllocationAudit) CanMoveTo(next AdaptiveAllocationAuditStatus) bool {
	switch a.Status {
	case AdaptiveAllocationAuditStatusRequested:
		return next == AdaptiveAllocationAuditStatusGranted || next == AdaptiveAllocationAuditStatusExpired
	case AdaptiveAllocationAuditStatusGranted:
		switch next {
		case AdaptiveAllocationAuditStatusRevoked:
			return true
		}
		return false
	case AdaptiveAllocationAuditStatusRevoked:
		switch next {
		case AdaptiveAllocationAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (a *AdaptiveAllocationAudit) MoveTo(next AdaptiveAllocationAuditStatus) error {
	if !a.CanMoveTo(next) {
		return fmt.Errorf("adaptive allocation audit %v cannot move from %v to %v", a.Code, a.Status, next)
	}
	a.Status = next
	return nil
}

func (a *AdaptiveAllocationAudit) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", a.Code, a.Label)
}

func (a *AdaptiveAllocationAudit) WeightedValue() float64 {
	return math.Round(a.Cost*float64(a.Quantity)*100) / 100
}

func (a *AdaptiveAllocationAudit) Copy() *AdaptiveAllocationAudit {
	return &AdaptiveAllocationAudit{
		Code:     a.Code,
		Label:    a.Label,
		Quantity: a.Quantity,
		Cost:     a.Cost,
		Name:     a.Name,
		Status:   a.Status,
	}
}

func (a *AdaptiveAllocationAudit) GroupKey() string {
	return text.Normalize(a.Label)
}

// NewAdaptiveAllocationAudit starts a adaptive allocation audit in status requested.
func NewAdaptiveAllocationAudit(code string, label string) *AdaptiveAllocationAudit {
	return &AdaptiveAllocationAudit{
		Code:     code,
		Label:    label,
		Quantity: 0,
		Cost:     0.0,
		Name:     "",
		Status:   AdaptiveAllocationAuditStatusRequested,
	}
}

// AdaptiveAllocationAuditRule is a rule a adaptive allocation audit must pass. Check returns its problems, or
// none.
type AdaptiveAllocationAuditRule interface {
	Check(item *AdaptiveAllocationAudit) []string
}

type AdaptiveAllocationAuditLabelLengthRule struct {
	MaxLength int
}

var _ AdaptiveAllocationAuditRule = (*AdaptiveAllocationAuditLabelLengthRule)(nil)

func (a *AdaptiveAllocationAuditLabelLengthRule) Check(item *AdaptiveAllocationAudit) []string {
	size := len(item.Label)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveAllocationAuditCodeLengthRule struct {
	MaxLength int
}

var _ AdaptiveAllocationAuditRule = (*AdaptiveAllocationAuditCodeLengthRule)(nil)

func (a *AdaptiveAllocationAuditCodeLengthRule) Check(item *AdaptiveAllocationAudit) []string {
	size := len(item.Code)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveAllocationAuditNameLengthRule struct {
	MaxLength int
}

var _ AdaptiveAllocationAuditRule = (*AdaptiveAllocationAuditNameLengthRule)(nil)

func (a *AdaptiveAllocationAuditNameLengthRule) Check(item *AdaptiveAllocationAudit) []string {
	size := len(item.Name)
	if size > a.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, a.MaxLength)}
	}
	return []string{}
}

type AdaptiveAllocationAuditCodePrefixRule struct {
	Prefix string
}

var _ AdaptiveAllocationAuditRule = (*AdaptiveAllocationAuditCodePrefixRule)(nil)

func (a *AdaptiveAllocationAuditCodePrefixRule) Check(item *AdaptiveAllocationAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(a.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", a.Prefix)}
	}
	return []string{}
}

// AdaptiveAllocationAuditValidator runs every rule of a adaptive allocation audit.
type AdaptiveAllocationAuditValidator struct {
	Rules []AdaptiveAllocationAuditRule
}

func (a *AdaptiveAllocationAuditValidator) Validate(item *AdaptiveAllocationAudit) []string {
	problems := []string{}
	for _, rule := range a.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (a *AdaptiveAllocationAuditValidator) RequireValid(item *AdaptiveAllocationAudit) error {
	problems := a.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (a *AdaptiveAllocationAuditValidator) ValidateAll(items []*AdaptiveAllocationAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := a.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultAdaptiveAllocationAuditValidator() *AdaptiveAllocationAuditValidator {
	return &AdaptiveAllocationAuditValidator{
		Rules: []AdaptiveAllocationAuditRule{
			&AdaptiveAllocationAuditLabelLengthRule{MaxLength: 86400},
			&AdaptiveAllocationAuditCodeLengthRule{MaxLength: 255},
			&AdaptiveAllocationAuditNameLengthRule{MaxLength: 32},
			&AdaptiveAllocationAuditCodePrefixRule{Prefix: "Q"},
		},
	}
}

// AdaptiveAllocationAuditStore keeps adaptive allocation audits by code.
type AdaptiveAllocationAuditStore interface {
	Find(code string) (*AdaptiveAllocationAudit, bool)
	Save(item *AdaptiveAllocationAudit)
	Remove(code string) bool
	List() []*AdaptiveAllocationAudit
}

// MemoryAdaptiveAllocationAuditStore keeps records in memory, in the order they were first saved.
type MemoryAdaptiveAllocationAuditStore struct {
	Items map[string]*AdaptiveAllocationAudit
	Order []string
}

var _ AdaptiveAllocationAuditStore = (*MemoryAdaptiveAllocationAuditStore)(nil)

func (m *MemoryAdaptiveAllocationAuditStore) Find(code string) (*AdaptiveAllocationAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryAdaptiveAllocationAuditStore) Save(item *AdaptiveAllocationAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryAdaptiveAllocationAuditStore) Remove(code string) bool {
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

func (m *MemoryAdaptiveAllocationAuditStore) List() []*AdaptiveAllocationAudit {
	out := []*AdaptiveAllocationAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryAdaptiveAllocationAuditStore() AdaptiveAllocationAuditStore {
	return &MemoryAdaptiveAllocationAuditStore{Items: map[string]*AdaptiveAllocationAudit{}, Order: []string{}}
}

// CachedAdaptiveAllocationAuditStore serves reads from a short-lived cache in front of another store.
type CachedAdaptiveAllocationAuditStore struct {
	Inner  AdaptiveAllocationAuditStore
	Cache  *cache.TTLCache[*AdaptiveAllocationAudit]
	Hits   int
	Misses int
}

var _ AdaptiveAllocationAuditStore = (*CachedAdaptiveAllocationAuditStore)(nil)

func (c *CachedAdaptiveAllocationAuditStore) Find(code string) (*AdaptiveAllocationAudit, bool) {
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

func (c *CachedAdaptiveAllocationAuditStore) Save(item *AdaptiveAllocationAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedAdaptiveAllocationAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedAdaptiveAllocationAuditStore) List() []*AdaptiveAllocationAudit {
	return c.Inner.List()
}

func NewCachedAdaptiveAllocationAuditStore(inner AdaptiveAllocationAuditStore, ttl int, clockValue clock.Clock) AdaptiveAllocationAuditStore {
	return &CachedAdaptiveAllocationAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*AdaptiveAllocationAudit](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// AdaptiveAllocationAuditQuery selects adaptive allocation audits. Empty fields match all.
type AdaptiveAllocationAuditQuery struct {
	Label    string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (a *AdaptiveAllocationAuditQuery) Matches(item *AdaptiveAllocationAudit) bool {
	if a.Label != "" && text.Normalize(item.Label) != text.Normalize(a.Label) {
		return false
	}
	if item.Cost < a.MinCost {
		return false
	}
	if len(a.Statuses) > 0 && !slices.Contains(a.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (a *AdaptiveAllocationAuditQuery) Apply(items []*AdaptiveAllocationAudit) []*AdaptiveAllocationAudit {
	matched := collections.Filter(items, func(candidate *AdaptiveAllocationAudit) bool { return a.Matches(candidate) })
	if a.Limit > 0 && len(matched) > a.Limit {
		return collections.Take(matched, a.Limit)
	}
	return matched
}

func FindAdaptiveAllocationAudits(store AdaptiveAllocationAuditStore, query *AdaptiveAllocationAuditQuery) []*AdaptiveAllocationAudit {
	return query.Apply(store.List())
}

// AdaptiveAllocationAuditModifier is one step of the adaptive allocation audit calculation.
type AdaptiveAllocationAuditModifier interface {
	Describe() string
	Adjust(item *AdaptiveAllocationAudit, value float64) float64
}

type PercentAdaptiveAllocationAuditAdjuster struct {
	Percent float64
}

var _ AdaptiveAllocationAuditModifier = (*PercentAdaptiveAllocationAuditAdjuster)(nil)

func (p *PercentAdaptiveAllocationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentAdaptiveAllocationAuditAdjuster) Adjust(item *AdaptiveAllocationAudit, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type LabelAdaptiveAllocationAuditAdjuster struct {
	Factors map[string]float64
}

var _ AdaptiveAllocationAuditModifier = (*LabelAdaptiveAllocationAuditAdjuster)(nil)

func (l *LabelAdaptiveAllocationAuditAdjuster) Describe() string {
	return "by label"
}

func (l *LabelAdaptiveAllocationAuditAdjuster) Adjust(item *AdaptiveAllocationAudit, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredAdaptiveAllocationAuditAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ AdaptiveAllocationAuditModifier = (*TieredAdaptiveAllocationAuditAdjuster)(nil)

func (taaaa *TieredAdaptiveAllocationAuditAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(taaaa.Bounds))
}

func (taaaa *TieredAdaptiveAllocationAuditAdjuster) Adjust(item *AdaptiveAllocationAudit, value float64) float64 {
	for index := range len(taaaa.Bounds) {
		if value <= taaaa.Bounds[index] && index < len(taaaa.Rates) {
			return value * taaaa.Rates[index]
		}
	}
	return value
}

// AdaptiveAllocationAuditEngine runs the adaptive allocation audit steps in order and keeps a trace of each.
type AdaptiveAllocationAuditEngine struct {
	Steps   []AdaptiveAllocationAuditModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (a *AdaptiveAllocationAuditEngine) Price(item *AdaptiveAllocationAudit) float64 {
	current := item.WeightedValue()
	a.Trace = []string{}
	for _, step := range a.Steps {
		next := step.Adjust(item, current)
		a.Trace = append(a.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, a.Floor, a.Ceiling)
}

func (a *AdaptiveAllocationAuditEngine) Explain() string {
	return strings.Join(a.Trace, "\n")
}

func (a *AdaptiveAllocationAuditEngine) EvaluateAll(items []*AdaptiveAllocationAudit) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = a.Price(item)
	}
	return results
}

func DefaultAdaptiveAllocationAuditEngine() *AdaptiveAllocationAuditEngine {
	return &AdaptiveAllocationAuditEngine{
		Steps: []AdaptiveAllocationAuditModifier{
			&PercentAdaptiveAllocationAuditAdjuster{Percent: -9.9},
			&LabelAdaptiveAllocationAuditAdjuster{Factors: map[string]float64{"retail": 1.14}},
			&TieredAdaptiveAllocationAuditAdjuster{
				Bounds: []float64{535.0, 5037.0, 5392.0},
				Rates:  []float64{0.99, 0.94, 1.2},
			},
		},
		Trace:   []string{},
		Floor:   0.1,
		Ceiling: 84971.6,
	}
}

// AdaptiveAllocationAuditView how screens and exports show a adaptive allocation audit.
type AdaptiveAllocationAuditView struct {
	Code        string
	Label       string
	Quantity    string
	Cost        string
	Name        string
	StatusLabel string
}

func ToAdaptiveAllocationAuditView(item *AdaptiveAllocationAudit) *AdaptiveAllocationAuditView {
	return &AdaptiveAllocationAuditView{
		Code:        text.Truncate(item.Code, 120),
		Label:       text.Truncate(item.Label, 40),
		Quantity:    strconv.Itoa(item.Quantity),
		Cost:        strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Name:        item.Name,
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToAdaptiveAllocationAuditViews(items []*AdaptiveAllocationAudit) []*AdaptiveAllocationAuditView {
	views := []*AdaptiveAllocationAuditView{}
	for _, item := range items {
		views = append(views, ToAdaptiveAllocationAuditView(item))
	}
	return views
}

func SumAdaptiveAllocationAuditView(view *AdaptiveAllocationAuditView) (float64, error) {
	parsedQuantity, err := strconv.Atoi(view.Quantity)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return float64(parsedQuantity) + parsedCost, nil
}

// AdaptiveAllocationAuditDesk moves adaptive allocation audits through their life cycle and keeps a journal
// of what it did.
type AdaptiveAllocationAuditDesk struct {
	Store     AdaptiveAllocationAuditStore
	Validator *AdaptiveAllocationAuditValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *AdaptiveAllocationAuditEngine
}

func (a *AdaptiveAllocationAuditDesk) note(message string) {
	a.Journal = append(a.Journal, fmt.Sprintf("%v %v", a.Clock.Now(), message))
}

func (a *AdaptiveAllocationAuditDesk) Open(code string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive allocation audit %v not found", code)
	}
	if err := a.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(AdaptiveAllocationAuditStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (a *AdaptiveAllocationAuditDesk) Retire(code string, reason string) error {
	item, ok := a.Store.Find(code)
	if !ok {
		return fmt.Errorf("adaptive allocation audit %v not found", code)
	}
	if item.IsTerminal() {
		a.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(AdaptiveAllocationAuditStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	a.Store.Save(item)
	a.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (a *AdaptiveAllocationAuditDesk) Estimate(code string) (float64, error) {
	item, ok := a.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("adaptive allocation audit %v not found", code)
	}
	result := a.Engine.Price(item)
	a.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (a *AdaptiveAllocationAuditDesk) Audit(cutoff int) int {
	changed := 0
	for _, item := range a.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := a.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		a.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewAdaptiveAllocationAuditDesk(store AdaptiveAllocationAuditStore, clockValue clock.Clock) *AdaptiveAllocationAuditDesk {
	return &AdaptiveAllocationAuditDesk{
		Store:     store,
		Validator: DefaultAdaptiveAllocationAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultAdaptiveAllocationAuditEngine(),
	}
}

// ProbeAdaptiveAllocationAudit runs the default retry policy against a probe that succeeds late.
func ProbeAdaptiveAllocationAudit() int {
	policy := retry.DefaultPolicy("adaptive-allocation-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// NormalizeAdaptiveAllocationAuditCode puts a adaptive allocation audit code in its canonical AAA- form.
func NormalizeAdaptiveAllocationAuditCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "AAA-") {
		return clean
	}
	return fmt.Sprintf("AAA-%v", strings.ReplaceAll(clean, " ", "-"))
}

// ClassifyAdaptiveAllocationAudit names the band a adaptive allocation audit score falls in.
func ClassifyAdaptiveAllocationAudit(score float64) string {
	if score < 74.0 {
		return "medium"
	}
	if score < 96.5 {
		return "low"
	}
	return "elevated"
}
