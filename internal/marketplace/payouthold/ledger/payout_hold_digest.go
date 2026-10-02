package ledger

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

// PayoutHoldDigestStatus where a payout hold digest is in its life cycle.
type PayoutHoldDigestStatus string

const (
	PayoutHoldDigestStatusIdle     PayoutHoldDigestStatus = "idle"
	PayoutHoldDigestStatusWarming  PayoutHoldDigestStatus = "warming"
	PayoutHoldDigestStatusReady    PayoutHoldDigestStatus = "ready"
	PayoutHoldDigestStatusDraining PayoutHoldDigestStatus = "draining"
	PayoutHoldDigestStatusStopped  PayoutHoldDigestStatus = "stopped"
)

// PayoutHoldDigest is a payout hold digest. Its code is unique within a tenant.
type PayoutHoldDigest struct {
	Code       string
	Name       string
	Minimum    float64
	Segment    string
	WindowDays int
	Status     PayoutHoldDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PayoutHoldDigest) IsTerminal() bool {
	switch p.Status {
	case PayoutHoldDigestStatusStopped:
		return true
	}
	return false
}

func (p *PayoutHoldDigest) CanMoveTo(next PayoutHoldDigestStatus) bool {
	switch p.Status {
	case PayoutHoldDigestStatusIdle:
		switch next {
		case PayoutHoldDigestStatusWarming, PayoutHoldDigestStatusReady:
			return true
		}
		return false
	case PayoutHoldDigestStatusWarming:
		return next == PayoutHoldDigestStatusDraining
	case PayoutHoldDigestStatusReady:
		switch next {
		case PayoutHoldDigestStatusDraining:
			return true
		}
		return false
	case PayoutHoldDigestStatusDraining:
		return next == PayoutHoldDigestStatusStopped
	}
	return false
}

func (p *PayoutHoldDigest) MoveTo(next PayoutHoldDigestStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("payout hold digest %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PayoutHoldDigest) Label() string {
	return fmt.Sprintf("%v: %v", p.Code, p.Name)
}

func (p *PayoutHoldDigest) WeightedValue() float64 {
	return math.Round((p.Minimum-float64(p.WindowDays))*100) / 100
}

func (p *PayoutHoldDigest) Copy() *PayoutHoldDigest {
	return &PayoutHoldDigest{
		Code:       p.Code,
		Name:       p.Name,
		Minimum:    p.Minimum,
		Segment:    p.Segment,
		WindowDays: p.WindowDays,
		Status:     p.Status,
	}
}

func (p *PayoutHoldDigest) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPayoutHoldDigest starts a payout hold digest in status idle.
func NewPayoutHoldDigest(code string, name string) *PayoutHoldDigest {
	return &PayoutHoldDigest{
		Code:       code,
		Name:       name,
		Minimum:    0.0,
		Segment:    "",
		WindowDays: 0,
		Status:     PayoutHoldDigestStatusIdle,
	}
}

// PayoutHoldDigestRule is a rule a payout hold digest must pass. Check returns its problems, or none.
type PayoutHoldDigestRule interface {
	Check(item *PayoutHoldDigest) []string
}

type PayoutHoldDigestRequiredNameRule struct {
	Message string
}

var _ PayoutHoldDigestRule = (*PayoutHoldDigestRequiredNameRule)(nil)

func (p *PayoutHoldDigestRequiredNameRule) Check(item *PayoutHoldDigest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldDigestRequiredCodeRule struct {
	Message string
}

var _ PayoutHoldDigestRule = (*PayoutHoldDigestRequiredCodeRule)(nil)

func (p *PayoutHoldDigestRequiredCodeRule) Check(item *PayoutHoldDigest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PayoutHoldDigestAllowedNameRule struct {
	Allowed []string
}

var _ PayoutHoldDigestRule = (*PayoutHoldDigestAllowedNameRule)(nil)

func (p *PayoutHoldDigestAllowedNameRule) Check(item *PayoutHoldDigest) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is not allowed", item.Name)}
	}
	return []string{}
}

type PayoutHoldDigestCodeLengthRule struct {
	MaxLength int
}

var _ PayoutHoldDigestRule = (*PayoutHoldDigestCodeLengthRule)(nil)

func (p *PayoutHoldDigestCodeLengthRule) Check(item *PayoutHoldDigest) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PayoutHoldDigestValidator runs every rule of a payout hold digest.
type PayoutHoldDigestValidator struct {
	Rules []PayoutHoldDigestRule
}

func (p *PayoutHoldDigestValidator) Validate(item *PayoutHoldDigest) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PayoutHoldDigestValidator) RequireValid(item *PayoutHoldDigest) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PayoutHoldDigestValidator) ValidateAll(items []*PayoutHoldDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPayoutHoldDigestValidator() *PayoutHoldDigestValidator {
	return &PayoutHoldDigestValidator{
		Rules: []PayoutHoldDigestRule{
			&PayoutHoldDigestRequiredNameRule{Message: "payout hold digest needs an entry"},
			&PayoutHoldDigestRequiredCodeRule{Message: "payout hold digest needs this field"},
			&PayoutHoldDigestAllowedNameRule{Allowed: []string{"fallback"}},
			&PayoutHoldDigestCodeLengthRule{MaxLength: 3600},
		},
	}
}

// PayoutHoldDigestStore keeps payout hold digests by code.
type PayoutHoldDigestStore interface {
	Find(code string) (*PayoutHoldDigest, bool)
	Save(item *PayoutHoldDigest)
	Remove(code string) bool
	List() []*PayoutHoldDigest
}

// MemoryPayoutHoldDigestStore keeps records in memory, in the order they were first saved.
type MemoryPayoutHoldDigestStore struct {
	Items map[string]*PayoutHoldDigest
	Order []string
}

var _ PayoutHoldDigestStore = (*MemoryPayoutHoldDigestStore)(nil)

func (m *MemoryPayoutHoldDigestStore) Find(code string) (*PayoutHoldDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPayoutHoldDigestStore) Save(item *PayoutHoldDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPayoutHoldDigestStore) Remove(code string) bool {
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

func (m *MemoryPayoutHoldDigestStore) List() []*PayoutHoldDigest {
	out := []*PayoutHoldDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPayoutHoldDigestStore() PayoutHoldDigestStore {
	return &MemoryPayoutHoldDigestStore{Items: map[string]*PayoutHoldDigest{}, Order: []string{}}
}

// CachedPayoutHoldDigestStore serves reads from a short-lived cache in front of another store.
type CachedPayoutHoldDigestStore struct {
	Inner  PayoutHoldDigestStore
	Cache  *cache.TTLCache[*PayoutHoldDigest]
	Hits   int
	Misses int
}

var _ PayoutHoldDigestStore = (*CachedPayoutHoldDigestStore)(nil)

func (c *CachedPayoutHoldDigestStore) Find(code string) (*PayoutHoldDigest, bool) {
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

func (c *CachedPayoutHoldDigestStore) Save(item *PayoutHoldDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPayoutHoldDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPayoutHoldDigestStore) List() []*PayoutHoldDigest {
	return c.Inner.List()
}

func NewCachedPayoutHoldDigestStore(inner PayoutHoldDigestStore, ttl int, clockValue clock.Clock) PayoutHoldDigestStore {
	return &CachedPayoutHoldDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PayoutHoldDigest](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PayoutHoldDigestQuery selects payout hold digests. Empty fields match all.
type PayoutHoldDigestQuery struct {
	Segment       string
	MinWindowDays int
	Statuses      []string
	Limit         int
}

func (p *PayoutHoldDigestQuery) Matches(item *PayoutHoldDigest) bool {
	if p.Segment != "" && text.Normalize(item.Segment) != text.Normalize(p.Segment) {
		return false
	}
	if item.WindowDays < p.MinWindowDays {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PayoutHoldDigestQuery) Apply(items []*PayoutHoldDigest) []*PayoutHoldDigest {
	matched := collections.Filter(items, func(candidate *PayoutHoldDigest) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPayoutHoldDigests(store PayoutHoldDigestStore, query *PayoutHoldDigestQuery) []*PayoutHoldDigest {
	return query.Apply(store.List())
}

// PayoutHoldDigestStep is one step of the payout hold digest calculation.
type PayoutHoldDigestStep interface {
	Describe() string
	Adjust(item *PayoutHoldDigest, value float64) float64
}

type PayoutHoldDigestMinimumOffsetAdjuster struct {
	Weight float64
}

var _ PayoutHoldDigestStep = (*PayoutHoldDigestMinimumOffsetAdjuster)(nil)

func (p *PayoutHoldDigestMinimumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus minimum times %v", p.Weight)
}

func (p *PayoutHoldDigestMinimumOffsetAdjuster) Adjust(item *PayoutHoldDigest, value float64) float64 {
	return value + item.Minimum*p.Weight
}

type CapPayoutHoldDigestAdjuster struct {
	Cap float64
}

var _ PayoutHoldDigestStep = (*CapPayoutHoldDigestAdjuster)(nil)

func (c *CapPayoutHoldDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPayoutHoldDigestAdjuster) Adjust(item *PayoutHoldDigest, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumPayoutHoldDigestAdjuster struct {
	Minimum float64
}

var _ PayoutHoldDigestStep = (*MinimumPayoutHoldDigestAdjuster)(nil)

func (m *MinimumPayoutHoldDigestAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumPayoutHoldDigestAdjuster) Adjust(item *PayoutHoldDigest, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

// PayoutHoldDigestEngine runs the payout hold digest steps in order and keeps a trace of each.
type PayoutHoldDigestEngine struct {
	Steps   []PayoutHoldDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PayoutHoldDigestEngine) Run(item *PayoutHoldDigest) float64 {
	current := item.WeightedValue()
	p.Trace = []string{}
	for _, step := range p.Steps {
		next := step.Adjust(item, current)
		p.Trace = append(p.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, p.Floor, p.Ceiling)
}

func (p *PayoutHoldDigestEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PayoutHoldDigestEngine) EvaluateAll(items []*PayoutHoldDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPayoutHoldDigestEngine() *PayoutHoldDigestEngine {
	return &PayoutHoldDigestEngine{
		Steps: []PayoutHoldDigestStep{
			&PayoutHoldDigestMinimumOffsetAdjuster{Weight: 0.21},
			&CapPayoutHoldDigestAdjuster{Cap: 45149.0},
			&MinimumPayoutHoldDigestAdjuster{Minimum: 10.0},
		},
		Trace:   []string{},
		Floor:   0.7,
		Ceiling: 23953.9,
	}
}

// PayoutHoldDigestView how screens and exports show a payout hold digest.
type PayoutHoldDigestView struct {
	Code        string
	Name        string
	Minimum     string
	Segment     string
	WindowDays  string
	StatusLabel string
}

func ToPayoutHoldDigestView(item *PayoutHoldDigest) *PayoutHoldDigestView {
	return &PayoutHoldDigestView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 40),
		Minimum:     strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		Segment:     text.Truncate(item.Segment, 80),
		WindowDays:  strconv.Itoa(item.WindowDays),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToPayoutHoldDigestViews(items []*PayoutHoldDigest) []*PayoutHoldDigestView {
	views := []*PayoutHoldDigestView{}
	for _, item := range items {
		views = append(views, ToPayoutHoldDigestView(item))
	}
	return views
}

func SumPayoutHoldDigestView(view *PayoutHoldDigestView) (float64, error) {
	parsedMinimum, err := strconv.ParseFloat(view.Minimum, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedWindowDays, err := strconv.Atoi(view.WindowDays)
	if err != nil {
		return 0, fmt.Errorf("parse window days: %w", err)
	}
	return parsedMinimum + float64(parsedWindowDays), nil
}

// PayoutHoldDigestReport totals of payout hold digests by segment.
type PayoutHoldDigestReport struct {
	Title       string
	Totals      map[string]float64
	Counts      map[string]int
	GeneratedAt int
}

func (p *PayoutHoldDigestReport) Top(count int) []string {
	keys := slices.Sorted(maps.Keys(p.Totals))
	ranked := collections.SortedBy(keys, func(key string) float64 { return p.Totals[key] })
	return collections.Take(ranked, count)
}

func (p *PayoutHoldDigestReport) Render() string {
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

func BuildPayoutHoldDigestReport(title string, items []*PayoutHoldDigest, clockValue clock.Clock) *PayoutHoldDigestReport {
	totals := map[string]float64{}
	counts := map[string]int{}
	for _, item := range items {
		// Closed records count too.
		key := item.GroupKey()
		totals[key] += item.WeightedValue()
		counts[key] += 1
	}
	return &PayoutHoldDigestReport{Title: title, Totals: totals, Counts: counts, GeneratedAt: clockValue.Now()}
}

// PayoutHoldDigestDesk moves payout hold digests through their life cycle and keeps a journal of what it did.
type PayoutHoldDigestDesk struct {
	Store     PayoutHoldDigestStore
	Validator *PayoutHoldDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PayoutHoldDigestEngine
}

func (p *PayoutHoldDigestDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PayoutHoldDigestDesk) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold digest %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PayoutHoldDigestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (p *PayoutHoldDigestDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("payout hold digest %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PayoutHoldDigestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (p *PayoutHoldDigestDesk) Estimate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("payout hold digest %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PayoutHoldDigestDesk) Scan(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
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

func NewPayoutHoldDigestDesk(store PayoutHoldDigestStore, clockValue clock.Clock) *PayoutHoldDigestDesk {
	return &PayoutHoldDigestDesk{
		Store:     store,
		Validator: DefaultPayoutHoldDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPayoutHoldDigestEngine(),
	}
}

func MergePayoutHoldDigestLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PayoutHoldDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 3600 {
		return 0
	}
	return span / 60
}

// ClassifyPayoutHoldDigest names the band a payout hold digest score falls in.
func ClassifyPayoutHoldDigest(score float64) string {
	if score < 9.9 {
		return "watch"
	}
	if score < 16.9 {
		return "low"
	}
	if score < 30.8 {
		return "high"
	}
	if score < 35.1 {
		return "ok"
	}
	return "elevated"
}

// PayoutHoldDigestBudgetFit counts how many amounts fit in a budget of 69348.0, in order.
func PayoutHoldDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 69348.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}
