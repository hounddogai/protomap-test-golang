package overrideitem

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

// HandoverProposalStatus where a handover proposal is in its life cycle.
type HandoverProposalStatus string

const (
	HandoverProposalStatusCreated   HandoverProposalStatus = "created"
	HandoverProposalStatusValidated HandoverProposalStatus = "validated"
	HandoverProposalStatusPublished HandoverProposalStatus = "published"
	HandoverProposalStatusRetired   HandoverProposalStatus = "retired"
)

// HandoverProposal is a handover proposal as the handover team keeps it.
type HandoverProposal struct {
	Code    string
	Name    string
	Unit    string
	Channel string
	Brand   string
	Score   float64
	Status  HandoverProposalStatus
}

// IsTerminal reports whether the record can no longer change status.
func (h *HandoverProposal) IsTerminal() bool {
	switch h.Status {
	case HandoverProposalStatusRetired:
		return true
	}
	return false
}

func (h *HandoverProposal) CanMoveTo(next HandoverProposalStatus) bool {
	switch h.Status {
	case HandoverProposalStatusCreated:
		switch next {
		case HandoverProposalStatusValidated:
			return true
		}
		return false
	case HandoverProposalStatusValidated:
		return next == HandoverProposalStatusPublished || next == HandoverProposalStatusRetired
	case HandoverProposalStatusPublished:
		switch next {
		case HandoverProposalStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (h *HandoverProposal) MoveTo(next HandoverProposalStatus) error {
	if !h.CanMoveTo(next) {
		return fmt.Errorf("handover proposal %v cannot move from %v to %v", h.Code, h.Status, next)
	}
	h.Status = next
	return nil
}

func (h *HandoverProposal) Label() string {
	return fmt.Sprintf("%v / %v", h.Code, h.Name)
}

func (h *HandoverProposal) MeasuredValue() float64 {
	return h.Score
}

func (h *HandoverProposal) Copy() *HandoverProposal {
	return &HandoverProposal{
		Code:    h.Code,
		Name:    h.Name,
		Unit:    h.Unit,
		Channel: h.Channel,
		Brand:   h.Brand,
		Score:   h.Score,
		Status:  h.Status,
	}
}

func (h *HandoverProposal) GroupKey() string {
	return text.Normalize(h.Unit)
}

// NewHandoverProposal starts a handover proposal in status created.
func NewHandoverProposal(code string, name string) *HandoverProposal {
	return &HandoverProposal{
		Code:    code,
		Name:    name,
		Unit:    "",
		Channel: "",
		Brand:   "",
		Score:   0.0,
		Status:  HandoverProposalStatusCreated,
	}
}

// HandoverProposalRule is a rule a handover proposal must pass. Check returns its problems, or none.
type HandoverProposalRule interface {
	Check(item *HandoverProposal) []string
}

type HandoverProposalCodePrefixRule struct {
	Prefix string
}

var _ HandoverProposalRule = (*HandoverProposalCodePrefixRule)(nil)

func (h *HandoverProposalCodePrefixRule) Check(item *HandoverProposal) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(h.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", h.Prefix)}
	}
	return []string{}
}

type HandoverProposalRequiredChannelRule struct {
	Message string
}

var _ HandoverProposalRule = (*HandoverProposalRequiredChannelRule)(nil)

func (h *HandoverProposalRequiredChannelRule) Check(item *HandoverProposal) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverProposalRequiredUnitRule struct {
	Message string
}

var _ HandoverProposalRule = (*HandoverProposalRequiredUnitRule)(nil)

func (h *HandoverProposalRequiredUnitRule) Check(item *HandoverProposal) []string {
	if strings.TrimSpace(item.Unit) == "" {
		return []string{h.Message}
	}
	return []string{}
}

type HandoverProposalChannelLengthRule struct {
	MaxLength int
}

var _ HandoverProposalRule = (*HandoverProposalChannelLengthRule)(nil)

func (h *HandoverProposalChannelLengthRule) Check(item *HandoverProposal) []string {
	size := len(item.Channel)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverProposalUnitLengthRule struct {
	MaxLength int
}

var _ HandoverProposalRule = (*HandoverProposalUnitLengthRule)(nil)

func (h *HandoverProposalUnitLengthRule) Check(item *HandoverProposal) []string {
	size := len(item.Unit)
	if size > h.MaxLength {
		return []string{fmt.Sprintf("unit is %v characters, more than %v", size, h.MaxLength)}
	}
	return []string{}
}

type HandoverProposalRequiredNameRule struct {
	Message string
}

var _ HandoverProposalRule = (*HandoverProposalRequiredNameRule)(nil)

func (h *HandoverProposalRequiredNameRule) Check(item *HandoverProposal) []string {
	if strings.TrimSpace(item.Name) == "" {
		return []string{h.Message}
	}
	return []string{}
}

// HandoverProposalValidator runs every rule of a handover proposal.
type HandoverProposalValidator struct {
	Rules []HandoverProposalRule
}

func (h *HandoverProposalValidator) Validate(item *HandoverProposal) []string {
	problems := []string{}
	for _, rule := range h.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (h *HandoverProposalValidator) RequireValid(item *HandoverProposal) error {
	problems := h.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (h *HandoverProposalValidator) ValidateAll(items []*HandoverProposal) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := h.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultHandoverProposalValidator() *HandoverProposalValidator {
	return &HandoverProposalValidator{
		Rules: []HandoverProposalRule{
			&HandoverProposalCodePrefixRule{Prefix: "X"},
			&HandoverProposalRequiredChannelRule{Message: "handover proposal needs this field"},
			&HandoverProposalRequiredUnitRule{Message: "handover proposal needs this field"},
			&HandoverProposalChannelLengthRule{MaxLength: 1000},
			&HandoverProposalUnitLengthRule{MaxLength: 3600},
			&HandoverProposalRequiredNameRule{Message: "handover proposal needs a value"},
		},
	}
}

// HandoverProposalStore keeps handover proposals by code.
type HandoverProposalStore interface {
	Find(code string) (*HandoverProposal, bool)
	Save(item *HandoverProposal)
	Remove(code string) bool
	List() []*HandoverProposal
}

// MemoryHandoverProposalStore keeps records in memory, in the order they were first saved.
type MemoryHandoverProposalStore struct {
	Items map[string]*HandoverProposal
	Order []string
}

var _ HandoverProposalStore = (*MemoryHandoverProposalStore)(nil)

func (m *MemoryHandoverProposalStore) Find(code string) (*HandoverProposal, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryHandoverProposalStore) Save(item *HandoverProposal) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryHandoverProposalStore) Remove(code string) bool {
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

func (m *MemoryHandoverProposalStore) List() []*HandoverProposal {
	out := []*HandoverProposal{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryHandoverProposalStore() HandoverProposalStore {
	return &MemoryHandoverProposalStore{Items: map[string]*HandoverProposal{}, Order: []string{}}
}

// CachedHandoverProposalStore serves reads from a short-lived cache in front of another store.
type CachedHandoverProposalStore struct {
	Inner  HandoverProposalStore
	Cache  *cache.TTLCache[*HandoverProposal]
	Hits   int
	Misses int
}

var _ HandoverProposalStore = (*CachedHandoverProposalStore)(nil)

func (c *CachedHandoverProposalStore) Find(code string) (*HandoverProposal, bool) {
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

func (c *CachedHandoverProposalStore) Save(item *HandoverProposal) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedHandoverProposalStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedHandoverProposalStore) List() []*HandoverProposal {
	return c.Inner.List()
}

func NewCachedHandoverProposalStore(inner HandoverProposalStore, ttl int, clockValue clock.Clock) HandoverProposalStore {
	return &CachedHandoverProposalStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*HandoverProposal](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// HandoverProposalQuery selects handover proposals. Empty fields match all.
type HandoverProposalQuery struct {
	Unit     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (h *HandoverProposalQuery) Matches(item *HandoverProposal) bool {
	if h.Unit != "" && text.Normalize(item.Unit) != text.Normalize(h.Unit) {
		return false
	}
	if item.Score < h.MinScore {
		return false
	}
	if len(h.Statuses) > 0 && !slices.Contains(h.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (h *HandoverProposalQuery) Apply(items []*HandoverProposal) []*HandoverProposal {
	matched := collections.Filter(items, func(candidate *HandoverProposal) bool { return h.Matches(candidate) })
	if h.Limit > 0 && len(matched) > h.Limit {
		return collections.Take(matched, h.Limit)
	}
	return matched
}

func FindHandoverProposals(store HandoverProposalStore, query *HandoverProposalQuery) []*HandoverProposal {
	return query.Apply(store.List())
}

// HandoverProposalStep is one step of the handover proposal calculation.
type HandoverProposalStep interface {
	Describe() string
	Adjust(item *HandoverProposal, value float64) float64
}

type PercentHandoverProposalAdjuster struct {
	Percent float64
}

var _ HandoverProposalStep = (*PercentHandoverProposalAdjuster)(nil)

func (p *PercentHandoverProposalAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentHandoverProposalAdjuster) Adjust(item *HandoverProposal, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingHandoverProposalAdjuster struct {
	Step float64
}

var _ HandoverProposalStep = (*RoundingHandoverProposalAdjuster)(nil)

func (r *RoundingHandoverProposalAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingHandoverProposalAdjuster) Adjust(item *HandoverProposal, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type UnitHandoverProposalAdjuster struct {
	Factors map[string]float64
}

var _ HandoverProposalStep = (*UnitHandoverProposalAdjuster)(nil)

func (u *UnitHandoverProposalAdjuster) Describe() string {
	return "by unit"
}

func (u *UnitHandoverProposalAdjuster) Adjust(item *HandoverProposal, value float64) float64 {
	factor, ok := u.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

// HandoverProposalEngine runs the handover proposal steps in order and keeps a trace of each.
type HandoverProposalEngine struct {
	Steps   []HandoverProposalStep
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (h *HandoverProposalEngine) Price(item *HandoverProposal) float64 {
	current := item.MeasuredValue()
	h.Trace = []string{}
	for index := range len(h.Steps) {
		step := h.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			h.Trace = append(h.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < h.Floor {
		return h.Floor
	}
	if current > h.Ceiling {
		return h.Ceiling
	}
	return current
}

func (h *HandoverProposalEngine) Explain() string {
	return strings.Join(h.Trace, "\n")
}

func (h *HandoverProposalEngine) EvaluateAll(items []*HandoverProposal) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = h.Price(item)
	}
	return results
}

func DefaultHandoverProposalEngine() *HandoverProposalEngine {
	return &HandoverProposalEngine{
		Steps: []HandoverProposalStep{
			&PercentHandoverProposalAdjuster{Percent: -3.8},
			&RoundingHandoverProposalAdjuster{Step: 0.1},
			&UnitHandoverProposalAdjuster{Factors: map[string]float64{"central": 1.33, "online": 1.03}},
		},
		Trace:   []string{},
		Floor:   2.5,
		Ceiling: 69855.9,
	}
}

// HandoverProposalView how screens and exports show a handover proposal.
type HandoverProposalView struct {
	Code        string
	Name        string
	UnitText    string
	Channel     string
	Brand       string
	Score       string
	StatusLabel string
}

func ToHandoverProposalView(item *HandoverProposal) *HandoverProposalView {
	return &HandoverProposalView{
		Code:        item.Code,
		Name:        text.Truncate(item.Name, 80),
		UnitText:    item.Unit,
		Channel:     item.Channel,
		Brand:       item.Brand,
		Score:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel: strings.ToUpper(string(item.Status)),
	}
}

func ToHandoverProposalViews(items []*HandoverProposal) []*HandoverProposalView {
	views := []*HandoverProposalView{}
	for _, item := range items {
		views = append(views, ToHandoverProposalView(item))
	}
	return views
}

func SumHandoverProposalView(view *HandoverProposalView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.Score, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedScore, nil
}

func HandoverProposalWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.99
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ProbeHandoverProposal runs the default retry policy against a probe that succeeds late.
func ProbeHandoverProposal() int {
	policy := retry.DefaultPolicy("handover-proposal")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 5 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func HandoverProposalBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
