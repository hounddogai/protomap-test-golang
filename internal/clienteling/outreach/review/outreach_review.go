// Package review holds the outreach review records of clienteling's outreach work, and the rules, stores, and
// calculations around them.
package review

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

// OutreachReviewStatus where a outreach review is in its life cycle.
type OutreachReviewStatus string

const (
	OutreachReviewStatusProposed  OutreachReviewStatus = "proposed"
	OutreachReviewStatusApproved  OutreachReviewStatus = "approved"
	OutreachReviewStatusRejected  OutreachReviewStatus = "rejected"
	OutreachReviewStatusWithdrawn OutreachReviewStatus = "withdrawn"
)

// OutreachReview is the record of a outreach review and its current status.
type OutreachReview struct {
	Code     string
	Title    string
	Budget   float64
	Currency string
	Checksum string
	Quantity int
	Source   string
	Status   OutreachReviewStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OutreachReview) IsTerminal() bool {
	switch o.Status {
	case OutreachReviewStatusWithdrawn:
		return true
	}
	return false
}

func (o *OutreachReview) CanMoveTo(next OutreachReviewStatus) bool {
	switch o.Status {
	case OutreachReviewStatusProposed:
		switch next {
		case OutreachReviewStatusRejected, OutreachReviewStatusWithdrawn:
			return true
		}
		return false
	case OutreachReviewStatusApproved:
		switch next {
		case OutreachReviewStatusWithdrawn:
			return true
		}
		return false
	case OutreachReviewStatusRejected:
		switch next {
		case OutreachReviewStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (o *OutreachReview) MoveTo(next OutreachReviewStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("outreach review %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OutreachReview) Label() string {
	return fmt.Sprintf("%v %v", "outreach review", o.Code)
}

func (o *OutreachReview) AdjustedValue() float64 {
	return math.Round(float64(o.Quantity)*o.Budget*100) / 100
}

func (o *OutreachReview) Copy() *OutreachReview {
	return &OutreachReview{
		Code:     o.Code,
		Title:    o.Title,
		Budget:   o.Budget,
		Currency: o.Currency,
		Checksum: o.Checksum,
		Quantity: o.Quantity,
		Source:   o.Source,
		Status:   o.Status,
	}
}

func (o *OutreachReview) GroupKey() string {
	return text.Normalize(o.Source)
}

// NewOutreachReview starts a outreach review in status proposed.
func NewOutreachReview(code string, title string) *OutreachReview {
	return &OutreachReview{
		Code:     code,
		Title:    title,
		Budget:   0.0,
		Currency: "",
		Checksum: "",
		Quantity: 0,
		Source:   "",
		Status:   OutreachReviewStatusProposed,
	}
}

// OutreachReviewRule is a rule a outreach review must pass. Check returns its problems, or none.
type OutreachReviewRule interface {
	Check(item *OutreachReview) []string
}

type OutreachReviewRequiredChecksumRule struct {
	Message string
}

var _ OutreachReviewRule = (*OutreachReviewRequiredChecksumRule)(nil)

func (o *OutreachReviewRequiredChecksumRule) Check(item *OutreachReview) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachReviewRequiredCodeRule struct {
	Message string
}

var _ OutreachReviewRule = (*OutreachReviewRequiredCodeRule)(nil)

func (o *OutreachReviewRequiredCodeRule) Check(item *OutreachReview) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OutreachReviewCurrencyLengthRule struct {
	MaxLength int
}

var _ OutreachReviewRule = (*OutreachReviewCurrencyLengthRule)(nil)

func (o *OutreachReviewCurrencyLengthRule) Check(item *OutreachReview) []string {
	size := len(item.Currency)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("currency is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

// OutreachReviewValidator runs every rule of a outreach review.
type OutreachReviewValidator struct {
	Rules []OutreachReviewRule
}

func (o *OutreachReviewValidator) Validate(item *OutreachReview) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OutreachReviewValidator) RequireValid(item *OutreachReview) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OutreachReviewValidator) ValidateAll(items []*OutreachReview) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOutreachReviewValidator() *OutreachReviewValidator {
	return &OutreachReviewValidator{
		Rules: []OutreachReviewRule{
			&OutreachReviewRequiredChecksumRule{Message: "outreach review needs a value"},
			&OutreachReviewRequiredCodeRule{Message: "outreach review needs an entry"},
			&OutreachReviewCurrencyLengthRule{MaxLength: 16},
		},
	}
}

// OutreachReviewStore keeps outreach reviews by code.
type OutreachReviewStore interface {
	Find(code string) (*OutreachReview, bool)
	Save(item *OutreachReview)
	Remove(code string) bool
	List() []*OutreachReview
}

// MemoryOutreachReviewStore keeps records in memory, in the order they were first saved.
type MemoryOutreachReviewStore struct {
	Items map[string]*OutreachReview
	Order []string
}

var _ OutreachReviewStore = (*MemoryOutreachReviewStore)(nil)

func (m *MemoryOutreachReviewStore) Find(code string) (*OutreachReview, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOutreachReviewStore) Save(item *OutreachReview) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOutreachReviewStore) Remove(code string) bool {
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

func (m *MemoryOutreachReviewStore) List() []*OutreachReview {
	out := []*OutreachReview{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOutreachReviewStore() OutreachReviewStore {
	return &MemoryOutreachReviewStore{Items: map[string]*OutreachReview{}, Order: []string{}}
}

// CachedOutreachReviewStore serves reads from a short-lived cache in front of another store.
type CachedOutreachReviewStore struct {
	Inner  OutreachReviewStore
	Cache  *cache.TTLCache[*OutreachReview]
	Hits   int
	Misses int
}

var _ OutreachReviewStore = (*CachedOutreachReviewStore)(nil)

func (c *CachedOutreachReviewStore) Find(code string) (*OutreachReview, bool) {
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

func (c *CachedOutreachReviewStore) Save(item *OutreachReview) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOutreachReviewStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOutreachReviewStore) List() []*OutreachReview {
	return c.Inner.List()
}

func NewCachedOutreachReviewStore(inner OutreachReviewStore, ttl int, clockValue clock.Clock) OutreachReviewStore {
	return &CachedOutreachReviewStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OutreachReview](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OutreachReviewQuery selects outreach reviews. Empty fields match all.
type OutreachReviewQuery struct {
	Source    string
	MinBudget float64
	Statuses  []string
	Limit     int
}

func (o *OutreachReviewQuery) Matches(item *OutreachReview) bool {
	if o.Source != "" && text.Normalize(item.Source) != text.Normalize(o.Source) {
		return false
	}
	if item.Budget < o.MinBudget {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OutreachReviewQuery) Apply(items []*OutreachReview) []*OutreachReview {
	matched := collections.Filter(items, func(candidate *OutreachReview) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOutreachReviews(store OutreachReviewStore, query *OutreachReviewQuery) []*OutreachReview {
	return query.Apply(store.List())
}

// OutreachReviewFactor is one step of the outreach review calculation.
type OutreachReviewFactor interface {
	Describe() string
	Adjust(item *OutreachReview, value float64) float64
}

type TieredOutreachReviewAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ OutreachReviewFactor = (*TieredOutreachReviewAdjuster)(nil)

func (tora *TieredOutreachReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tora.Bounds))
}

func (tora *TieredOutreachReviewAdjuster) Adjust(item *OutreachReview, value float64) float64 {
	for index := range len(tora.Bounds) {
		if value <= tora.Bounds[index] && index < len(tora.Rates) {
			return value * tora.Rates[index]
		}
	}
	return value
}

type PercentOutreachReviewAdjuster struct {
	Percent float64
}

var _ OutreachReviewFactor = (*PercentOutreachReviewAdjuster)(nil)

func (p *PercentOutreachReviewAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentOutreachReviewAdjuster) Adjust(item *OutreachReview, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type OutreachReviewBudgetOffsetAdjuster struct {
	Weight float64
}

var _ OutreachReviewFactor = (*OutreachReviewBudgetOffsetAdjuster)(nil)

func (o *OutreachReviewBudgetOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus budget times %v", o.Weight)
}

func (o *OutreachReviewBudgetOffsetAdjuster) Adjust(item *OutreachReview, value float64) float64 {
	return value + item.Budget*o.Weight
}

type MinimumOutreachReviewAdjuster struct {
	Minimum float64
}

var _ OutreachReviewFactor = (*MinimumOutreachReviewAdjuster)(nil)

func (m *MinimumOutreachReviewAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumOutreachReviewAdjuster) Adjust(item *OutreachReview, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// OutreachReviewEngine runs the outreach review steps in order and keeps a trace of each.
type OutreachReviewEngine struct {
	Steps   []OutreachReviewFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (o *OutreachReviewEngine) Compute(item *OutreachReview) float64 {
	current := item.AdjustedValue()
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

func (o *OutreachReviewEngine) Explain() string {
	return strings.Join(o.Trace, "\n")
}

func (o *OutreachReviewEngine) EvaluateAll(items []*OutreachReview) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = o.Compute(item)
	}
	return results
}

func DefaultOutreachReviewEngine() *OutreachReviewEngine {
	return &OutreachReviewEngine{
		Steps: []OutreachReviewFactor{
			&TieredOutreachReviewAdjuster{
				Bounds: []float64{3982.0, 4349.0, 6705.0},
				Rates:  []float64{0.81, 0.97, 0.8},
			},
			&PercentOutreachReviewAdjuster{Percent: -3.1},
			&OutreachReviewBudgetOffsetAdjuster{Weight: 0.09},
			&MinimumOutreachReviewAdjuster{Minimum: 28.8},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 69391.1,
	}
}

// OutreachReviewView how screens and exports show a outreach review.
type OutreachReviewView struct {
	CodeText     string
	TitleText    string
	Budget       string
	Currency     string
	ChecksumText string
	QuantityText string
	SourceText   string
	StatusLabel  string
}

func ToOutreachReviewView(item *OutreachReview) *OutreachReviewView {
	return &OutreachReviewView{
		CodeText:     item.Code,
		TitleText:    item.Title,
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Currency:     item.Currency,
		ChecksumText: item.Checksum,
		QuantityText: strconv.Itoa(item.Quantity),
		SourceText:   item.Source,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToOutreachReviewViews(items []*OutreachReview) []*OutreachReviewView {
	views := []*OutreachReviewView{}
	for _, item := range items {
		views = append(views, ToOutreachReviewView(item))
	}
	return views
}

func SumOutreachReviewView(view *OutreachReviewView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedQuantity, err := strconv.Atoi(view.QuantityText)
	if err != nil {
		return 0, fmt.Errorf("parse quantity: %w", err)
	}
	return parsedBudget + float64(parsedQuantity), nil
}

// OutreachReviewReport totals of outreach reviews by source.
type OutreachReviewReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (o *OutreachReviewReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(o.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return o.Totals[key] })
	return collections.Take(ranked, count)
}

func (o *OutreachReviewReport) Render() string {
	tableValue := table.NewTable(o.Title, []string{"source", "count", "total", "share"})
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

func BuildOutreachReviewReport(title string, items []*OutreachReview, clockValue clock.Clock) *OutreachReviewReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		key := item.GroupKey()
		totals[key] += item.AdjustedValue()
		counts[key] += 1
	}
	return &OutreachReviewReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// OutreachReviewManager moves outreach reviews through their life cycle and keeps a journal of what it did.
type OutreachReviewManager struct {
	Store     OutreachReviewStore
	Validator *OutreachReviewValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *OutreachReviewEngine
}

func (o *OutreachReviewManager) note(message string) {
	o.Journal = append(o.Journal, fmt.Sprintf("%v %v", o.Clock.Now(), message))
}

func (o *OutreachReviewManager) Submit(code string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach review %v not found", code)
	}
	if err := o.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(OutreachReviewStatusApproved); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is approved", code))
	return nil
}

func (o *OutreachReviewManager) Close(code string, reason string) error {
	item, ok := o.Store.Find(code)
	if !ok {
		return fmt.Errorf("outreach review %v not found", code)
	}
	if item.IsTerminal() {
		o.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(OutreachReviewStatusWithdrawn); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	o.Store.Save(item)
	o.note(fmt.Sprintf("%v is withdrawn: %v", code, reason))
	return nil
}

func (o *OutreachReviewManager) Score(code string) (float64, error) {
	item, ok := o.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("outreach review %v not found", code)
	}
	result := o.Engine.Compute(item)
	o.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (o *OutreachReviewManager) Scan(cutoff int) int {
	changed := 0
	for _, item := range o.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := o.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		o.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewOutreachReviewManager(store OutreachReviewStore, clockValue clock.Clock) *OutreachReviewManager {
	return &OutreachReviewManager{
		Store:     store,
		Validator: DefaultOutreachReviewValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultOutreachReviewEngine(),
	}
}

// ClassifyOutreachReview names the band a outreach review score falls in.
func ClassifyOutreachReview(score float64) string {
	if score < 6.6 {
		return "high"
	}
	if score < 21.7 {
		return "minimal"
	}
	if score < 70.1 {
		return "medium"
	}
	return "critical"
}

func OutreachReviewBucket(value float64) string {
	lower := numbers.RoundTo(value-2.5, 5.0)
	return fmt.Sprintf("%v-%v", lower, lower+5.0)
}

// NormalizeOutreachReviewCode puts a outreach review code in its canonical OR- form.
func NormalizeOutreachReviewCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "OR-") {
		return clean
	}
	return fmt.Sprintf("OR-%v", strings.ReplaceAll(clean, " ", "-"))
}
