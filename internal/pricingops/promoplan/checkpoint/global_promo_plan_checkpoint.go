// Package checkpoint holds the global promo plan checkpoint records of pricingops's promo plan work, and the
// rules, stores, and calculations around them.
package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalPromoPlanCheckpointStatus where a global promo plan checkpoint is in its life cycle.
type GlobalPromoPlanCheckpointStatus string

const (
	GlobalPromoPlanCheckpointStatusCreated   GlobalPromoPlanCheckpointStatus = "created"
	GlobalPromoPlanCheckpointStatusValidated GlobalPromoPlanCheckpointStatus = "validated"
	GlobalPromoPlanCheckpointStatusPublished GlobalPromoPlanCheckpointStatus = "published"
	GlobalPromoPlanCheckpointStatusRetired   GlobalPromoPlanCheckpointStatus = "retired"
)

// GlobalPromoPlanCheckpoint is a global promo plan checkpoint. Its code is unique within a tenant.
type GlobalPromoPlanCheckpoint struct {
	Code       string
	Title      string
	Score      float64
	VendorID   string
	Visible    bool
	Checksum   string
	WindowDays int
	PromoCode  string
	Status     GlobalPromoPlanCheckpointStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalPromoPlanCheckpoint) IsTerminal() bool {
	switch g.Status {
	case GlobalPromoPlanCheckpointStatusRetired:
		return true
	}
	return false
}

func (g *GlobalPromoPlanCheckpoint) CanMoveTo(next GlobalPromoPlanCheckpointStatus) bool {
	switch g.Status {
	case GlobalPromoPlanCheckpointStatusCreated:
		switch next {
		case GlobalPromoPlanCheckpointStatusValidated, GlobalPromoPlanCheckpointStatusPublished:
			return true
		}
		return false
	case GlobalPromoPlanCheckpointStatusValidated:
		switch next {
		case GlobalPromoPlanCheckpointStatusPublished, GlobalPromoPlanCheckpointStatusRetired:
			return true
		}
		return false
	case GlobalPromoPlanCheckpointStatusPublished:
		return next == GlobalPromoPlanCheckpointStatusRetired
	}
	return false
}

func (g *GlobalPromoPlanCheckpoint) MoveTo(next GlobalPromoPlanCheckpointStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global promo plan checkpoint %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalPromoPlanCheckpoint) Label() string {
	return fmt.Sprintf("%v %v", "global promo plan checkpoint", g.Code)
}

func (g *GlobalPromoPlanCheckpoint) AdjustedValue() float64 {
	return math.Round(float64(g.WindowDays)*g.Score*100) / 100
}

func (g *GlobalPromoPlanCheckpoint) Copy() *GlobalPromoPlanCheckpoint {
	return &GlobalPromoPlanCheckpoint{
		Code:       g.Code,
		Title:      g.Title,
		Score:      g.Score,
		VendorID:   g.VendorID,
		Visible:    g.Visible,
		Checksum:   g.Checksum,
		WindowDays: g.WindowDays,
		PromoCode:  g.PromoCode,
		Status:     g.Status,
	}
}

func (g *GlobalPromoPlanCheckpoint) GroupKey() string {
	return text.Normalize(g.Title)
}

// NewGlobalPromoPlanCheckpoint starts a global promo plan checkpoint in status created.
func NewGlobalPromoPlanCheckpoint(code string, title string) *GlobalPromoPlanCheckpoint {
	return &GlobalPromoPlanCheckpoint{
		Code:       code,
		Title:      title,
		Score:      0.0,
		VendorID:   "",
		Visible:    false,
		Checksum:   "",
		WindowDays: 0,
		PromoCode:  "",
		Status:     GlobalPromoPlanCheckpointStatusCreated,
	}
}

// GlobalPromoPlanCheckpointRule is a rule a global promo plan checkpoint must pass. Check returns its
// problems, or none.
type GlobalPromoPlanCheckpointRule interface {
	Check(item *GlobalPromoPlanCheckpoint) []string
}

type GlobalPromoPlanCheckpointCodeLengthRule struct {
	MaxLength int
}

var _ GlobalPromoPlanCheckpointRule = (*GlobalPromoPlanCheckpointCodeLengthRule)(nil)

func (g *GlobalPromoPlanCheckpointCodeLengthRule) Check(item *GlobalPromoPlanCheckpoint) []string {
	size := len(item.Code)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalPromoPlanCheckpointChecksumLengthRule struct {
	MaxLength int
}

var _ GlobalPromoPlanCheckpointRule = (*GlobalPromoPlanCheckpointChecksumLengthRule)(nil)

func (g *GlobalPromoPlanCheckpointChecksumLengthRule) Check(item *GlobalPromoPlanCheckpoint) []string {
	size := len(item.Checksum)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("checksum is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalPromoPlanCheckpointRequiredChecksumRule struct {
	Message string
}

var _ GlobalPromoPlanCheckpointRule = (*GlobalPromoPlanCheckpointRequiredChecksumRule)(nil)

func (g *GlobalPromoPlanCheckpointRequiredChecksumRule) Check(item *GlobalPromoPlanCheckpoint) []string {
	if strings.TrimSpace(item.Checksum) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalPromoPlanCheckpointValidator runs every rule of a global promo plan checkpoint.
type GlobalPromoPlanCheckpointValidator struct {
	Rules []GlobalPromoPlanCheckpointRule
}

func (g *GlobalPromoPlanCheckpointValidator) Validate(item *GlobalPromoPlanCheckpoint) []string {
	problems := []string{}
	for _, rule := range g.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (g *GlobalPromoPlanCheckpointValidator) RequireValid(item *GlobalPromoPlanCheckpoint) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalPromoPlanCheckpointValidator) ValidateAll(items []*GlobalPromoPlanCheckpoint) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalPromoPlanCheckpointValidator() *GlobalPromoPlanCheckpointValidator {
	return &GlobalPromoPlanCheckpointValidator{
		Rules: []GlobalPromoPlanCheckpointRule{
			&GlobalPromoPlanCheckpointCodeLengthRule{MaxLength: 1000},
			&GlobalPromoPlanCheckpointChecksumLengthRule{MaxLength: 120},
			&GlobalPromoPlanCheckpointRequiredChecksumRule{
				Message: "global promo plan checkpoint needs an entry",
			},
		},
	}
}

// GlobalPromoPlanCheckpointStore keeps global promo plan checkpoints by code.
type GlobalPromoPlanCheckpointStore interface {
	Find(code string) (*GlobalPromoPlanCheckpoint, bool)
	Save(item *GlobalPromoPlanCheckpoint)
	Remove(code string) bool
	List() []*GlobalPromoPlanCheckpoint
}

// MemoryGlobalPromoPlanCheckpointStore keeps records in memory, in the order they were first saved.
type MemoryGlobalPromoPlanCheckpointStore struct {
	Items map[string]*GlobalPromoPlanCheckpoint
	Order []string
}

var _ GlobalPromoPlanCheckpointStore = (*MemoryGlobalPromoPlanCheckpointStore)(nil)

func (m *MemoryGlobalPromoPlanCheckpointStore) Find(code string) (*GlobalPromoPlanCheckpoint, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryGlobalPromoPlanCheckpointStore) Save(item *GlobalPromoPlanCheckpoint) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryGlobalPromoPlanCheckpointStore) Remove(code string) bool {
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

func (m *MemoryGlobalPromoPlanCheckpointStore) List() []*GlobalPromoPlanCheckpoint {
	out := []*GlobalPromoPlanCheckpoint{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryGlobalPromoPlanCheckpointStore() GlobalPromoPlanCheckpointStore {
	return &MemoryGlobalPromoPlanCheckpointStore{
		Items: map[string]*GlobalPromoPlanCheckpoint{},
		Order: []string{},
	}
}

// CachedGlobalPromoPlanCheckpointStore serves reads from a short-lived cache in front of another store.
type CachedGlobalPromoPlanCheckpointStore struct {
	Inner  GlobalPromoPlanCheckpointStore
	Cache  *cache.TTLCache[*GlobalPromoPlanCheckpoint]
	Hits   int
	Misses int
}

var _ GlobalPromoPlanCheckpointStore = (*CachedGlobalPromoPlanCheckpointStore)(nil)

func (c *CachedGlobalPromoPlanCheckpointStore) Find(code string) (*GlobalPromoPlanCheckpoint, bool) {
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

func (c *CachedGlobalPromoPlanCheckpointStore) Save(item *GlobalPromoPlanCheckpoint) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedGlobalPromoPlanCheckpointStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedGlobalPromoPlanCheckpointStore) List() []*GlobalPromoPlanCheckpoint {
	return c.Inner.List()
}

func NewCachedGlobalPromoPlanCheckpointStore(inner GlobalPromoPlanCheckpointStore, ttl int, clockValue clock.Clock) GlobalPromoPlanCheckpointStore {
	return &CachedGlobalPromoPlanCheckpointStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*GlobalPromoPlanCheckpoint](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// GlobalPromoPlanCheckpointQuery selects global promo plan checkpoints. Empty fields match all.
type GlobalPromoPlanCheckpointQuery struct {
	Title    string
	MinScore float64
	Statuses []string
	Limit    int
}

func (g *GlobalPromoPlanCheckpointQuery) Matches(item *GlobalPromoPlanCheckpoint) bool {
	if g.Title != "" && text.Normalize(item.Title) != text.Normalize(g.Title) {
		return false
	}
	if item.Score < g.MinScore {
		return false
	}
	if len(g.Statuses) > 0 && !slices.Contains(g.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (g *GlobalPromoPlanCheckpointQuery) Apply(items []*GlobalPromoPlanCheckpoint) []*GlobalPromoPlanCheckpoint {
	matched := collections.Filter(items, func(candidate *GlobalPromoPlanCheckpoint) bool { return g.Matches(candidate) })
	if g.Limit > 0 && len(matched) > g.Limit {
		return collections.Take(matched, g.Limit)
	}
	return matched
}

func FindGlobalPromoPlanCheckpoints(store GlobalPromoPlanCheckpointStore, query *GlobalPromoPlanCheckpointQuery) []*GlobalPromoPlanCheckpoint {
	return query.Apply(store.List())
}

// GlobalPromoPlanCheckpointModifier is one step of the global promo plan checkpoint calculation.
type GlobalPromoPlanCheckpointModifier interface {
	Describe() string
	Adjust(item *GlobalPromoPlanCheckpoint, value float64) float64
}

type FlaggedGlobalPromoPlanCheckpointAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalPromoPlanCheckpointModifier = (*FlaggedGlobalPromoPlanCheckpointAdjuster)(nil)

func (f *FlaggedGlobalPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalPromoPlanCheckpointAdjuster) Adjust(item *GlobalPromoPlanCheckpoint, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredGlobalPromoPlanCheckpointAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalPromoPlanCheckpointModifier = (*TieredGlobalPromoPlanCheckpointAdjuster)(nil)

func (tgppca *TieredGlobalPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgppca.Bounds))
}

func (tgppca *TieredGlobalPromoPlanCheckpointAdjuster) Adjust(item *GlobalPromoPlanCheckpoint, value float64) float64 {
	for index := range len(tgppca.Bounds) {
		if value <= tgppca.Bounds[index] && index < len(tgppca.Rates) {
			return value * tgppca.Rates[index]
		}
	}
	return value
}

type CapGlobalPromoPlanCheckpointAdjuster struct {
	Cap float64
}

var _ GlobalPromoPlanCheckpointModifier = (*CapGlobalPromoPlanCheckpointAdjuster)(nil)

func (c *CapGlobalPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapGlobalPromoPlanCheckpointAdjuster) Adjust(item *GlobalPromoPlanCheckpoint, value float64) float64 {
	return min(value, c.Cap)
}

type RoundingGlobalPromoPlanCheckpointAdjuster struct {
	Step float64
}

var _ GlobalPromoPlanCheckpointModifier = (*RoundingGlobalPromoPlanCheckpointAdjuster)(nil)

func (r *RoundingGlobalPromoPlanCheckpointAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingGlobalPromoPlanCheckpointAdjuster) Adjust(item *GlobalPromoPlanCheckpoint, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// GlobalPromoPlanCheckpointEngine runs the global promo plan checkpoint steps in order and keeps a trace of
// each.
type GlobalPromoPlanCheckpointEngine struct {
	Steps   []GlobalPromoPlanCheckpointModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalPromoPlanCheckpointEngine) Price(item *GlobalPromoPlanCheckpoint) float64 {
	current := item.AdjustedValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalPromoPlanCheckpointEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalPromoPlanCheckpointEngine) EvaluateAll(items []*GlobalPromoPlanCheckpoint) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Price(item)
	}
	return results
}

func DefaultGlobalPromoPlanCheckpointEngine(flagsValue *flags.Registry) *GlobalPromoPlanCheckpointEngine {
	return &GlobalPromoPlanCheckpointEngine{
		Steps: []GlobalPromoPlanCheckpointModifier{
			&FlaggedGlobalPromoPlanCheckpointAdjuster{
				Flags:   flagsValue,
				Flag:    "global-promo-plan-checkpoint-manual",
				Percent: -2.3,
			},
			&TieredGlobalPromoPlanCheckpointAdjuster{
				Bounds: []float64{1334.0, 8367.0},
				Rates:  []float64{0.99, 1.05},
			},
			&CapGlobalPromoPlanCheckpointAdjuster{Cap: 49531.0},
			&RoundingGlobalPromoPlanCheckpointAdjuster{Step: 0.05},
		},
		Trace:   []string{},
		Floor:   2.6,
		Ceiling: 13042.9,
	}
}

func GlobalPromoPlanCheckpointSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 300 {
		return 0
	}
	return span / 86400
}

func GlobalPromoPlanCheckpointBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

// NormalizeGlobalPromoPlanCheckpointCode puts a global promo plan checkpoint code in its canonical GPPC-
// form.
func NormalizeGlobalPromoPlanCheckpointCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "GPPC-") {
		return clean
	}
	return fmt.Sprintf("GPPC-%v", strings.ReplaceAll(clean, " ", "-"))
}
