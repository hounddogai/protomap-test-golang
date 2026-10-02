// Package proposal holds the global demand proposal records of replenishment's demand work, and the rules,
// stores, and calculations around them.
package proposal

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalDemandProposalStatus where a global demand proposal is in its life cycle.
type GlobalDemandProposalStatus string

const (
	GlobalDemandProposalStatusNew     GlobalDemandProposalStatus = "new"
	GlobalDemandProposalStatusQueued  GlobalDemandProposalStatus = "queued"
	GlobalDemandProposalStatusRunning GlobalDemandProposalStatus = "running"
	GlobalDemandProposalStatusDone    GlobalDemandProposalStatus = "done"
	GlobalDemandProposalStatusFailed  GlobalDemandProposalStatus = "failed"
)

// GlobalDemandProposal is a global demand proposal as the demand team keeps it.
type GlobalDemandProposal struct {
	Code      string
	Title     string
	Budget    float64
	Checksum  string
	Pinned    bool
	Currency  string
	Ceiling   float64
	Discount  float64
	UnitPrice float64
	Status    GlobalDemandProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDemandProposal) IsTerminal() bool {
	switch g.Status {
	case GlobalDemandProposalStatusFailed:
		return true
	}
	return false
}

func (g *GlobalDemandProposal) CanMoveTo(next GlobalDemandProposalStatus) bool {
	switch g.Status {
	case GlobalDemandProposalStatusNew:
		return next == GlobalDemandProposalStatusRunning || next == GlobalDemandProposalStatusDone
	case GlobalDemandProposalStatusQueued:
		switch next {
		case GlobalDemandProposalStatusRunning:
			return true
		}
		return false
	case GlobalDemandProposalStatusRunning:
		return next == GlobalDemandProposalStatusDone || next == GlobalDemandProposalStatusFailed
	case GlobalDemandProposalStatusDone:
		return next == GlobalDemandProposalStatusFailed
	}
	return false
}

func (g *GlobalDemandProposal) MoveTo(next GlobalDemandProposalStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global demand proposal %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalDemandProposal) Label() string {
	return fmt.Sprintf("%v %v", "global demand proposal", g.Code)
}

func (g *GlobalDemandProposal) AdjustedLoad() float64 {
	return math.Round((g.UnitPrice+g.Budget)*100) / 100
}

func (g *GlobalDemandProposal) Copy() *GlobalDemandProposal {
	return &GlobalDemandProposal{
		Code:      g.Code,
		Title:     g.Title,
		Budget:    g.Budget,
		Checksum:  g.Checksum,
		Pinned:    g.Pinned,
		Currency:  g.Currency,
		Ceiling:   g.Ceiling,
		Discount:  g.Discount,
		UnitPrice: g.UnitPrice,
		Status:    g.Status,
	}
}

func (g *GlobalDemandProposal) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalDemandProposal starts a global demand proposal in status new.
func NewGlobalDemandProposal(code string, title string) *GlobalDemandProposal {
	return &GlobalDemandProposal{
		Code:      code,
		Title:     title,
		Budget:    0.0,
		Checksum:  "",
		Pinned:    false,
		Currency:  "",
		Ceiling:   0.0,
		Discount:  0.0,
		UnitPrice: 0.0,
		Status:    GlobalDemandProposalStatusNew,
	}
}

// GlobalDemandProposalRule is a rule a global demand proposal must pass. Check returns its problems, or none.
type GlobalDemandProposalRule interface {
	Check(item *GlobalDemandProposal) []string
}

type GlobalDemandProposalCodeLengthRule struct {
	MaxLength int
}

var _ GlobalDemandProposalRule = (*GlobalDemandProposalCodeLengthRule)(nil)

func (g *GlobalDemandProposalCodeLengthRule) Check(item *GlobalDemandProposal) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDemandProposalChecksumLengthRule struct {
	MaxLength int
}

var _ GlobalDemandProposalRule = (*GlobalDemandProposalChecksumLengthRule)(nil)

func (g *GlobalDemandProposalChecksumLengthRule) Check(item *GlobalDemandProposal) []string {
	size := len(item.Checksum)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDemandProposalBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalDemandProposalRule = (*GlobalDemandProposalBudgetRangeRule)(nil)

func (g *GlobalDemandProposalBudgetRangeRule) Check(item *GlobalDemandProposal) []string {
	value := item.Budget
	problems := []string{}
	if value < g.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, g.Min))
	}
	if value > g.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, g.Max))
	}
	return problems
}

// GlobalDemandProposalValidator runs every rule of a global demand proposal.
type GlobalDemandProposalValidator struct {
	Rules []GlobalDemandProposalRule
}

func (g *GlobalDemandProposalValidator) Validate(item *GlobalDemandProposal) []string {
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

func (g *GlobalDemandProposalValidator) RequireValid(item *GlobalDemandProposal) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDemandProposalValidator) ValidateAll(items []*GlobalDemandProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDemandProposalValidator() *GlobalDemandProposalValidator {
	return &GlobalDemandProposalValidator{
		Rules: []GlobalDemandProposalRule{
			&GlobalDemandProposalCodeLengthRule{MaxLength: 1000},
			&GlobalDemandProposalChecksumLengthRule{MaxLength: 80},
			&GlobalDemandProposalBudgetRangeRule{Min: 3.0, Max: 4057.4},
		},
	}
}

// GlobalDemandProposalStore keeps global demand proposals by code.
type GlobalDemandProposalStore interface {
	Find(code string) (*GlobalDemandProposal, bool)
	Save(item *GlobalDemandProposal)
	Remove(code string) bool
	List() []*GlobalDemandProposal
}

// MemoryGlobalDemandProposalStore keeps records in memory, in the order they were first saved.
type MemoryGlobalDemandProposalStore struct {
	Items map[string]*GlobalDemandProposal
	Order []string
}

var _ GlobalDemandProposalStore = (*MemoryGlobalDemandProposalStore)(nil)

func (m *MemoryGlobalDemandProposalStore) Find(code string) (*GlobalDemandProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalDemandProposalStore) Save(item *GlobalDemandProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalDemandProposalStore) Remove(code string) bool {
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

func (m *MemoryGlobalDemandProposalStore) List() []*GlobalDemandProposal {
	out := []*GlobalDemandProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalDemandProposalStore() GlobalDemandProposalStore {
	return &MemoryGlobalDemandProposalStore{Items: map[string]*GlobalDemandProposal{}, Order: []string{}}
}

// CachedGlobalDemandProposalStore serves reads from a short-lived cache in front of another store.
type CachedGlobalDemandProposalStore struct {
	Inner  GlobalDemandProposalStore
	Cache  *cache.TTLCache[*GlobalDemandProposal]
	Hits   int
	Misses int
}

var _ GlobalDemandProposalStore = (*CachedGlobalDemandProposalStore)(nil)

func (c *CachedGlobalDemandProposalStore) Find(code string) (*GlobalDemandProposal, bool) {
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

func (c *CachedGlobalDemandProposalStore) Save(item *GlobalDemandProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalDemandProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalDemandProposalStore) List() []*GlobalDemandProposal {
	return c.Inner.List()
}

func NewCachedGlobalDemandProposalStore(inner GlobalDemandProposalStore, ttl int, clockValue clock.Clock) GlobalDemandProposalStore {
	return &CachedGlobalDemandProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalDemandProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalDemandProposalQuery selects global demand proposals. Empty fields match all.
type GlobalDemandProposalQuery struct {
	Title      string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (g *GlobalDemandProposalQuery) Matches(item *GlobalDemandProposal) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.Ceiling < g.MinCeiling {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalDemandProposalQuery) Apply(items []*GlobalDemandProposal) []*GlobalDemandProposal {
	matched := collections.Filter(items, func(candidate *GlobalDemandProposal) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalDemandProposals(store GlobalDemandProposalStore, query *GlobalDemandProposalQuery) []*GlobalDemandProposal {
	return query.Apply(store.List())
}

// GlobalDemandProposalFactor is one step of the global demand proposal calculation.
type GlobalDemandProposalFactor interface {
	Describe() string
	Adjust(item *GlobalDemandProposal, value float64) float64
}

type RoundingGlobalDemandProposalAdjuster struct {
	Step float64
}

var _ GlobalDemandProposalFactor = (*RoundingGlobalDemandProposalAdjuster)(nil)

func (r *RoundingGlobalDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type TitleGlobalDemandProposalAdjuster struct {
	Factors map[string]float64
}

var _ GlobalDemandProposalFactor = (*TitleGlobalDemandProposalAdjuster)(nil)

func (tgdpa *TitleGlobalDemandProposalAdjuster) Describe() string {
	return "by title"
}

func (tgdpa *TitleGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	factor, ok := tgdpa.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type TieredGlobalDemandProposalAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalDemandProposalFactor = (*TieredGlobalDemandProposalAdjuster)(nil)

func (tgdpa *TieredGlobalDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgdpa.Bounds))
}

func (tgdpa *TieredGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	for index := range len(tgdpa.Bounds) {
		if value <= tgdpa.Bounds[index] && index < len(tgdpa.Rates) {
			return value * tgdpa.Rates[index]
		}
	}
	return value
}

type FlaggedGlobalDemandProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalDemandProposalFactor = (*FlaggedGlobalDemandProposalAdjuster)(nil)

func (f *FlaggedGlobalDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type MinimumGlobalDemandProposalAdjuster struct {
	Minimum float64
}

var _ GlobalDemandProposalFactor = (*MinimumGlobalDemandProposalAdjuster)(nil)

func (m *MinimumGlobalDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type CapGlobalDemandProposalAdjuster struct {
	Cap float64
}

var _ GlobalDemandProposalFactor = (*CapGlobalDemandProposalAdjuster)(nil)

func (c *CapGlobalDemandProposalAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalDemandProposalAdjuster) Adjust(item *GlobalDemandProposal, value float64) float64 {
	return min(value, c.Cap)
}

// GlobalDemandProposalEngine runs the global demand proposal steps in order and keeps a trace of each.
type GlobalDemandProposalEngine struct {
	Steps   []GlobalDemandProposalFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalDemandProposalEngine) Price(item *GlobalDemandProposal) float64 {
	current := item.AdjustedLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalDemandProposalEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalDemandProposalEngine) EvaluateAll(items []*GlobalDemandProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalDemandProposalEngine(flagsValue *flags.Registry) *GlobalDemandProposalEngine {
	return &GlobalDemandProposalEngine{
		Steps: []GlobalDemandProposalFactor{
			&RoundingGlobalDemandProposalAdjuster{Step: 1.0},
			&TitleGlobalDemandProposalAdjuster{Factors: map[string]float64{"south": 0.93, "west": 1.0}},
			&TieredGlobalDemandProposalAdjuster{
				Bounds: []float64{1007.0, 4633.0, 5851.0, 6425.0},
				Rates:  []float64{1.02, 0.81, 1.19, 0.9},
			},
			&FlaggedGlobalDemandProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "global-demand-proposal-manual",
				Percent: 5.0,
			},
			&MinimumGlobalDemandProposalAdjuster{Minimum: 0.6},
			&CapGlobalDemandProposalAdjuster{Cap: 30015.0},
		},
		Trace:   []string{},
		Floor:   1.2,
		Ceiling: 70435.4,
	}
}

// GlobalDemandProposalView how screens and exports show a global demand proposal.
type GlobalDemandProposalView struct {
	Code         string
	Title        string
	Budget       string
	Checksum     string
	PinnedText   string
	Currency     string
	Ceiling      string
	DiscountText string
	UnitPrice    string
	StatusLabel  string
}

func ToGlobalDemandProposalView(item *GlobalDemandProposal) *GlobalDemandProposalView {
	return &GlobalDemandProposalView{
		Code:         item.Code,
		Title:        text.Truncate(item.Title, 80),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		Checksum:     item.Checksum,
		PinnedText:   fmt.Sprintf("%v", item.Pinned),
		Currency:     item.Currency,
		Ceiling:      strconv.FormatFloat(item.Ceiling, 'f', 2, 64),
		DiscountText: strconv.FormatFloat(item.Discount, 'f', 2, 64),
		UnitPrice:    strconv.FormatFloat(item.UnitPrice, 'f', 2, 64),
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalDemandProposalViews(items []*GlobalDemandProposal) []*GlobalDemandProposalView {
	views := []*GlobalDemandProposalView{}
	for _, item := range items {
		views = append(views, ToGlobalDemandProposalView(item))
	}
	return views
}

func SumGlobalDemandProposalView(view *GlobalDemandProposalView) (float64, error) {
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	parsedCeiling, err := strconv.ParseFloat(view.Ceiling, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ceiling: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.DiscountText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return parsedBudget + parsedCeiling + parsedDiscount, nil
}

// ProbeGlobalDemandProposal runs the default retry policy against a probe that succeeds late.
func ProbeGlobalDemandProposal() int {
	policy := retry.DefaultPolicy("global-demand-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 2 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// GlobalDemandProposalBudgetFit counts how many amounts fit in a budget of 94388.0, in order.
func GlobalDemandProposalBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 94388.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

func MergeGlobalDemandProposalLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
