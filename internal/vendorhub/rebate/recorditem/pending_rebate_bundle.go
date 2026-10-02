package recorditem

import (
	"fmt"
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

// PendingRebateBundleStatus where a pending rebate bundle is in its life cycle.
type PendingRebateBundleStatus string

const (
	PendingRebateBundleStatusRequested PendingRebateBundleStatus = "requested"
	PendingRebateBundleStatusGranted   PendingRebateBundleStatus = "granted"
	PendingRebateBundleStatusRevoked   PendingRebateBundleStatus = "revoked"
	PendingRebateBundleStatusExpired   PendingRebateBundleStatus = "expired"
)

// PendingRebateBundle is the record of a pending rebate bundle and its current status.
type PendingRebateBundle struct {
	Code      string
	Name      string
	SKU       string
	Summary   string
	Region    string
	Phone     string
	ExpiresAt int
	Status    PendingRebateBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PendingRebateBundle) IsTerminal() bool {
	switch p.Status {
	case PendingRebateBundleStatusExpired:
		return true
	}
	return false
}

func (p *PendingRebateBundle) CanMoveTo(next PendingRebateBundleStatus) bool {
	switch p.Status {
	case PendingRebateBundleStatusRequested:
		return next == PendingRebateBundleStatusGranted
	case PendingRebateBundleStatusGranted:
		return next == PendingRebateBundleStatusExpired
	case PendingRebateBundleStatusRevoked:
		return next == PendingRebateBundleStatusExpired
	}
	return false
}

func (p *PendingRebateBundle) MoveTo(next PendingRebateBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("pending rebate bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (p *PendingRebateBundle) Label() string {
	return fmt.Sprintf("%v %v", "pending rebate bundle", p.Code)
}

func (p *PendingRebateBundle) MeasuredValue() float64 {
	return float64(p.ExpiresAt)
}

func (p *PendingRebateBundle) Copy() *PendingRebateBundle {
	return &PendingRebateBundle{
		Code:      p.Code,
		Name:      p.Name,
		SKU:       p.SKU,
		Summary:   p.Summary,
		Region:    p.Region,
		Phone:     p.Phone,
		ExpiresAt: p.ExpiresAt,
		Status:    p.Status,
	}
}

func (p *PendingRebateBundle) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPendingRebateBundle starts a pending rebate bundle in status requested.
func NewPendingRebateBundle(code string, name string) *PendingRebateBundle {
	return &PendingRebateBundle{
		Code:      code,
		Name:      name,
		SKU:       "",
		Summary:   "",
		Region:    "",
		Phone:     "",
		ExpiresAt: 0,
		Status:    PendingRebateBundleStatusRequested,
	}
}

// PendingRebateBundleRule is a rule a pending rebate bundle must pass. Check returns its problems, or none.
type PendingRebateBundleRule interface {
	Check(item *PendingRebateBundle) []string
}

type PendingRebateBundleNameLengthRule struct {
	MaxLength int
}

var _ PendingRebateBundleRule = (*PendingRebateBundleNameLengthRule)(nil)

func (p *PendingRebateBundleNameLengthRule) Check(item *PendingRebateBundle) []string {
	size := len(item.Name)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PendingRebateBundleRequiredSummaryRule struct {
	Message string
}

var _ PendingRebateBundleRule = (*PendingRebateBundleRequiredSummaryRule)(nil)

func (p *PendingRebateBundleRequiredSummaryRule) Check(item *PendingRebateBundle) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PendingRebateBundleCodePrefixRule struct {
	Prefix string
}

var _ PendingRebateBundleRule = (*PendingRebateBundleCodePrefixRule)(nil)

func (p *PendingRebateBundleCodePrefixRule) Check(item *PendingRebateBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(p.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", p.Prefix)}
	}
	return []string{}
}

// PendingRebateBundleValidator runs every rule of a pending rebate bundle.
type PendingRebateBundleValidator struct {
	Rules []PendingRebateBundleRule
}

func (p *PendingRebateBundleValidator) Validate(item *PendingRebateBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PendingRebateBundleValidator) RequireValid(item *PendingRebateBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PendingRebateBundleValidator) ValidateAll(items []*PendingRebateBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPendingRebateBundleValidator() *PendingRebateBundleValidator {
	return &PendingRebateBundleValidator{
		Rules: []PendingRebateBundleRule{
			&PendingRebateBundleNameLengthRule{MaxLength: 3600},
			&PendingRebateBundleRequiredSummaryRule{Message: "pending rebate bundle needs a value"},
			&PendingRebateBundleCodePrefixRule{Prefix: "X"},
		},
	}
}

// PendingRebateBundleStore keeps pending rebate bundles by code.
type PendingRebateBundleStore interface {
	Find(code string) (*PendingRebateBundle, bool)
	Save(item *PendingRebateBundle)
	Remove(code string) bool
	List() []*PendingRebateBundle
}

// MemoryPendingRebateBundleStore keeps records in memory, in the order they were first saved.
type MemoryPendingRebateBundleStore struct {
	Items map[string]*PendingRebateBundle
	Order []string
}

var _ PendingRebateBundleStore = (*MemoryPendingRebateBundleStore)(nil)

func (m *MemoryPendingRebateBundleStore) Find(code string) (*PendingRebateBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPendingRebateBundleStore) Save(item *PendingRebateBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPendingRebateBundleStore) Remove(code string) bool {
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

func (m *MemoryPendingRebateBundleStore) List() []*PendingRebateBundle {
	out := []*PendingRebateBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPendingRebateBundleStore() PendingRebateBundleStore {
	return &MemoryPendingRebateBundleStore{Items: map[string]*PendingRebateBundle{}, Order: []string{}}
}

// CachedPendingRebateBundleStore serves reads from a short-lived cache in front of another store.
type CachedPendingRebateBundleStore struct {
	Inner  PendingRebateBundleStore
	Cache  *cache.TTLCache[*PendingRebateBundle]
	Hits   int
	Misses int
}

var _ PendingRebateBundleStore = (*CachedPendingRebateBundleStore)(nil)

func (c *CachedPendingRebateBundleStore) Find(code string) (*PendingRebateBundle, bool) {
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

func (c *CachedPendingRebateBundleStore) Save(item *PendingRebateBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPendingRebateBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPendingRebateBundleStore) List() []*PendingRebateBundle {
	return c.Inner.List()
}

func NewCachedPendingRebateBundleStore(inner PendingRebateBundleStore, ttl int, clockValue clock.Clock) PendingRebateBundleStore {
	return &CachedPendingRebateBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PendingRebateBundle](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PendingRebateBundleQuery selects pending rebate bundles. Empty fields match all.
type PendingRebateBundleQuery struct {
	Region       string
	MinExpiresAt int
	Statuses     []string
	Limit        int
}

func (p *PendingRebateBundleQuery) Matches(item *PendingRebateBundle) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.ExpiresAt < p.MinExpiresAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PendingRebateBundleQuery) Apply(items []*PendingRebateBundle) []*PendingRebateBundle {
	matched := collections.Filter(items, func(candidate *PendingRebateBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPendingRebateBundles(store PendingRebateBundleStore, query *PendingRebateBundleQuery) []*PendingRebateBundle {
	return query.Apply(store.List())
}

// PendingRebateBundleAdjuster is one step of the pending rebate bundle calculation.
type PendingRebateBundleAdjuster interface {
	Describe() string
	Adjust(item *PendingRebateBundle, value float64) float64
}

type TieredPendingRebateBundleAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ PendingRebateBundleAdjuster = (*TieredPendingRebateBundleAdjuster)(nil)

func (tprba *TieredPendingRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tprba.Bounds))
}

func (tprba *TieredPendingRebateBundleAdjuster) Adjust(item *PendingRebateBundle, value float64) float64 {
	for index := range len(tprba.Bounds) {
		if value <= tprba.Bounds[index] && index < len(tprba.Rates) {
			return value * tprba.Rates[index]
		}
	}
	return value
}

type RoundingPendingRebateBundleAdjuster struct {
	Step float64
}

var _ PendingRebateBundleAdjuster = (*RoundingPendingRebateBundleAdjuster)(nil)

func (r *RoundingPendingRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPendingRebateBundleAdjuster) Adjust(item *PendingRebateBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type FlaggedPendingRebateBundleAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PendingRebateBundleAdjuster = (*FlaggedPendingRebateBundleAdjuster)(nil)

func (f *FlaggedPendingRebateBundleAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPendingRebateBundleAdjuster) Adjust(item *PendingRebateBundle, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type RegionPendingRebateBundleAdjuster struct {
	Factors map[string]float64
}

var _ PendingRebateBundleAdjuster = (*RegionPendingRebateBundleAdjuster)(nil)

func (r *RegionPendingRebateBundleAdjuster) Describe() string {
	return "by region"
}

func (r *RegionPendingRebateBundleAdjuster) Adjust(item *PendingRebateBundle, value float64) float64 {
	factor, ok := r.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PendingRebateBundleExpiresAtOffsetAdjuster struct {
	Weight float64
}

var _ PendingRebateBundleAdjuster = (*PendingRebateBundleExpiresAtOffsetAdjuster)(nil)

func (p *PendingRebateBundleExpiresAtOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus expires at times %v", p.Weight)
}

func (p *PendingRebateBundleExpiresAtOffsetAdjuster) Adjust(item *PendingRebateBundle, value float64) float64 {
	return value + float64(item.ExpiresAt)*p.Weight
}

// PendingRebateBundleEngine runs the pending rebate bundle steps in order and keeps a trace of each.
type PendingRebateBundleEngine struct {
	Steps   []PendingRebateBundleAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PendingRebateBundleEngine) Compute(item *PendingRebateBundle) float64 {
	current := item.MeasuredValue()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PendingRebateBundleEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PendingRebateBundleEngine) EvaluateAll(items []*PendingRebateBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Compute(item)
	}
	return results
}

func DefaultPendingRebateBundleEngine(flagsValue *flags.Registry) *PendingRebateBundleEngine {
	return &PendingRebateBundleEngine{
		Steps: []PendingRebateBundleAdjuster{
			&TieredPendingRebateBundleAdjuster{Bounds: []float64{8307.0, 8964.0}, Rates: []float64{0.81, 0.83}},
			&RoundingPendingRebateBundleAdjuster{Step: 0.1},
			&FlaggedPendingRebateBundleAdjuster{
				Flags:   flagsValue,
				Flag:    "pending-rebate-bundle-manual",
				Percent: -0.2,
			},
			&RegionPendingRebateBundleAdjuster{
				Factors: map[string]float64{"retail": 0.81, "central": 0.98, "south": 1.12},
			},
			&PendingRebateBundleExpiresAtOffsetAdjuster{Weight: 1.82},
		},
		Trace:   []string{},
		Floor:   4.0,
		Ceiling: 89958.3,
	}
}

// PendingRebateBundleView how screens and exports show a pending rebate bundle.
type PendingRebateBundleView struct {
	Code          string
	Name          string
	SKU           string
	SummaryText   string
	RegionText    string
	Phone         string
	ExpiresAtText string
	StatusLabel   string
}

func ToPendingRebateBundleView(item *PendingRebateBundle) *PendingRebateBundleView {
	return &PendingRebateBundleView{
		Code:          item.Code,
		Name:          item.Name,
		SKU:           item.SKU,
		SummaryText:   text.Truncate(item.Summary, 40),
		RegionText:    item.Region,
		Phone:         item.Phone,
		ExpiresAtText: strconv.Itoa(item.ExpiresAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPendingRebateBundleViews(items []*PendingRebateBundle) []*PendingRebateBundleView {
	views := []*PendingRebateBundleView{}
	for _, item := range items {
		views = append(views, ToPendingRebateBundleView(item))
	}
	return views
}

func SumPendingRebateBundleView(view *PendingRebateBundleView) (float64, error) {
	parsedExpiresAt, err := strconv.Atoi(view.ExpiresAtText)
	if err != nil {
		return 0, fmt.Errorf("parse expires at: %w", err)
	}
	return float64(parsedExpiresAt), nil
}

// PendingRebateBundleDesk moves pending rebate bundles through their life cycle and keeps a journal of what
// it did.
type PendingRebateBundleDesk struct {
	Store     PendingRebateBundleStore
	Validator *PendingRebateBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PendingRebateBundleEngine
}

func (p *PendingRebateBundleDesk) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PendingRebateBundleDesk) Open(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending rebate bundle %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PendingRebateBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PendingRebateBundleDesk) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("pending rebate bundle %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PendingRebateBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PendingRebateBundleDesk) Evaluate(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("pending rebate bundle %v not found", code)
	}
	result := p.Engine.Compute(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PendingRebateBundleDesk) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.ExpiresAt > cutoff {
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

func NewPendingRebateBundleDesk(store PendingRebateBundleStore, clockValue clock.Clock, flagsValue *flags.Registry) *PendingRebateBundleDesk {
	return &PendingRebateBundleDesk{
		Store:     store,
		Validator: DefaultPendingRebateBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPendingRebateBundleEngine(flagsValue),
	}
}

// NormalizePendingRebateBundleCode puts a pending rebate bundle code in its canonical PRB- form.
func NormalizePendingRebateBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "PRB-") {
		return clean
	}
	return fmt.Sprintf("PRB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergePendingRebateBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
