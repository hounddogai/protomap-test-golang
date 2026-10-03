// Package group holds the tiered planogram group records of assortment's planogram work, and the rules,
// stores, and calculations around them.
package group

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

// TieredPlanogramGroupStatus where a tiered planogram group is in its life cycle.
type TieredPlanogramGroupStatus string

const (
	TieredPlanogramGroupStatusProposed  TieredPlanogramGroupStatus = "proposed"
	TieredPlanogramGroupStatusApproved  TieredPlanogramGroupStatus = "approved"
	TieredPlanogramGroupStatusRejected  TieredPlanogramGroupStatus = "rejected"
	TieredPlanogramGroupStatusWithdrawn TieredPlanogramGroupStatus = "withdrawn"
)

// TieredPlanogramGroup is a tiered planogram group as the planogram team keeps it.
type TieredPlanogramGroup struct {
	Code        string
	Name        string
	Margin      float64
	VendorID    string
	Description string
	Summary     string
	Score       float64
	Status      TieredPlanogramGroupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (tpg *TieredPlanogramGroup) IsTerminal() bool {
	switch tpg.Status {
	case TieredPlanogramGroupStatusWithdrawn:
		return true
	}
	return false
}

func (tpg *TieredPlanogramGroup) CanMoveTo(next TieredPlanogramGroupStatus) bool {
	switch tpg.Status {
	case TieredPlanogramGroupStatusProposed:
		switch next {
		case TieredPlanogramGroupStatusRejected:
			return true
		}
		return false
	case TieredPlanogramGroupStatusApproved:
		switch next {
		case TieredPlanogramGroupStatusRejected:
			return true
		}
		return false
	case TieredPlanogramGroupStatusRejected:
		switch next {
		case TieredPlanogramGroupStatusWithdrawn:
			return true
		}
		return false
	}
	return false
}

func (tpg *TieredPlanogramGroup) MoveTo(next TieredPlanogramGroupStatus) error {
	if !tpg.CanMoveTo(next) {
		return fmt.Errorf("tiered planogram group %v cannot move from %v to %v", tpg.Code, tpg.Status, next)
	}
	tpg.Status = next
	return nil
}

func (tpg *TieredPlanogramGroup) Label() string {
	return fmt.Sprintf("%v %v", "tiered planogram group", tpg.Code)
}

func (tpg *TieredPlanogramGroup) ProjectedValue() float64 {
	return math.Round((tpg.Margin+tpg.Score)*100) / 100
}

func (tpg *TieredPlanogramGroup) Copy() *TieredPlanogramGroup {
	return &TieredPlanogramGroup{
		Code:        tpg.Code,
		Name:        tpg.Name,
		Margin:      tpg.Margin,
		VendorID:    tpg.VendorID,
		Description: tpg.Description,
		Summary:     tpg.Summary,
		Score:       tpg.Score,
		Status:      tpg.Status,
	}
}

func (tpg *TieredPlanogramGroup) GroupKey() string {
	return text.Normalize(tpg.Name)
}

// NewTieredPlanogramGroup starts a tiered planogram group in status proposed.
func NewTieredPlanogramGroup(code string, name string) *TieredPlanogramGroup {
	return &TieredPlanogramGroup{
		Code:        code,
		Name:        name,
		Margin:      0.0,
		VendorID:    "",
		Description: "",
		Summary:     "",
		Score:       0.0,
		Status:      TieredPlanogramGroupStatusProposed,
	}
}

// TieredPlanogramGroupRule is a rule a tiered planogram group must pass. Check returns its problems, or none.
type TieredPlanogramGroupRule interface {
	Check(item *TieredPlanogramGroup) []string
}

type TieredPlanogramGroupRequiredCodeRule struct {
	Message string
}

var _ TieredPlanogramGroupRule = (*TieredPlanogramGroupRequiredCodeRule)(nil)

func (tpgrcr *TieredPlanogramGroupRequiredCodeRule) Check(item *TieredPlanogramGroup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{tpgrcr.Message}
	}
	return []string{}
}

type TieredPlanogramGroupVendorIDLengthRule struct {
	MaxLength int
}

var _ TieredPlanogramGroupRule = (*TieredPlanogramGroupVendorIDLengthRule)(nil)

func (tpgvilr *TieredPlanogramGroupVendorIDLengthRule) Check(item *TieredPlanogramGroup) []string {
	size := len(item.VendorID)
	if size > tpgvilr.MaxLength {
		return []string{fmt.Sprintf("vendor id is %v characters, more than %v", size, tpgvilr.MaxLength)}
	}
	return []string{}
}

type TieredPlanogramGroupRequiredDescriptionRule struct {
	Message string
}

var _ TieredPlanogramGroupRule = (*TieredPlanogramGroupRequiredDescriptionRule)(nil)

func (tpgrdr *TieredPlanogramGroupRequiredDescriptionRule) Check(item *TieredPlanogramGroup) []string {
	if strings.TrimSpace(item.Description) == "" {
		return []string{tpgrdr.Message}
	}
	return []string{}
}

type TieredPlanogramGroupDescriptionLengthRule struct {
	MaxLength int
}

var _ TieredPlanogramGroupRule = (*TieredPlanogramGroupDescriptionLengthRule)(nil)

func (tpgdlr *TieredPlanogramGroupDescriptionLengthRule) Check(item *TieredPlanogramGroup) []string {
	size := len(item.Description)
	if size > tpgdlr.MaxLength {
		return []string{fmt.Sprintf("description is %v characters, more than %v", size, tpgdlr.MaxLength)}
	}
	return []string{}
}

// TieredPlanogramGroupValidator runs every rule of a tiered planogram group.
type TieredPlanogramGroupValidator struct {
	Rules []TieredPlanogramGroupRule
}

func (tpgv *TieredPlanogramGroupValidator) Validate(item *TieredPlanogramGroup) []string {
	problems := []string{}
	for _, rule := range tpgv.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (tpgv *TieredPlanogramGroupValidator) RequireValid(item *TieredPlanogramGroup) error {
	problems := tpgv.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (tpgv *TieredPlanogramGroupValidator) ValidateAll(items []*TieredPlanogramGroup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := tpgv.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultTieredPlanogramGroupValidator() *TieredPlanogramGroupValidator {
	return &TieredPlanogramGroupValidator{
		Rules: []TieredPlanogramGroupRule{
			&TieredPlanogramGroupRequiredCodeRule{Message: "tiered planogram group needs a value"},
			&TieredPlanogramGroupVendorIDLengthRule{MaxLength: 16},
			&TieredPlanogramGroupRequiredDescriptionRule{Message: "tiered planogram group needs this field"},
			&TieredPlanogramGroupDescriptionLengthRule{MaxLength: 1000},
		},
	}
}

// TieredPlanogramGroupStore keeps tiered planogram groups by code.
type TieredPlanogramGroupStore interface {
	Find(code string) (*TieredPlanogramGroup, bool)
	Save(item *TieredPlanogramGroup)
	Remove(code string) bool
	List() []*TieredPlanogramGroup
}

// MemoryTieredPlanogramGroupStore keeps records in memory, in the order they were first saved.
type MemoryTieredPlanogramGroupStore struct {
	Items map[string]*TieredPlanogramGroup
	Order []string
}

var _ TieredPlanogramGroupStore = (*MemoryTieredPlanogramGroupStore)(nil)

func (m *MemoryTieredPlanogramGroupStore) Find(code string) (*TieredPlanogramGroup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryTieredPlanogramGroupStore) Save(item *TieredPlanogramGroup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryTieredPlanogramGroupStore) Remove(code string) bool {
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

func (m *MemoryTieredPlanogramGroupStore) List() []*TieredPlanogramGroup {
	out := []*TieredPlanogramGroup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryTieredPlanogramGroupStore() TieredPlanogramGroupStore {
	return &MemoryTieredPlanogramGroupStore{Items: map[string]*TieredPlanogramGroup{}, Order: []string{}}
}

// CachedTieredPlanogramGroupStore serves reads from a short-lived cache in front of another store.
type CachedTieredPlanogramGroupStore struct {
	Inner  TieredPlanogramGroupStore
	Cache  *cache.TTLCache[*TieredPlanogramGroup]
	Hits   int
	Misses int
}

var _ TieredPlanogramGroupStore = (*CachedTieredPlanogramGroupStore)(nil)

func (c *CachedTieredPlanogramGroupStore) Find(code string) (*TieredPlanogramGroup, bool) {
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

func (c *CachedTieredPlanogramGroupStore) Save(item *TieredPlanogramGroup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedTieredPlanogramGroupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedTieredPlanogramGroupStore) List() []*TieredPlanogramGroup {
	return c.Inner.List()
}

func NewCachedTieredPlanogramGroupStore(inner TieredPlanogramGroupStore, ttl int, clockValue clock.Clock) TieredPlanogramGroupStore {
	return &CachedTieredPlanogramGroupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*TieredPlanogramGroup](512, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// TieredPlanogramGroupQuery selects tiered planogram groups. Empty fields match all.
type TieredPlanogramGroupQuery struct {
	Name     string
	MinScore float64
	Statuses []string
	Limit    int
}

func (tpgq *TieredPlanogramGroupQuery) Matches(item *TieredPlanogramGroup) bool {
	if tpgq.Name != "" && text.Normalize(item.Name) != text.Normalize(tpgq.Name) {
		return false
	}
	if item.Score < tpgq.MinScore {
		return false
	}
	if len(tpgq.Statuses) > 0 && !slices.Contains(tpgq.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (tpgq *TieredPlanogramGroupQuery) Apply(items []*TieredPlanogramGroup) []*TieredPlanogramGroup {
	matched := collections.Filter(items, func(candidate *TieredPlanogramGroup) bool { return tpgq.Matches(candidate) })
	if tpgq.Limit > 0 && len(matched) > tpgq.Limit {
		return collections.Take(matched, tpgq.Limit)
	}
	return matched
}

func FindTieredPlanogramGroups(store TieredPlanogramGroupStore, query *TieredPlanogramGroupQuery) []*TieredPlanogramGroup {
	return query.Apply(store.List())
}

// TieredPlanogramGroupAdjuster is one step of the tiered planogram group calculation.
type TieredPlanogramGroupAdjuster interface {
	Describe() string
	Adjust(item *TieredPlanogramGroup, value float64) float64
}

type FlaggedTieredPlanogramGroupAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ TieredPlanogramGroupAdjuster = (*FlaggedTieredPlanogramGroupAdjuster)(nil)

func (f *FlaggedTieredPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedTieredPlanogramGroupAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredPlanogramGroupScoreOffsetAdjuster struct {
	Weight float64
}

var _ TieredPlanogramGroupAdjuster = (*TieredPlanogramGroupScoreOffsetAdjuster)(nil)

func (tpgsoa *TieredPlanogramGroupScoreOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus score times %v", tpgsoa.Weight)
}

func (tpgsoa *TieredPlanogramGroupScoreOffsetAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	return value + item.Score*tpgsoa.Weight
}

type NameTieredPlanogramGroupAdjuster struct {
	Factors map[string]float64
}

var _ TieredPlanogramGroupAdjuster = (*NameTieredPlanogramGroupAdjuster)(nil)

func (n *NameTieredPlanogramGroupAdjuster) Describe() string {
	return "by name"
}

func (n *NameTieredPlanogramGroupAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	factor, ok := n.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type PercentTieredPlanogramGroupAdjuster struct {
	Percent float64
}

var _ TieredPlanogramGroupAdjuster = (*PercentTieredPlanogramGroupAdjuster)(nil)

func (p *PercentTieredPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentTieredPlanogramGroupAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type CapTieredPlanogramGroupAdjuster struct {
	Cap float64
}

var _ TieredPlanogramGroupAdjuster = (*CapTieredPlanogramGroupAdjuster)(nil)

func (c *CapTieredPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapTieredPlanogramGroupAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingTieredPlanogramGroupAdjuster struct {
	Step float64
}

var _ TieredPlanogramGroupAdjuster = (*RoundingTieredPlanogramGroupAdjuster)(nil)

func (r *RoundingTieredPlanogramGroupAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingTieredPlanogramGroupAdjuster) Adjust(item *TieredPlanogramGroup, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// TieredPlanogramGroupEngine runs the tiered planogram group steps in order and keeps a trace of each.
type TieredPlanogramGroupEngine struct {
	Steps   []TieredPlanogramGroupAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (tpge *TieredPlanogramGroupEngine) Run(item *TieredPlanogramGroup) float64 {
	current := item.ProjectedValue()
	tpge.Trace = []string{}
	for _, step := range tpge.Steps {
		next := step.Adjust(item, current)
		tpge.Trace = append(tpge.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, tpge.Floor, tpge.Ceiling)
}

func (tpge *TieredPlanogramGroupEngine) Explain() string {
	return strings.Join(tpge.Trace, "\n")
}

func (tpge *TieredPlanogramGroupEngine) EvaluateAll(items []*TieredPlanogramGroup) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = tpge.Run(item)
	}
	return results
}

func DefaultTieredPlanogramGroupEngine(flagsValue *flags.Registry) *TieredPlanogramGroupEngine {
	return &TieredPlanogramGroupEngine{
		Steps: []TieredPlanogramGroupAdjuster{
			&FlaggedTieredPlanogramGroupAdjuster{
				Flags:   flagsValue,
				Flag:    "tiered-planogram-group-global",
				Percent: 2.7,
			},
			&TieredPlanogramGroupScoreOffsetAdjuster{Weight: 0.59},
			&NameTieredPlanogramGroupAdjuster{Factors: map[string]float64{"online": 0.97}},
			&PercentTieredPlanogramGroupAdjuster{Percent: -23.0},
			&CapTieredPlanogramGroupAdjuster{Cap: 5851.0},
			&RoundingTieredPlanogramGroupAdjuster{Step: 1.0},
		},
		Trace:   []string{},
		Floor:   4.9,
		Ceiling: 5419.2,
	}
}

// TieredPlanogramGroupView how screens and exports show a tiered planogram group.
type TieredPlanogramGroupView struct {
	Code            string
	Name            string
	Margin          string
	VendorID        string
	DescriptionText string
	SummaryText     string
	ScoreText       string
	StatusLabel     string
}

func ToTieredPlanogramGroupView(item *TieredPlanogramGroup) *TieredPlanogramGroupView {
	return &TieredPlanogramGroupView{
		Code:            item.Code,
		Name:            text.Truncate(item.Name, 64),
		Margin:          strconv.FormatFloat(item.Margin, 'f', 2, 64),
		VendorID:        item.VendorID,
		DescriptionText: item.Description,
		SummaryText:     text.Truncate(item.Summary, 64),
		ScoreText:       strconv.FormatFloat(item.Score, 'f', 2, 64),
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToTieredPlanogramGroupViews(items []*TieredPlanogramGroup) []*TieredPlanogramGroupView {
	views := []*TieredPlanogramGroupView{}
	for _, item := range items {
		views = append(views, ToTieredPlanogramGroupView(item))
	}
	return views
}

func SumTieredPlanogramGroupView(view *TieredPlanogramGroupView) (float64, error) {
	parsedMargin, err := strconv.ParseFloat(view.Margin, 64)
	if err != nil {
		return 0, fmt.Errorf("parse margin: %w", err)
	}
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	return parsedMargin + parsedScore, nil
}

func TieredPlanogramGroupBucket(value float64) string {
	lower := numbers.RoundTo(value-50.0, 100.0)
	return fmt.Sprintf("%v-%v", lower, lower+100.0)
}

func TieredPlanogramGroupWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 1.11
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func MergeTieredPlanogramGroupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyTieredPlanogramGroup names the band a tiered planogram group score falls in.
func ClassifyTieredPlanogramGroup(score float64) string {
	if score < 23.3 {
		return "watch"
	}
	if score < 29.8 {
		return "elevated"
	}
	return "critical"
}
