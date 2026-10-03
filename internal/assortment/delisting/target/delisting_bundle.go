package target

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// DelistingBundleStatus where a delisting bundle is in its life cycle.
type DelistingBundleStatus string

const (
	DelistingBundleStatusRequested DelistingBundleStatus = "requested"
	DelistingBundleStatusGranted   DelistingBundleStatus = "granted"
	DelistingBundleStatusRevoked   DelistingBundleStatus = "revoked"
	DelistingBundleStatusExpired   DelistingBundleStatus = "expired"
)

// DelistingBundle is a delisting bundle. Its code is unique within a tenant.
type DelistingBundle struct {
	Code        string
	Title       string
	PackSize    int
	Cost        float64
	ExternalRef string
	Name        string
	Status      DelistingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (d *DelistingBundle) IsTerminal() bool {
	switch d.Status {
	case DelistingBundleStatusExpired:
		return true
	}
	return false
}

func (d *DelistingBundle) CanMoveTo(next DelistingBundleStatus) bool {
	switch d.Status {
	case DelistingBundleStatusRequested:
		return next == DelistingBundleStatusRevoked
	case DelistingBundleStatusGranted:
		switch next {
		case DelistingBundleStatusRevoked, DelistingBundleStatusExpired:
			return true
		}
		return false
	case DelistingBundleStatusRevoked:
		return next == DelistingBundleStatusExpired
	}
	return false
}

func (d *DelistingBundle) MoveTo(next DelistingBundleStatus) error {
	if !d.CanMoveTo(next) {
		return fmt.Errorf("delisting bundle %v cannot move from %v to %v", d.Code, d.Status, next)
	}
	d.Status = next
	return nil
}

func (d *DelistingBundle) Label() string {
	return fmt.Sprintf("%v [%v]", d.Code, d.Title)
}

func (d *DelistingBundle) WeightedVolume() float64 {
	return math.Round((d.Cost-float64(d.PackSize))*100) / 100
}

func (d *DelistingBundle) Copy() *DelistingBundle {
	return &DelistingBundle{
		Code:        d.Code,
		Title:       d.Title,
		PackSize:    d.PackSize,
		Cost:        d.Cost,
		ExternalRef: d.ExternalRef,
		Name:        d.Name,
		Status:      d.Status,
	}
}

func (d *DelistingBundle) GroupKey() string {
	return text.Normalize(d.Title)
}

// NewDelistingBundle starts a delisting bundle in status requested.
func NewDelistingBundle(code string, title string) *DelistingBundle {
	return &DelistingBundle{
		Code:        code,
		Title:       title,
		PackSize:    0,
		Cost:        0.0,
		ExternalRef: "",
		Name:        "",
		Status:      DelistingBundleStatusRequested,
	}
}

// DelistingBundleRule is a rule a delisting bundle must pass. Check returns its problems, or none.
type DelistingBundleRule interface {
	Check(item *DelistingBundle) []string
}

type DelistingBundleCodeLengthRule struct {
	MaxLength int
}

var _ DelistingBundleRule = (*DelistingBundleCodeLengthRule)(nil)

func (d *DelistingBundleCodeLengthRule) Check(item *DelistingBundle) []string {
	size := len(item.Code)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingBundleAllowedTitleRule struct {
	Allowed []string
}

var _ DelistingBundleRule = (*DelistingBundleAllowedTitleRule)(nil)

func (d *DelistingBundleAllowedTitleRule) Check(item *DelistingBundle) []string {
	if len(d.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(d.Allowed, text.Normalize(item.Title)) {
		return []string{fmt.Sprintf("title %v is too long", item.Title)}
	}
	return []string{}
}

type DelistingBundleTitleLengthRule struct {
	MaxLength int
}

var _ DelistingBundleRule = (*DelistingBundleTitleLengthRule)(nil)

func (d *DelistingBundleTitleLengthRule) Check(item *DelistingBundle) []string {
	size := len(item.Title)
	if size > d.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, d.MaxLength)}
	}
	return []string{}
}

type DelistingBundleRequiredExternalRefRule struct {
	Message string
}

var _ DelistingBundleRule = (*DelistingBundleRequiredExternalRefRule)(nil)

func (d *DelistingBundleRequiredExternalRefRule) Check(item *DelistingBundle) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{d.Message}
	}
	return []string{}
}

type DelistingBundleCostRangeRule struct {
	Min float64
	Max float64
}

var _ DelistingBundleRule = (*DelistingBundleCostRangeRule)(nil)

func (d *DelistingBundleCostRangeRule) Check(item *DelistingBundle) []string {
	value := item.Cost
	problems := []string{}
	if value < d.Min {
		problems = append(problems, fmt.Sprintf("cost %v is below %v", value, d.Min))
	}
	if value > d.Max {
		problems = append(problems, fmt.Sprintf("cost %v is above %v", value, d.Max))
	}
	return problems
}

// DelistingBundleValidator runs every rule of a delisting bundle.
type DelistingBundleValidator struct {
	Rules []DelistingBundleRule
}

func (d *DelistingBundleValidator) Validate(item *DelistingBundle) []string {
	problems := []string{}
	for _, rule := range d.Rules {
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

func (d *DelistingBundleValidator) RequireValid(item *DelistingBundle) error {
	problems := d.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (d *DelistingBundleValidator) ValidateAll(items []*DelistingBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := d.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultDelistingBundleValidator() *DelistingBundleValidator {
	return &DelistingBundleValidator{
		Rules: []DelistingBundleRule{
			&DelistingBundleCodeLengthRule{MaxLength: 16},
			&DelistingBundleAllowedTitleRule{Allowed: []string{"adaptive", "tiered", "lenient"}},
			&DelistingBundleTitleLengthRule{MaxLength: 80},
			&DelistingBundleRequiredExternalRefRule{Message: "delisting bundle needs an entry"},
			&DelistingBundleCostRangeRule{Min: 6.9, Max: 4695.5},
		},
	}
}

// DelistingBundleStore keeps delisting bundles by code.
type DelistingBundleStore interface {
	Find(code string) (*DelistingBundle, bool)
	Save(item *DelistingBundle)
	Remove(code string) bool
	List() []*DelistingBundle
}

// MemoryDelistingBundleStore keeps records in memory, in the order they were first saved.
type MemoryDelistingBundleStore struct {
	Items map[string]*DelistingBundle
	Order []string
}

var _ DelistingBundleStore = (*MemoryDelistingBundleStore)(nil)

func (m *MemoryDelistingBundleStore) Find(code string) (*DelistingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryDelistingBundleStore) Save(item *DelistingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryDelistingBundleStore) Remove(code string) bool {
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

func (m *MemoryDelistingBundleStore) List() []*DelistingBundle {
	out := []*DelistingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryDelistingBundleStore() DelistingBundleStore {
	return &MemoryDelistingBundleStore{Items: map[string]*DelistingBundle{}, Order: []string{}}
}

// CachedDelistingBundleStore serves reads from a short-lived cache in front of another store.
type CachedDelistingBundleStore struct {
	Inner  DelistingBundleStore
	Cache  *cache.TTLCache[*DelistingBundle]
	Hits   int
	Misses int
}

var _ DelistingBundleStore = (*CachedDelistingBundleStore)(nil)

func (c *CachedDelistingBundleStore) Find(code string) (*DelistingBundle, bool) {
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

func (c *CachedDelistingBundleStore) Save(item *DelistingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedDelistingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedDelistingBundleStore) List() []*DelistingBundle {
	return c.Inner.List()
}

func NewCachedDelistingBundleStore(inner DelistingBundleStore, ttl int, clockValue clock.Clock) DelistingBundleStore {
	return &CachedDelistingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*DelistingBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// DelistingBundleQuery selects delisting bundles. Empty fields match all.
type DelistingBundleQuery struct {
	Title       string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (d *DelistingBundleQuery) Matches(item *DelistingBundle) bool {
	if d.Title != "" && text.Normalize(item.Title) != text.Normalize(d.Title) {
		return false
	}
	if item.PackSize < d.MinPackSize {
		return false
	}
	if len(d.Statuses) > 0 && !slices.Contains(d.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (d *DelistingBundleQuery) Apply(items []*DelistingBundle) []*DelistingBundle {
	matched := collections.Filter(items, func(candidate *DelistingBundle) bool { return d.Matches(candidate) })
	if d.Limit > 0 && len(matched) > d.Limit {
		return collections.Take(matched, d.Limit)
	}
	return matched
}

func FindDelistingBundles(store DelistingBundleStore, query *DelistingBundleQuery) []*DelistingBundle {
	return query.Apply(store.List())
}

// DelistingBundleModifier is one step of the delisting bundle calculation.
type DelistingBundleModifier interface {
	Describe() string
	Adjust(item *DelistingBundle, value float64) float64
}

type TitleDelistingBundleAdjuster struct {
	Factors map[string]float64
}

var _ DelistingBundleModifier = (*TitleDelistingBundleAdjuster)(nil)

func (tdba *TitleDelistingBundleAdjuster) Describe() string {
	return "by title"
}

func (tdba *TitleDelistingBundleAdjuster) Adjust(item *DelistingBundle, value float64) float64 {
	factor, ok := tdba.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type DelistingBundlePackSizeOffsetAdjuster struct {
	Weight float64
}

var _ DelistingBundleModifier = (*DelistingBundlePackSizeOffsetAdjuster)(nil)

func (d *DelistingBundlePackSizeOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus pack size times %v", d.Weight)
}

func (d *DelistingBundlePackSizeOffsetAdjuster) Adjust(item *DelistingBundle, value float64) float64 {
	return value + float64(item.PackSize)*d.Weight
}

type RoundingDelistingBundleAdjuster struct {
	Step float64
}

var _ DelistingBundleModifier = (*RoundingDelistingBundleAdjuster)(nil)

func (r *RoundingDelistingBundleAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingDelistingBundleAdjuster) Adjust(item *DelistingBundle, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type MinimumDelistingBundleAdjuster struct {
	Minimum float64
}

var _ DelistingBundleModifier = (*MinimumDelistingBundleAdjuster)(nil)

func (m *MinimumDelistingBundleAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumDelistingBundleAdjuster) Adjust(item *DelistingBundle, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapDelistingBundleAdjuster struct {
	Cap float64
}

var _ DelistingBundleModifier = (*CapDelistingBundleAdjuster)(nil)

func (c *CapDelistingBundleAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapDelistingBundleAdjuster) Adjust(item *DelistingBundle, value float64) float64 {
	return min(value, c.Cap)
}

// DelistingBundleEngine runs the delisting bundle steps in order and keeps a trace of each.
type DelistingBundleEngine struct {
	Steps   []DelistingBundleModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (d *DelistingBundleEngine) Evaluate(item *DelistingBundle) float64 {
	current := item.WeightedVolume()
	d.Trace = []string{}
	for _, step := range d.Steps {
		next := step.Adjust(item, current)
		d.Trace = append(d.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, d.Floor, d.Ceiling)
}

func (d *DelistingBundleEngine) Explain() string {
	return strings.Join(d.Trace, "\n")
}

func (d *DelistingBundleEngine) EvaluateAll(items []*DelistingBundle) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = d.Evaluate(item)
	}
	return results
}

func DefaultDelistingBundleEngine() *DelistingBundleEngine {
	return &DelistingBundleEngine{
		Steps: []DelistingBundleModifier{
			&TitleDelistingBundleAdjuster{
				Factors: map[string]float64{"east": 0.87, "central": 1.15, "online": 0.7},
			},
			&DelistingBundlePackSizeOffsetAdjuster{Weight: 1.96},
			&RoundingDelistingBundleAdjuster{Step: 0.5},
			&MinimumDelistingBundleAdjuster{Minimum: 37.4},
			&CapDelistingBundleAdjuster{Cap: 16381.0},
		},
		Trace:   []string{},
		Floor:   4.6,
		Ceiling: 23433.3,
	}
}

// DelistingBundleDesk moves delisting bundles through their life cycle and keeps a journal of what it did.
type DelistingBundleDesk struct {
	Store     DelistingBundleStore
	Validator *DelistingBundleValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *DelistingBundleEngine
}

func (d *DelistingBundleDesk) note(message string) {
	d.Journal = append(d.Journal, fmt.Sprintf("%v %v", d.Clock.Now(), message))
}

func (d *DelistingBundleDesk) Advance(code string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting bundle %v not found", code)
	}
	if err := d.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(DelistingBundleStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (d *DelistingBundleDesk) Complete(code string, reason string) error {
	item, ok := d.Store.Find(code)
	if !ok {
		return fmt.Errorf("delisting bundle %v not found", code)
	}
	if item.IsTerminal() {
		d.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(DelistingBundleStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	d.Store.Save(item)
	d.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (d *DelistingBundleDesk) Quote(code string) (float64, error) {
	item, ok := d.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("delisting bundle %v not found", code)
	}
	result := d.Engine.Evaluate(item)
	d.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (d *DelistingBundleDesk) Sweep(cutoff int) int {
	changed := 0
	for _, item := range d.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := d.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		d.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewDelistingBundleDesk(store DelistingBundleStore, clockValue clock.Clock) *DelistingBundleDesk {
	return &DelistingBundleDesk{
		Store:     store,
		Validator: DefaultDelistingBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultDelistingBundleEngine(),
	}
}

func MergeDelistingBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbeDelistingBundle runs the default retry policy against a probe that succeeds late.
func ProbeDelistingBundle() int {
	policy := retry.DefaultPolicy("delisting-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func DelistingBundleSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 60 {
		return 0
	}
	return span / 3600
}
