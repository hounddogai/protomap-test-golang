package quota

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

// GlobalAllocationProposalStatus where a global allocation proposal is in its life cycle.
type GlobalAllocationProposalStatus string

const (
	GlobalAllocationProposalStatusIdle     GlobalAllocationProposalStatus = "idle"
	GlobalAllocationProposalStatusWarming  GlobalAllocationProposalStatus = "warming"
	GlobalAllocationProposalStatusReady    GlobalAllocationProposalStatus = "ready"
	GlobalAllocationProposalStatusDraining GlobalAllocationProposalStatus = "draining"
	GlobalAllocationProposalStatusStopped  GlobalAllocationProposalStatus = "stopped"
)

// GlobalAllocationProposal is one global allocation proposal, with what the planners need to act on it.
type GlobalAllocationProposal struct {
	Code        string
	Label       string
	Description string
	Threshold   float64
	Limit       int
	Name        string
	Status      GlobalAllocationProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalAllocationProposal) IsTerminal() bool {
	switch g.Status {
	case GlobalAllocationProposalStatusStopped:
		return true
	}
	return false
}

func (g *GlobalAllocationProposal) CanMoveTo(next GlobalAllocationProposalStatus) bool {
	switch g.Status {
	case GlobalAllocationProposalStatusIdle:
		switch next {
		case GlobalAllocationProposalStatusDraining:
			return true
		}
		return false
	case GlobalAllocationProposalStatusWarming:
		switch next {
		case GlobalAllocationProposalStatusDraining:
			return true
		}
		return false
	case GlobalAllocationProposalStatusReady:
		return next == GlobalAllocationProposalStatusStopped
	case GlobalAllocationProposalStatusDraining:
		switch next {
		case GlobalAllocationProposalStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (g *GlobalAllocationProposal) MoveTo(next GlobalAllocationProposalStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global allocation proposal %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalAllocationProposal) DisplayLabel() string {
	return fmt.Sprintf("%v (%v)", g.Code, g.Label)
}

func (g *GlobalAllocationProposal) WeightedLoad() float64 {
	return math.Round((float64(g.Limit)-g.Threshold)*100) / 100
}

func (g *GlobalAllocationProposal) Copy() *GlobalAllocationProposal {
	return &GlobalAllocationProposal{
		Code:        g.Code,
		Label:       g.Label,
		Description: g.Description,
		Threshold:   g.Threshold,
		Limit:       g.Limit,
		Name:        g.Name,
		Status:      g.Status,
	}
}

func (g *GlobalAllocationProposal) GroupKey() string {
	return text.Normalize(g.Label)
}

// NewGlobalAllocationProposal starts a global allocation proposal in status idle.
func NewGlobalAllocationProposal(code string, label string) *GlobalAllocationProposal {
	return &GlobalAllocationProposal{
		Code:        code,
		Label:       label,
		Description: "",
		Threshold:   0.0,
		Limit:       0,
		Name:        "",
		Status:      GlobalAllocationProposalStatusIdle,
	}
}

// GlobalAllocationProposalRule is a rule a global allocation proposal must pass. Check returns its problems,
// or none.
type GlobalAllocationProposalRule interface {
	Check(item *GlobalAllocationProposal) []string
}

type GlobalAllocationProposalThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ GlobalAllocationProposalRule = (*GlobalAllocationProposalThresholdRangeRule)(nil)

func (g *GlobalAllocationProposalThresholdRangeRule) Check(item *GlobalAllocationProposal) []string {
	value := item.Threshold
	if value < g.Min || value > g.Max {
		return []string{fmt.Sprintf("threshold %v is outside %v to %v", value, g.Min, g.Max)}
	}
	return []string{}
}

type GlobalAllocationProposalRequiredNameRule struct {
	Message string
}

var _ GlobalAllocationProposalRule = (*GlobalAllocationProposalRequiredNameRule)(nil)

func (g *GlobalAllocationProposalRequiredNameRule) Check(item *GlobalAllocationProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalAllocationProposalCodePrefixRule struct {
	Prefix string
}

var _ GlobalAllocationProposalRule = (*GlobalAllocationProposalCodePrefixRule)(nil)

func (g *GlobalAllocationProposalCodePrefixRule) Check(item *GlobalAllocationProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(g.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", g.Prefix)}
	}
	return []string{}
}

// GlobalAllocationProposalValidator runs every rule of a global allocation proposal.
type GlobalAllocationProposalValidator struct {
	Rules []GlobalAllocationProposalRule
}

func (g *GlobalAllocationProposalValidator) Validate(item *GlobalAllocationProposal) []string {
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

func (g *GlobalAllocationProposalValidator) RequireValid(item *GlobalAllocationProposal) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalAllocationProposalValidator) ValidateAll(items []*GlobalAllocationProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalAllocationProposalValidator() *GlobalAllocationProposalValidator {
	return &GlobalAllocationProposalValidator{
		Rules: []GlobalAllocationProposalRule{
			&GlobalAllocationProposalThresholdRangeRule{Min: 9.3, Max: 3260.5},
			&GlobalAllocationProposalRequiredNameRule{Message: "global allocation proposal needs a value"},
			&GlobalAllocationProposalCodePrefixRule{Prefix: "Q"},
		},
	}
}

// GlobalAllocationProposalStore keeps global allocation proposals by code.
type GlobalAllocationProposalStore interface {
	Find(code string) (*GlobalAllocationProposal, bool)
	Save(item *GlobalAllocationProposal)
	Remove(code string) bool
	List() []*GlobalAllocationProposal
}

// MemoryGlobalAllocationProposalStore keeps records in memory, in the order they were first saved.
type MemoryGlobalAllocationProposalStore struct {
	Items map[string]*GlobalAllocationProposal
	Order []string
}

var _ GlobalAllocationProposalStore = (*MemoryGlobalAllocationProposalStore)(nil)

func (m *MemoryGlobalAllocationProposalStore) Find(code string) (*GlobalAllocationProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalAllocationProposalStore) Save(item *GlobalAllocationProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalAllocationProposalStore) Remove(code string) bool {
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

func (m *MemoryGlobalAllocationProposalStore) List() []*GlobalAllocationProposal {
	out := []*GlobalAllocationProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalAllocationProposalStore() GlobalAllocationProposalStore {
	return &MemoryGlobalAllocationProposalStore{
		Items: map[string]*GlobalAllocationProposal{},
		Order: []string{},
	}
}

// CachedGlobalAllocationProposalStore serves reads from a short-lived cache in front of another store.
type CachedGlobalAllocationProposalStore struct {
	Inner  GlobalAllocationProposalStore
	Cache  *cache.TTLCache[*GlobalAllocationProposal]
	Hits   int
	Misses int
}

var _ GlobalAllocationProposalStore = (*CachedGlobalAllocationProposalStore)(nil)

func (c *CachedGlobalAllocationProposalStore) Find(code string) (*GlobalAllocationProposal, bool) {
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

func (c *CachedGlobalAllocationProposalStore) Save(item *GlobalAllocationProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalAllocationProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalAllocationProposalStore) List() []*GlobalAllocationProposal {
	return c.Inner.List()
}

func NewCachedGlobalAllocationProposalStore(inner GlobalAllocationProposalStore, ttl int, clockValue clock.Clock) GlobalAllocationProposalStore {
	return &CachedGlobalAllocationProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalAllocationProposal](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalAllocationProposalQuery selects global allocation proposals. Empty fields match all.
type GlobalAllocationProposalQuery struct {
	Label    string
	MinLimit int
	Statuses []string
	Limit    int
}

func (g *GlobalAllocationProposalQuery) Matches(item *GlobalAllocationProposal) bool {
	if g.Label != "" && text.Normalize(item.Label) != text.Normalize(g.Label) {
		return false
	}
	if item.Limit < g.MinLimit {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalAllocationProposalQuery) Apply(items []*GlobalAllocationProposal) []*GlobalAllocationProposal {
	matched := collections.Filter(items, func(candidate *GlobalAllocationProposal) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalAllocationProposals(store GlobalAllocationProposalStore, query *GlobalAllocationProposalQuery) []*GlobalAllocationProposal {
	return query.Apply(store.List())
}

// GlobalAllocationProposalModifier is one step of the global allocation proposal calculation.
type GlobalAllocationProposalModifier interface {
	Describe() string
	Adjust(item *GlobalAllocationProposal, value float64) float64
}

type MinimumGlobalAllocationProposalAdjuster struct {
	Minimum float64
}

var _ GlobalAllocationProposalModifier = (*MinimumGlobalAllocationProposalAdjuster)(nil)

func (m *MinimumGlobalAllocationProposalAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumGlobalAllocationProposalAdjuster) Adjust(item *GlobalAllocationProposal, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type FlaggedGlobalAllocationProposalAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalAllocationProposalModifier = (*FlaggedGlobalAllocationProposalAdjuster)(nil)

func (f *FlaggedGlobalAllocationProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalAllocationProposalAdjuster) Adjust(item *GlobalAllocationProposal, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type LabelGlobalAllocationProposalAdjuster struct {
	Factors map[string]float64
}

var _ GlobalAllocationProposalModifier = (*LabelGlobalAllocationProposalAdjuster)(nil)

func (l *LabelGlobalAllocationProposalAdjuster) Describe() string {
	return "by label"
}

func (l *LabelGlobalAllocationProposalAdjuster) Adjust(item *GlobalAllocationProposal, value float64) float64 {
	factor, ok := l.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentGlobalAllocationProposalAdjuster struct {
	Percent float64
}

var _ GlobalAllocationProposalModifier = (*PercentGlobalAllocationProposalAdjuster)(nil)

func (p *PercentGlobalAllocationProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentGlobalAllocationProposalAdjuster) Adjust(item *GlobalAllocationProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

// GlobalAllocationProposalEngine runs the global allocation proposal steps in order and keeps a trace of
// each.
type GlobalAllocationProposalEngine struct {
	Steps   []GlobalAllocationProposalModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalAllocationProposalEngine) Compute(item *GlobalAllocationProposal) float64 {
	current := item.WeightedLoad()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalAllocationProposalEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalAllocationProposalEngine) EvaluateAll(items []*GlobalAllocationProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Compute(item)
	}
	return results
}

func DefaultGlobalAllocationProposalEngine(flagsValue *flags.Registry) *GlobalAllocationProposalEngine {
	return &GlobalAllocationProposalEngine{
		Steps: []GlobalAllocationProposalModifier{
			&MinimumGlobalAllocationProposalAdjuster{Minimum: 7.3},
			&FlaggedGlobalAllocationProposalAdjuster{
				Flags:   flagsValue,
				Flag:    "global-allocation-proposal-fallback",
				Percent: -9.1,
			},
			&LabelGlobalAllocationProposalAdjuster{Factors: map[string]float64{"north": 1.06, "retail": 1.3}},
			&PercentGlobalAllocationProposalAdjuster{Percent: 6.4},
		},
		Trace:   []string{},
		Floor:   0.5,
		Ceiling: 43146.9,
	}
}

// GlobalAllocationProposalView how screens and exports show a global allocation proposal.
type GlobalAllocationProposalView struct {
	Code          string
	Label         string
	Description   string
	ThresholdText string
	Limit         string
	Name          string
	StatusLabel   string
}

func ToGlobalAllocationProposalView(item *GlobalAllocationProposal) *GlobalAllocationProposalView {
	return &GlobalAllocationProposalView{
		Code:          text.Truncate(item.Code, 80),
		Label:         item.Label,
		Description:   item.Description,
		ThresholdText: strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Limit:         strconv.Itoa(item.Limit),
		Name:          item.Name,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalAllocationProposalViews(items []*GlobalAllocationProposal) []*GlobalAllocationProposalView {
	views := []*GlobalAllocationProposalView{}
	for _, item := range items {
		views = append(views, ToGlobalAllocationProposalView(item))
	}
	return views
}

func SumGlobalAllocationProposalView(view *GlobalAllocationProposalView) (float64, error) {
	parsedThreshold, err := strconv.ParseFloat(view.ThresholdText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedLimit, err := strconv.Atoi(view.Limit)
	if err != nil {
		return 0, fmt.Errorf("parse limit: %w", err)
	}
	return parsedThreshold + float64(parsedLimit), nil
}

// ProbeGlobalAllocationProposal runs the default retry policy against a probe that succeeds late.
func ProbeGlobalAllocationProposal() int {
	policy := retry.DefaultPolicy("global-allocation-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func GlobalAllocationProposalSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 86400
}

// NormalizeGlobalAllocationProposalCode puts a global allocation proposal code in its canonical GAP- form.
func NormalizeGlobalAllocationProposalCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GAP-") {
		return clean
	}
	return fmt.Sprintf("GAP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func GlobalAllocationProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-5.0, 10.0)
	return fmt.Sprintf("%v-%v", lower, lower+10.0)
}
