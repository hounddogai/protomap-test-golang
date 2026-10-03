package audit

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/table"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ChargebackAgreementStatus where a chargeback agreement is in its life cycle.
type ChargebackAgreementStatus string

const (
	ChargebackAgreementStatusNew     ChargebackAgreementStatus = "new"
	ChargebackAgreementStatusQueued  ChargebackAgreementStatus = "queued"
	ChargebackAgreementStatusRunning ChargebackAgreementStatus = "running"
	ChargebackAgreementStatusDone    ChargebackAgreementStatus = "done"
	ChargebackAgreementStatusFailed  ChargebackAgreementStatus = "failed"
)

// ChargebackAgreement is the record of a chargeback agreement and its current status.
type ChargebackAgreement struct {
	Code            string
	Name            string
	ExpiresAt       int
	DurationMinutes int
	StartsAt        int
	Status          ChargebackAgreementStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *ChargebackAgreement) IsTerminal() bool {
	switch c.Status {
	case ChargebackAgreementStatusFailed:
		return true
	}
	return false
}

func (c *ChargebackAgreement) CanMoveTo(next ChargebackAgreementStatus) bool {
	switch c.Status {
	case ChargebackAgreementStatusNew:
		switch next {
		case ChargebackAgreementStatusRunning:
			return true
		}
		return false
	case ChargebackAgreementStatusQueued:
		switch next {
		case ChargebackAgreementStatusRunning, ChargebackAgreementStatusDone:
			return true
		}
		return false
	case ChargebackAgreementStatusRunning:
		return next == ChargebackAgreementStatusFailed
	case ChargebackAgreementStatusDone:
		return next == ChargebackAgreementStatusFailed
	}
	return false
}

func (c *ChargebackAgreement) MoveTo(next ChargebackAgreementStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("chargeback agreement %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	c.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (c *ChargebackAgreement) Label() string {
	return fmt.Sprintf("%v %v", "chargeback agreement", c.Code)
}

func (c *ChargebackAgreement) NetTotal() float64 {
	return math.Round((float64(c.DurationMinutes)+float64(c.ExpiresAt))*100) / 100
}

func (c *ChargebackAgreement) Copy() *ChargebackAgreement {
	return &ChargebackAgreement{
		Code:            c.Code,
		Name:            c.Name,
		ExpiresAt:       c.ExpiresAt,
		DurationMinutes: c.DurationMinutes,
		StartsAt:        c.StartsAt,
		Status:          c.Status,
	}
}

func (c *ChargebackAgreement) GroupKey() string {
	return text.Normalize(c.Name)
}

// NewChargebackAgreement starts a chargeback agreement in status new.
func NewChargebackAgreement(code string, name string) *ChargebackAgreement {
	return &ChargebackAgreement{
		Code:            code,
		Name:            name,
		ExpiresAt:       0,
		DurationMinutes: 0,
		StartsAt:        0,
		Status:          ChargebackAgreementStatusNew,
	}
}

// ChargebackAgreementRule is a rule a chargeback agreement must pass. Check returns its problems, or none.
type ChargebackAgreementRule interface {
	Check(item *ChargebackAgreement) []string
}

type ChargebackAgreementRequiredCodeRule struct {
	Message string
}

var _ ChargebackAgreementRule = (*ChargebackAgreementRequiredCodeRule)(nil)

func (c *ChargebackAgreementRequiredCodeRule) Check(item *ChargebackAgreement) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackAgreementExpiresAtRangeRule struct {
	Min int
	Max int
}

var _ ChargebackAgreementRule = (*ChargebackAgreementExpiresAtRangeRule)(nil)

func (c *ChargebackAgreementExpiresAtRangeRule) Check(item *ChargebackAgreement) []string {
	value := item.ExpiresAt
	if value < c.Min || value > c.Max {
		return []string{fmt.Sprintf("expires at %v is outside %v to %v", value, c.Min, c.Max)}
	}
	return []string{}
}

type ChargebackAgreementCodePrefixRule struct {
	Prefix string
}

var _ ChargebackAgreementRule = (*ChargebackAgreementCodePrefixRule)(nil)

func (c *ChargebackAgreementCodePrefixRule) Check(item *ChargebackAgreement) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type ChargebackAgreementRequiredNameRule struct {
	Message string
}

var _ ChargebackAgreementRule = (*ChargebackAgreementRequiredNameRule)(nil)

func (c *ChargebackAgreementRequiredNameRule) Check(item *ChargebackAgreement) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type ChargebackAgreementCodeLengthRule struct {
	MaxLength int
}

var _ ChargebackAgreementRule = (*ChargebackAgreementCodeLengthRule)(nil)

func (c *ChargebackAgreementCodeLengthRule) Check(item *ChargebackAgreement) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type ChargebackAgreementAllowedCodeRule struct {
	Allowed []string
}

var _ ChargebackAgreementRule = (*ChargebackAgreementAllowedCodeRule)(nil)

func (c *ChargebackAgreementAllowedCodeRule) Check(item *ChargebackAgreement) []string {
	if len(c.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(c.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is blocked", item.Code)}
	}
	return []string{}
}

// ChargebackAgreementValidator runs every rule of a chargeback agreement.
type ChargebackAgreementValidator struct {
	Rules []ChargebackAgreementRule
}

func (c *ChargebackAgreementValidator) Validate(item *ChargebackAgreement) []string {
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

func (c *ChargebackAgreementValidator) RequireValid(item *ChargebackAgreement) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *ChargebackAgreementValidator) ValidateAll(items []*ChargebackAgreement) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultChargebackAgreementValidator() *ChargebackAgreementValidator {
	return &ChargebackAgreementValidator{
		Rules: []ChargebackAgreementRule{
			&ChargebackAgreementRequiredCodeRule{Message: "chargeback agreement needs this field"},
			&ChargebackAgreementExpiresAtRangeRule{Min: 64, Max: 120},
			&ChargebackAgreementCodePrefixRule{Prefix: "OPS"},
			&ChargebackAgreementRequiredNameRule{Message: "chargeback agreement needs this field"},
			&ChargebackAgreementCodeLengthRule{MaxLength: 86400},
			&ChargebackAgreementAllowedCodeRule{Allowed: []string{}},
		},
	}
}

// ChargebackAgreementStore keeps chargeback agreements by code.
type ChargebackAgreementStore interface {
	Find(code string) (*ChargebackAgreement, bool)
	Save(item *ChargebackAgreement)
	Remove(code string) bool
	List() []*ChargebackAgreement
}

// MemoryChargebackAgreementStore keeps records in memory, in the order they were first saved.
type MemoryChargebackAgreementStore struct {
	Items map[string]*ChargebackAgreement
	Order []string
}

var _ ChargebackAgreementStore = (*MemoryChargebackAgreementStore)(nil)

func (m *MemoryChargebackAgreementStore) Find(code string) (*ChargebackAgreement, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryChargebackAgreementStore) Save(item *ChargebackAgreement) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryChargebackAgreementStore) Remove(code string) bool {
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

func (m *MemoryChargebackAgreementStore) List() []*ChargebackAgreement {
	out := []*ChargebackAgreement{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryChargebackAgreementStore() ChargebackAgreementStore {
	return &MemoryChargebackAgreementStore{Items: map[string]*ChargebackAgreement{}, Order: []string{}}
}

// CachedChargebackAgreementStore serves reads from a short-lived cache in front of another store.
type CachedChargebackAgreementStore struct {
	Inner  ChargebackAgreementStore
	Cache  *cache.TTLCache[*ChargebackAgreement]
	Hits   int
	Misses int
}

var _ ChargebackAgreementStore = (*CachedChargebackAgreementStore)(nil)

func (c *CachedChargebackAgreementStore) Find(code string) (*ChargebackAgreement, bool) {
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

func (c *CachedChargebackAgreementStore) Save(item *ChargebackAgreement) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedChargebackAgreementStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedChargebackAgreementStore) List() []*ChargebackAgreement {
	return c.Inner.List()
}

func NewCachedChargebackAgreementStore(inner ChargebackAgreementStore, ttl int, clockValue clock.Clock) ChargebackAgreementStore {
	return &CachedChargebackAgreementStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ChargebackAgreement](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ChargebackAgreementQuery selects chargeback agreements. Empty fields match all.
type ChargebackAgreementQuery struct {
	Name        string
	MinStartsAt int
	Statuses    []string
	Limit       int
}

func (c *ChargebackAgreementQuery) Matches(item *ChargebackAgreement) bool {
	if c.Name != "" && text.Normalize(item.Name) != text.Normalize(c.Name) {
		return false
	}
	if item.StartsAt < c.MinStartsAt {
		return false
	}
	if len(c.Statuses) > 0 && !slices.Contains(c.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (c *ChargebackAgreementQuery) Apply(items []*ChargebackAgreement) []*ChargebackAgreement {
	matched := collections.Filter(items, func(candidate *ChargebackAgreement) bool { return c.Matches(candidate) })
	if c.Limit > 0 && len(matched) > c.Limit {
		return collections.Take(matched, c.Limit)
	}
	return matched
}

func FindChargebackAgreements(store ChargebackAgreementStore, query *ChargebackAgreementQuery) []*ChargebackAgreement {
	return query.Apply(store.List())
}

// ChargebackAgreementModifier is one step of the chargeback agreement calculation.
type ChargebackAgreementModifier interface {
	Describe() string
	Adjust(item *ChargebackAgreement, value float64) float64
}

type FlaggedChargebackAgreementAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ChargebackAgreementModifier = (*FlaggedChargebackAgreementAdjuster)(nil)

func (f *FlaggedChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedChargebackAgreementAdjuster) Adjust(item *ChargebackAgreement, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type PercentChargebackAgreementAdjuster struct {
	Percent float64
}

var _ ChargebackAgreementModifier = (*PercentChargebackAgreementAdjuster)(nil)

func (p *PercentChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentChargebackAgreementAdjuster) Adjust(item *ChargebackAgreement, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapChargebackAgreementAdjuster struct {
	Cap float64
}

var _ ChargebackAgreementModifier = (*CapChargebackAgreementAdjuster)(nil)

func (c *CapChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapChargebackAgreementAdjuster) Adjust(item *ChargebackAgreement, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingChargebackAgreementAdjuster struct {
	Step float64
}

var _ ChargebackAgreementModifier = (*RoundingChargebackAgreementAdjuster)(nil)

func (r *RoundingChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingChargebackAgreementAdjuster) Adjust(item *ChargebackAgreement, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TieredChargebackAgreementAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ ChargebackAgreementModifier = (*TieredChargebackAgreementAdjuster)(nil)

func (tcaa *TieredChargebackAgreementAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tcaa.Bounds))
}

func (tcaa *TieredChargebackAgreementAdjuster) Adjust(item *ChargebackAgreement, value float64) float64 {
	for index := range len(tcaa.Bounds) {
		if value <= tcaa.Bounds[index] && index < len(tcaa.Rates) {
			return value * tcaa.Rates[index]
		}
	}
	return value
}

// ChargebackAgreementEngine runs the chargeback agreement steps in order and keeps a trace of each.
type ChargebackAgreementEngine struct {
	Steps   []ChargebackAgreementModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (c *ChargebackAgreementEngine) Run(item *ChargebackAgreement) float64 {
	current := item.NetTotal()
	c.Trace = []string{}
	for _, step := range c.Steps {
		next := step.Adjust(item, current)
		c.Trace = append(c.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, c.Floor, c.Ceiling)
}

func (c *ChargebackAgreementEngine) Explain() string {
	return strings.Join(c.Trace, "\n")
}

func (c *ChargebackAgreementEngine) EvaluateAll(items []*ChargebackAgreement) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = c.Run(item)
	}
	return results
}

func DefaultChargebackAgreementEngine(flagsValue *flags.Registry) *ChargebackAgreementEngine {
	return &ChargebackAgreementEngine{
		Steps: []ChargebackAgreementModifier{
			&FlaggedChargebackAgreementAdjuster{
				Flags:   flagsValue,
				Flag:    "chargeback-agreement-adaptive",
				Percent: -0.3,
			},
			&PercentChargebackAgreementAdjuster{Percent: -22.0},
			&CapChargebackAgreementAdjuster{Cap: 45488.0},
			&RoundingChargebackAgreementAdjuster{Step: 0.25},
			&TieredChargebackAgreementAdjuster{Bounds: []float64{1079.0, 2909.0}, Rates: []float64{1.09, 1.19}},
		},
		Trace:   []string{},
		Floor:   4.7,
		Ceiling: 32665.4,
	}
}

// ChargebackAgreementView how screens and exports show a chargeback agreement.
type ChargebackAgreementView struct {
	Code            string
	Name            string
	ExpiresAt       string
	DurationMinutes string
	StartsAt        string
	StatusLabel     string
}

func ToChargebackAgreementView(item *ChargebackAgreement) *ChargebackAgreementView {
	return &ChargebackAgreementView{
		Code:            item.Code,
		Name:            item.Name,
		ExpiresAt:       strconv.Itoa(item.ExpiresAt),
		DurationMinutes: strconv.Itoa(item.DurationMinutes),
		StartsAt:        strconv.Itoa(item.StartsAt),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToChargebackAgreementViews(items []*ChargebackAgreement) []*ChargebackAgreementView {
	views := []*ChargebackAgreementView{}
	for _, item := range items {
		views = append(views, ToChargebackAgreementView(item))
	}
	return views
}

func SumChargebackAgreementView(view *ChargebackAgreementView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAt)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	parsedDurationMinutes, err := strconv.Atoi(view.DurationMinutes)
	if err != nil {
		return 0, fmt.Errorf("parse duration minutes: %w", err)
	}
	parsedStartsAt, err := strconv.Atoi(view.StartsAt)
	if err != nil {
		return 0, fmt.Errorf("parse starts at: %w", err)
	}
	return float64(parsedExpiresAt) + float64(parsedDurationMinutes) + float64(parsedStartsAt), nil
}

// ChargebackAgreementReport totals of chargeback agreements by name.
type ChargebackAgreementReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (c *ChargebackAgreementReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(c.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return c.Totals[key] })
	return collections.Take(ranked, count)
}

func (c *ChargebackAgreementReport) Render() string {
	tableValue := table.NewTable(c.Title, []string{"name", "count", "total", "share"})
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

func BuildChargebackAgreementReport(title string, items []*ChargebackAgreement, clockValue clock.Clock) *ChargebackAgreementReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.NetTotal()
		counts[key] += 1
	}
	return &ChargebackAgreementReport{
		Title:       title,
		Totals:      totals,
		Counts:      counts,
		GeneratedAt: clockValue.Now(),
	}
}

// ChargebackAgreementWorkflow moves chargeback agreements through their life cycle and keeps a journal of
// what it did.
type ChargebackAgreementWorkflow struct {
	Store     ChargebackAgreementStore
	Validator *ChargebackAgreementValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ChargebackAgreementEngine
}

func (c *ChargebackAgreementWorkflow) note(message string) {
	c.Journal = append(c.Journal, fmt.Sprintf("%v %v", c.Clock.Now(), message))
}

func (c *ChargebackAgreementWorkflow) Open(code string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback agreement %v not found", code)
	}
	if err := c.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ChargebackAgreementStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (c *ChargebackAgreementWorkflow) Finish(code string, reason string) error {
	item, ok := c.Store.Find(code)
	if !ok {
		return fmt.Errorf("chargeback agreement %v not found", code)
	}
	if item.IsTerminal() {
		c.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ChargebackAgreementStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	c.Store.Save(item)
	c.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (c *ChargebackAgreementWorkflow) Score(code string) (float64, error) {
	item, ok := c.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("chargeback agreement %v not found", code)
	}
	result := c.Engine.Run(item)
	c.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (c *ChargebackAgreementWorkflow) Audit(cutoff int) int {
	changed := 0
	for _, item := range c.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewChargebackAgreementWorkflow(store ChargebackAgreementStore, clockValue clock.Clock, flagsValue *flags.Registry) *ChargebackAgreementWorkflow {
	return &ChargebackAgreementWorkflow{
		Store:     store,
		Validator: DefaultChargebackAgreementValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultChargebackAgreementEngine(flagsValue),
	}
}

// ChargebackAgreementBudgetFit counts how many amounts fit in a budget of 31311.0, in order.
func ChargebackAgreementBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 31311.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ClassifyChargebackAgreement names the band a chargeback agreement score falls in.
func ClassifyChargebackAgreement(score float64) string {
	if score < 4.6 {
		return "high"
	}
	if score < 81.9 {
		return "minimal"
	}
	return "elevated"
}
