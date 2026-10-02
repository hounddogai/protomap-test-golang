// Package manifest holds the global dispute manifest records of vendorhub's dispute work, and the rules,
// stores, and calculations around them.
package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalDisputeManifestStatus where a global dispute manifest is in its life cycle.
type GlobalDisputeManifestStatus string

const (
	GlobalDisputeManifestStatusPlanned    GlobalDisputeManifestStatus = "planned"
	GlobalDisputeManifestStatusScheduled  GlobalDisputeManifestStatus = "scheduled"
	GlobalDisputeManifestStatusInProgress GlobalDisputeManifestStatus = "in_progress"
	GlobalDisputeManifestStatusCompleted  GlobalDisputeManifestStatus = "completed"
	GlobalDisputeManifestStatusCancelled  GlobalDisputeManifestStatus = "cancelled"
)

// GlobalDisputeManifest is one global dispute manifest, with what the planners need to act on it.
type GlobalDisputeManifest struct {
	Code    string
	Name    string
	StoreID string
	SKU     string
	Brand   string
	Aisle   string
	Phone   string
	Amount  float64
	Status  GlobalDisputeManifestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDisputeManifest) IsTerminal() bool {
	switch g.Status {
	case GlobalDisputeManifestStatusCancelled:
		return true
	}
	return false
}

func (g *GlobalDisputeManifest) CanMoveTo(next GlobalDisputeManifestStatus) bool {
	switch g.Status {
	case GlobalDisputeManifestStatusPlanned:
		return next == GlobalDisputeManifestStatusCompleted || next == GlobalDisputeManifestStatusCancelled
	case GlobalDisputeManifestStatusScheduled:
		switch next {
		case GlobalDisputeManifestStatusInProgress:
			return true
		}
		return false
	case GlobalDisputeManifestStatusInProgress:
		return next == GlobalDisputeManifestStatusCompleted || next == GlobalDisputeManifestStatusCancelled
	case GlobalDisputeManifestStatusCompleted:
		switch next {
		case GlobalDisputeManifestStatusCancelled:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalDisputeManifest) MoveTo(next GlobalDisputeManifestStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global dispute manifest %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalDisputeManifest) Label() string {
	return fmt.Sprintf("%v [%v]", g.Code, g.Name)
}

func (g *GlobalDisputeManifest) MeasuredValue() float64 {
	return g.Amount
}

func (g *GlobalDisputeManifest) Copy() *GlobalDisputeManifest {
	return &GlobalDisputeManifest{
		Code:    g.Code,
		Name:    g.Name,
		StoreID: g.StoreID,
		SKU:     g.SKU,
		Brand:   g.Brand,
		Aisle:   g.Aisle,
		Phone:   g.Phone,
		Amount:  g.Amount,
		Status:  g.Status,
	}
}

func (g *GlobalDisputeManifest) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalDisputeManifest starts a global dispute manifest in status planned.
func NewGlobalDisputeManifest(code string, name string) *GlobalDisputeManifest {
	return &GlobalDisputeManifest{
		Code:    code,
		Name:    name,
		StoreID: "",
		SKU:     "",
		Brand:   "",
		Aisle:   "",
		Phone:   "",
		Amount:  0.0,
		Status:  GlobalDisputeManifestStatusPlanned,
	}
}

// GlobalDisputeManifestRule is a rule a global dispute manifest must pass. Check returns its problems, or
// none.
type GlobalDisputeManifestRule interface {
	Check(item *GlobalDisputeManifest) []string
}

type GlobalDisputeManifestSKULengthRule struct {
	MaxLength int
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestSKULengthRule)(nil)

func (g *GlobalDisputeManifestSKULengthRule) Check(item *GlobalDisputeManifest) []string {
	size := len(item.SKU)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("sku is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDisputeManifestCodePrefixRule struct {
	Prefix string
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestCodePrefixRule)(nil)

func (g *GlobalDisputeManifestCodePrefixRule) Check(item *GlobalDisputeManifest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

type GlobalDisputeManifestRequiredCodeRule struct {
	Message string
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestRequiredCodeRule)(nil)

func (g *GlobalDisputeManifestRequiredCodeRule) Check(item *GlobalDisputeManifest) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDisputeManifestRequiredStoreIDRule struct {
	Message string
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestRequiredStoreIDRule)(nil)

func (g *GlobalDisputeManifestRequiredStoreIDRule) Check(item *GlobalDisputeManifest) []string {
	if strings.TrimSpace(item.StoreID) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDisputeManifestRequiredNameRule struct {
	Message string
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestRequiredNameRule)(nil)

func (g *GlobalDisputeManifestRequiredNameRule) Check(item *GlobalDisputeManifest) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDisputeManifestStoreIDLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeManifestRule = (*GlobalDisputeManifestStoreIDLengthRule)(nil)

func (g *GlobalDisputeManifestStoreIDLengthRule) Check(item *GlobalDisputeManifest) []string {
	size := len(item.StoreID)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("store id is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

// GlobalDisputeManifestValidator runs every rule of a global dispute manifest.
type GlobalDisputeManifestValidator struct {
	Rules []GlobalDisputeManifestRule
}

func (g *GlobalDisputeManifestValidator) Validate(item *GlobalDisputeManifest) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalDisputeManifestValidator) RequireValid(item *GlobalDisputeManifest) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDisputeManifestValidator) ValidateAll(items []*GlobalDisputeManifest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDisputeManifestValidator() *GlobalDisputeManifestValidator {
	return &GlobalDisputeManifestValidator{
		Rules: []GlobalDisputeManifestRule{
			&GlobalDisputeManifestSKULengthRule{MaxLength: 3600},
			&GlobalDisputeManifestCodePrefixRule{Prefix: "OPS"},
			&GlobalDisputeManifestRequiredCodeRule{Message: "global dispute manifest needs an entry"},
			&GlobalDisputeManifestRequiredStoreIDRule{Message: "global dispute manifest needs an entry"},
			&GlobalDisputeManifestRequiredNameRule{Message: "global dispute manifest needs an entry"},
			&GlobalDisputeManifestStoreIDLengthRule{MaxLength: 86400},
		},
	}
}

// GlobalDisputeManifestStore keeps global dispute manifests by code.
type GlobalDisputeManifestStore interface {
	Find(code string) (*GlobalDisputeManifest, bool)
	Save(item *GlobalDisputeManifest)
	Remove(code string) bool
	List() []*GlobalDisputeManifest
}

// MemoryGlobalDisputeManifestStore keeps records in memory, in the order they were first saved.
type MemoryGlobalDisputeManifestStore struct {
	Items map[string]*GlobalDisputeManifest
	Order []string
}

var _ GlobalDisputeManifestStore = (*MemoryGlobalDisputeManifestStore)(nil)

func (m *MemoryGlobalDisputeManifestStore) Find(code string) (*GlobalDisputeManifest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalDisputeManifestStore) Save(item *GlobalDisputeManifest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalDisputeManifestStore) Remove(code string) bool {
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

func (m *MemoryGlobalDisputeManifestStore) List() []*GlobalDisputeManifest {
	out := []*GlobalDisputeManifest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalDisputeManifestStore() GlobalDisputeManifestStore {
	return &MemoryGlobalDisputeManifestStore{Items: map[string]*GlobalDisputeManifest{}, Order: []string{}}
}

// CachedGlobalDisputeManifestStore serves reads from a short-lived cache in front of another store.
type CachedGlobalDisputeManifestStore struct {
	Inner  GlobalDisputeManifestStore
	Cache  *cache.TTLCache[*GlobalDisputeManifest]
	Hits   int
	Misses int
}

var _ GlobalDisputeManifestStore = (*CachedGlobalDisputeManifestStore)(nil)

func (c *CachedGlobalDisputeManifestStore) Find(code string) (*GlobalDisputeManifest, bool) {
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

func (c *CachedGlobalDisputeManifestStore) Save(item *GlobalDisputeManifest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalDisputeManifestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalDisputeManifestStore) List() []*GlobalDisputeManifest {
	return c.Inner.List()
}

func NewCachedGlobalDisputeManifestStore(inner GlobalDisputeManifestStore, ttl int, clockValue clock.Clock) GlobalDisputeManifestStore {
	return &CachedGlobalDisputeManifestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalDisputeManifest](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalDisputeManifestQuery selects global dispute manifests. Empty fields match all.
type GlobalDisputeManifestQuery struct {
	Name      string
	MinAmount float64
	Statuses  []string
	Limit     int
}

func (g *GlobalDisputeManifestQuery) Matches(item *GlobalDisputeManifest) bool {
	if g.Name != "" && text.Normalize(item.Name) != text.Normalize(g.Name) {
		return false
	}
	if item.Amount < g.MinAmount {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalDisputeManifestQuery) Apply(items []*GlobalDisputeManifest) []*GlobalDisputeManifest {
	matched := collections.Filter(items, func(candidate *GlobalDisputeManifest) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalDisputeManifests(store GlobalDisputeManifestStore, query *GlobalDisputeManifestQuery) []*GlobalDisputeManifest {
	return query.Apply(store.List())
}

// GlobalDisputeManifestAdjuster is one step of the global dispute manifest calculation.
type GlobalDisputeManifestAdjuster interface {
	Describe() string
	Adjust(item *GlobalDisputeManifest, value float64) float64
}

type TieredGlobalDisputeManifestAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalDisputeManifestAdjuster = (*TieredGlobalDisputeManifestAdjuster)(nil)

func (tgdma *TieredGlobalDisputeManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgdma.Bounds))
}

func (tgdma *TieredGlobalDisputeManifestAdjuster) Adjust(item *GlobalDisputeManifest, value float64) float64 {
	for index := range len(tgdma.Bounds) {
		if value <= tgdma.Bounds[index] && index < len(tgdma.Rates) {
			return value * tgdma.Rates[index]
		}
	}
	return value
}

type PercentGlobalDisputeManifestAdjuster struct {
	Percent float64
}

var _ GlobalDisputeManifestAdjuster = (*PercentGlobalDisputeManifestAdjuster)(nil)

func (p *PercentGlobalDisputeManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalDisputeManifestAdjuster) Adjust(item *GlobalDisputeManifest, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type FlaggedGlobalDisputeManifestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalDisputeManifestAdjuster = (*FlaggedGlobalDisputeManifestAdjuster)(nil)

func (f *FlaggedGlobalDisputeManifestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalDisputeManifestAdjuster) Adjust(item *GlobalDisputeManifest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// GlobalDisputeManifestEngine runs the global dispute manifest steps in order and keeps a trace of each.
type GlobalDisputeManifestEngine struct {
	Steps   []GlobalDisputeManifestAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalDisputeManifestEngine) Evaluate(item *GlobalDisputeManifest) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalDisputeManifestEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalDisputeManifestEngine) EvaluateAll(items []*GlobalDisputeManifest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalDisputeManifestEngine(flagsValue *flags.Registry) *GlobalDisputeManifestEngine {
	return &GlobalDisputeManifestEngine{
		Steps: []GlobalDisputeManifestAdjuster{
			&TieredGlobalDisputeManifestAdjuster{
				Bounds: []float64{494.0, 4289.0, 9591.0},
				Rates:  []float64{0.84, 0.83, 1.17},
			},
			&PercentGlobalDisputeManifestAdjuster{Percent: -0.1},
			&FlaggedGlobalDisputeManifestAdjuster{
				Flags:   flagsValue,
				Flag:    "global-dispute-manifest-primary",
				Percent: 9.0,
			},
		},
		Trace:   []string{},
		Floor:   2.9,
		Ceiling: 83920.3,
	}
}

// GlobalDisputeManifestView how screens and exports show a global dispute manifest.
type GlobalDisputeManifestView struct {
	CodeText    string
	NameText    string
	StoreID     string
	SKUText     string
	Brand       string
	Aisle       string
	Phone       string
	AmountText  string
	StatusLabel string
}

func ToGlobalDisputeManifestView(item *GlobalDisputeManifest) *GlobalDisputeManifestView {
	return &GlobalDisputeManifestView{
		CodeText:    text.Truncate(item.Code, 120),
		NameText:    item.Name,
		StoreID:     item.StoreID,
		SKUText:     item.SKU,
		Brand:       text.Truncate(item.Brand, 64),
		Aisle:       item.Aisle,
		Phone:       item.Phone,
		AmountText:  strconv.FormatFloat(item.Amount, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalDisputeManifestViews(items []*GlobalDisputeManifest) []*GlobalDisputeManifestView {
	views := []*GlobalDisputeManifestView{}
	for _, item := range items {
		views = append(views, ToGlobalDisputeManifestView(item))
	}
	return views
}

func SumGlobalDisputeManifestView(view *GlobalDisputeManifestView) (float64, error) {
	parsedAmount, err := strconv.ParseFloat(view.AmountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse amount: %w", err)
	}
	return parsedAmount, nil
}

// NormalizeGlobalDisputeManifestCode puts a global dispute manifest code in its canonical GDM- form.
func NormalizeGlobalDisputeManifestCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GDM-") {
		return clean
	}
	return fmt.Sprintf("GDM-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalDisputeManifestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 60
}
