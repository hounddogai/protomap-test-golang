package entry

import (
	"fmt"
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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// ManualListingQualityDigestStatus where a manual listing quality digest is in its life cycle.
type ManualListingQualityDigestStatus string

const (
	ManualListingQualityDigestStatusIdle     ManualListingQualityDigestStatus = "idle"
	ManualListingQualityDigestStatusWarming  ManualListingQualityDigestStatus = "warming"
	ManualListingQualityDigestStatusReady    ManualListingQualityDigestStatus = "ready"
	ManualListingQualityDigestStatusDraining ManualListingQualityDigestStatus = "draining"
	ManualListingQualityDigestStatusStopped  ManualListingQualityDigestStatus = "stopped"
)

// ManualListingQualityDigest is a manual listing quality digest. Its code is unique within a tenant.
type ManualListingQualityDigest struct {
	Code         string
	Label        string
	ReorderPoint int
	Minimum      float64
	Tags         []string
	EndsAt       int
	TaxCode      string
	PromoCode    string
	Maximum      float64
	DiscountRate float64
	BasketSize   int
	Status       ManualListingQualityDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *ManualListingQualityDigest) IsTerminal() bool {
	switch m.Status {
	case ManualListingQualityDigestStatusStopped:
		return true
	}
	return false
}

func (m *ManualListingQualityDigest) CanMoveTo(next ManualListingQualityDigestStatus) bool {
	switch m.Status {
	case ManualListingQualityDigestStatusIdle:
		switch next {
		case ManualListingQualityDigestStatusDraining, ManualListingQualityDigestStatusStopped:
			return true
		}
		return false
	case ManualListingQualityDigestStatusWarming:
		switch next {
		case ManualListingQualityDigestStatusReady:
			return true
		}
		return false
	case ManualListingQualityDigestStatusReady:
		switch next {
		case ManualListingQualityDigestStatusDraining, ManualListingQualityDigestStatusStopped:
			return true
		}
		return false
	case ManualListingQualityDigestStatusDraining:
		switch next {
		case ManualListingQualityDigestStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (m *ManualListingQualityDigest) MoveTo(next ManualListingQualityDigestStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("manual listing quality digest %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.EndsAt = int(time.Now().Unix())
	return nil
}

func (m *ManualListingQualityDigest) DisplayLabel() string {
	return fmt.Sprintf("%v / %v", m.Code, m.Label)
}

func (m *ManualListingQualityDigest) HasTag(tag string) bool {
	for _, candidate := range m.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (m *ManualListingQualityDigest) NetTotal() float64 {
	return math.Round((float64(m.EndsAt)+m.DiscountRate)*100) / 100
}

func (m *ManualListingQualityDigest) Copy() *ManualListingQualityDigest {
	return &ManualListingQualityDigest{
		Code:         m.Code,
		Label:        m.Label,
		ReorderPoint: m.ReorderPoint,
		Minimum:      m.Minimum,
		Tags:         m.Tags,
		EndsAt:       m.EndsAt,
		TaxCode:      m.TaxCode,
		PromoCode:    m.PromoCode,
		Maximum:      m.Maximum,
		DiscountRate: m.DiscountRate,
		BasketSize:   m.BasketSize,
		Status:       m.Status,
	}
}

func (m *ManualListingQualityDigest) GroupKey() string {
	return text.Normalize(m.Label)
}

// NewManualListingQualityDigest starts a manual listing quality digest in status idle.
func NewManualListingQualityDigest(code string, label string) *ManualListingQualityDigest {
	return &ManualListingQualityDigest{
		Code:         code,
		Label:        label,
		ReorderPoint: 0,
		Minimum:      0.0,
		Tags:         []string{},
		EndsAt:       0,
		TaxCode:      "",
		PromoCode:    "",
		Maximum:      0.0,
		DiscountRate: 0.0,
		BasketSize:   0,
		Status:       ManualListingQualityDigestStatusIdle,
	}
}

// ManualListingQualityDigestRule is a rule a manual listing quality digest must pass. Check returns its
// problems, or none.
type ManualListingQualityDigestRule interface {
	Check(item *ManualListingQualityDigest) []string
}

type ManualListingQualityDigestMaximumRangeRule struct {
	Min float64
	Max float64
}

var _ ManualListingQualityDigestRule = (*ManualListingQualityDigestMaximumRangeRule)(nil)

func (m *ManualListingQualityDigestMaximumRangeRule) Check(item *ManualListingQualityDigest) []string {
	value := item.Maximum
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("maximum %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("maximum %v is above %v", value, m.Max))
	}
	return problems
}

type ManualListingQualityDigestCodePrefixRule struct {
	Prefix string
}

var _ ManualListingQualityDigestRule = (*ManualListingQualityDigestCodePrefixRule)(nil)

func (m *ManualListingQualityDigestCodePrefixRule) Check(item *ManualListingQualityDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type ManualListingQualityDigestCodeLengthRule struct {
	MaxLength int
}

var _ ManualListingQualityDigestRule = (*ManualListingQualityDigestCodeLengthRule)(nil)

func (m *ManualListingQualityDigestCodeLengthRule) Check(item *ManualListingQualityDigest) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type ManualListingQualityDigestMinimumRangeRule struct {
	Min float64
	Max float64
}

var _ ManualListingQualityDigestRule = (*ManualListingQualityDigestMinimumRangeRule)(nil)

func (m *ManualListingQualityDigestMinimumRangeRule) Check(item *ManualListingQualityDigest) []string {
	value := item.Minimum
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("minimum %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("minimum %v is above %v", value, m.Max))
	}
	return problems
}

// ManualListingQualityDigestValidator runs every rule of a manual listing quality digest.
type ManualListingQualityDigestValidator struct {
	Rules []ManualListingQualityDigestRule
}

func (m *ManualListingQualityDigestValidator) Validate(item *ManualListingQualityDigest) []string {
	problems := []string{}
	for _, rule := range m.Rules {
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

func (m *ManualListingQualityDigestValidator) RequireValid(item *ManualListingQualityDigest) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *ManualListingQualityDigestValidator) ValidateAll(items []*ManualListingQualityDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultManualListingQualityDigestValidator() *ManualListingQualityDigestValidator {
	return &ManualListingQualityDigestValidator{
		Rules: []ManualListingQualityDigestRule{
			&ManualListingQualityDigestMaximumRangeRule{Min: 0.1, Max: 3636.2},
			&ManualListingQualityDigestCodePrefixRule{Prefix: "REF"},
			&ManualListingQualityDigestCodeLengthRule{MaxLength: 64},
			&ManualListingQualityDigestMinimumRangeRule{Min: 5.5, Max: 2143.2},
		},
	}
}

// ManualListingQualityDigestStore keeps manual listing quality digests by code.
type ManualListingQualityDigestStore interface {
	Find(code string) (*ManualListingQualityDigest, bool)
	Save(item *ManualListingQualityDigest)
	Remove(code string) bool
	List() []*ManualListingQualityDigest
}

// MemoryManualListingQualityDigestStore keeps records in memory, in the order they were first saved.
type MemoryManualListingQualityDigestStore struct {
	Items map[string]*ManualListingQualityDigest
	Order []string
}

var _ ManualListingQualityDigestStore = (*MemoryManualListingQualityDigestStore)(nil)

func (m *MemoryManualListingQualityDigestStore) Find(code string) (*ManualListingQualityDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryManualListingQualityDigestStore) Save(item *ManualListingQualityDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryManualListingQualityDigestStore) Remove(code string) bool {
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

func (m *MemoryManualListingQualityDigestStore) List() []*ManualListingQualityDigest {
	out := []*ManualListingQualityDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryManualListingQualityDigestStore() ManualListingQualityDigestStore {
	return &MemoryManualListingQualityDigestStore{
		Items: map[string]*ManualListingQualityDigest{},
		Order: []string{},
	}
}

// CachedManualListingQualityDigestStore serves reads from a short-lived cache in front of another store.
type CachedManualListingQualityDigestStore struct {
	Inner  ManualListingQualityDigestStore
	Cache  *cache.TTLCache[*ManualListingQualityDigest]
	Hits   int
	Misses int
}

var _ ManualListingQualityDigestStore = (*CachedManualListingQualityDigestStore)(nil)

func (c *CachedManualListingQualityDigestStore) Find(code string) (*ManualListingQualityDigest, bool) {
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

func (c *CachedManualListingQualityDigestStore) Save(item *ManualListingQualityDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedManualListingQualityDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedManualListingQualityDigestStore) List() []*ManualListingQualityDigest {
	return c.Inner.List()
}

func NewCachedManualListingQualityDigestStore(inner ManualListingQualityDigestStore, ttl int, clockValue clock.Clock) ManualListingQualityDigestStore {
	return &CachedManualListingQualityDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*ManualListingQualityDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// ManualListingQualityDigestQuery selects manual listing quality digests. Empty fields match all.
type ManualListingQualityDigestQuery struct {
	Label     string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (m *ManualListingQualityDigestQuery) Matches(item *ManualListingQualityDigest) bool {
	if m.Label != "" && text.Normalize(item.Label) != text.Normalize(m.Label) {
		return false
	}
	if item.EndsAt < m.MinEndsAt {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *ManualListingQualityDigestQuery) Apply(items []*ManualListingQualityDigest) []*ManualListingQualityDigest {
	matched := collections.Filter(items, func(candidate *ManualListingQualityDigest) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindManualListingQualityDigests(store ManualListingQualityDigestStore, query *ManualListingQualityDigestQuery) []*ManualListingQualityDigest {
	return query.Apply(store.List())
}

// ManualListingQualityDigestStep is one step of the manual listing quality digest calculation.
type ManualListingQualityDigestStep interface {
	Describe() string
	Adjust(item *ManualListingQualityDigest, value float64) float64
}

type ManualListingQualityDigestMaximumOffsetAdjuster struct {
	Weight float64
}

var _ ManualListingQualityDigestStep = (*ManualListingQualityDigestMaximumOffsetAdjuster)(nil)

func (m *ManualListingQualityDigestMaximumOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus maximum times %v", m.Weight)
}

func (m *ManualListingQualityDigestMaximumOffsetAdjuster) Adjust(item *ManualListingQualityDigest, value float64) float64 {
	return value + item.Maximum*m.Weight
}

type LabelManualListingQualityDigestAdjuster struct {
	Factors map[string]float64
}

var _ ManualListingQualityDigestStep = (*LabelManualListingQualityDigestAdjuster)(nil)

func (l *LabelManualListingQualityDigestAdjuster) Describe() string {
	return "by label"
}

func (l *LabelManualListingQualityDigestAdjuster) Adjust(item *ManualListingQualityDigest, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentManualListingQualityDigestAdjuster struct {
	Percent float64
}

var _ ManualListingQualityDigestStep = (*PercentManualListingQualityDigestAdjuster)(nil)

func (p *PercentManualListingQualityDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentManualListingQualityDigestAdjuster) Adjust(item *ManualListingQualityDigest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedManualListingQualityDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ ManualListingQualityDigestStep = (*FlaggedManualListingQualityDigestAdjuster)(nil)

func (f *FlaggedManualListingQualityDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedManualListingQualityDigestAdjuster) Adjust(item *ManualListingQualityDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapManualListingQualityDigestAdjuster struct {
	Cap float64
}

var _ ManualListingQualityDigestStep = (*CapManualListingQualityDigestAdjuster)(nil)

func (c *CapManualListingQualityDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapManualListingQualityDigestAdjuster) Adjust(item *ManualListingQualityDigest, value float64) float64 {
	return min(value, c.Cap)
}

// ManualListingQualityDigestEngine runs the manual listing quality digest steps in order and keeps a trace of
// each.
type ManualListingQualityDigestEngine struct {
	Steps   []ManualListingQualityDigestStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *ManualListingQualityDigestEngine) Run(item *ManualListingQualityDigest) float64 {
	current := item.NetTotal()
	m.Trace = []string{}
	for index := range len(m.Steps) {
		step := m.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			m.Trace = append(m.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < m.Floor {
		return m.Floor
	}
	if current > m.Ceiling {
		return m.Ceiling
	}
	return current
}

func (m *ManualListingQualityDigestEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *ManualListingQualityDigestEngine) EvaluateAll(items []*ManualListingQualityDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultManualListingQualityDigestEngine(flagsValue *flags.Registry) *ManualListingQualityDigestEngine {
	return &ManualListingQualityDigestEngine{
		Steps: []ManualListingQualityDigestStep{
			&ManualListingQualityDigestMaximumOffsetAdjuster{Weight: 0.18},
			&LabelManualListingQualityDigestAdjuster{Factors: map[string]float64{"east": 1.01, "retail": 0.78}},
			&PercentManualListingQualityDigestAdjuster{Percent: 1.3},
			&FlaggedManualListingQualityDigestAdjuster{
				Flags:   flagsValue,
				Flag:    "manual-listing-quality-digest-seasonal",
				Percent: 6.5,
			},
			&CapManualListingQualityDigestAdjuster{Cap: 18807.0},
		},
		Trace:   []string{},
		Floor:   1.8,
		Ceiling: 83586.4,
	}
}

// ManualListingQualityDigestView how screens and exports show a manual listing quality digest.
type ManualListingQualityDigestView struct {
	Code         string
	Label        string
	ReorderPoint string
	MinimumText  string
	EndsAt       string
	TaxCode      string
	PromoCode    string
	Maximum      string
	DiscountRate string
	BasketSize   string
	StatusLabel  string
}

func ToManualListingQualityDigestView(item *ManualListingQualityDigest) *ManualListingQualityDigestView {
	return &ManualListingQualityDigestView{
		Code:         text.Truncate(item.Code, 64),
		Label:        item.Label,
		ReorderPoint: strconv.Itoa(item.ReorderPoint),
		MinimumText:  strconv.FormatFloat(item.Minimum, 'f', 2, 64),
		EndsAt:       strconv.Itoa(item.EndsAt),
		TaxCode:      item.TaxCode,
		PromoCode:    item.PromoCode,
		Maximum:      strconv.FormatFloat(item.Maximum, 'f', 2, 64),
		DiscountRate: strconv.FormatFloat(item.DiscountRate, 'f', 2, 64),
		BasketSize:   strconv.Itoa(item.BasketSize),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToManualListingQualityDigestViews(items []*ManualListingQualityDigest) []*ManualListingQualityDigestView {
	views := []*ManualListingQualityDigestView{}
	for _, item := range items {
		views = append(views, ToManualListingQualityDigestView(item))
	}
	return views
}

func SumManualListingQualityDigestView(view *ManualListingQualityDigestView) (float64, error) {
	parsedReorderPoint, err := strconv.Atoi(view.ReorderPoint)
	if err != nil {
		return 0, fmt.Errorf("parse reorder point: %w", err)
	}
	parsedMinimum, err := strconv.ParseFloat(view.MinimumText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse minimum: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedReorderPoint) + parsedMinimum + float64(parsedEndsAt), nil
}

// ManualListingQualityDigestCoordinator moves manual listing quality digests through their life cycle and
// keeps a journal of what it did.
type ManualListingQualityDigestCoordinator struct {
	Store     ManualListingQualityDigestStore
	Validator *ManualListingQualityDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *ManualListingQualityDigestEngine
}

func (m *ManualListingQualityDigestCoordinator) note(message string) {
	m.Journal = append(m.Journal, fmt.Sprintf("%v %v", m.Clock.Now(), message))
}

func (m *ManualListingQualityDigestCoordinator) Start(code string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual listing quality digest %v not found", code)
	}
	if err := m.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(ManualListingQualityDigestStatusWarming); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is warming", code))
	return nil
}

func (m *ManualListingQualityDigestCoordinator) Complete(code string, reason string) error {
	item, ok := m.Store.Find(code)
	if !ok {
		return fmt.Errorf("manual listing quality digest %v not found", code)
	}
	if item.IsTerminal() {
		m.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(ManualListingQualityDigestStatusStopped); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	m.Store.Save(item)
	m.note(fmt.Sprintf("%v is stopped: %v", code, reason))
	return nil
}

func (m *ManualListingQualityDigestCoordinator) Quote(code string) (float64, error) {
	item, ok := m.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("manual listing quality digest %v not found", code)
	}
	result := m.Engine.Run(item)
	m.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (m *ManualListingQualityDigestCoordinator) Audit(cutoff int) int {
	changed := 0
	for _, item := range m.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := m.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		m.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewManualListingQualityDigestCoordinator(store ManualListingQualityDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *ManualListingQualityDigestCoordinator {
	return &ManualListingQualityDigestCoordinator{
		Store:     store,
		Validator: DefaultManualListingQualityDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultManualListingQualityDigestEngine(flagsValue),
	}
}

func ManualListingQualityDigestBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// ManualListingQualityDigestBudgetFit counts how many amounts fit in a budget of 28534.0, in order.
func ManualListingQualityDigestBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 28534.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func ManualListingQualityDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 10)) * 1.22
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// NormalizeManualListingQualityDigestCode puts a manual listing quality digest code in its canonical MLQD-
// form.
func NormalizeManualListingQualityDigestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MLQD-") {
		return clean
	}
	return fmt.Sprintf("MLQD-%v", strings.ReplaceAll(clean, " ", "-"))
}
