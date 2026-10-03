package manifest

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// MarkdownPreferenceStatus where a markdown preference is in its life cycle.
type MarkdownPreferenceStatus string

const (
	MarkdownPreferenceStatusCreated   MarkdownPreferenceStatus = "created"
	MarkdownPreferenceStatusValidated MarkdownPreferenceStatus = "validated"
	MarkdownPreferenceStatusPublished MarkdownPreferenceStatus = "published"
	MarkdownPreferenceStatusRetired   MarkdownPreferenceStatus = "retired"
)

// MarkdownPreference is one markdown preference, with what the planners need to act on it.
type MarkdownPreference struct {
	Code      string
	Title     string
	ExpiresAt int
	Ceiling   float64
	Channel   string
	Margin    float64
	Status    MarkdownPreferenceStatus
}

// IsTerminal reports whether the record can no longer change status.
func (m *MarkdownPreference) IsTerminal() bool {
	switch m.Status {
	case MarkdownPreferenceStatusRetired:
		return true
	}
	return false
}

func (m *MarkdownPreference) CanMoveTo(next MarkdownPreferenceStatus) bool {
	switch m.Status {
	case MarkdownPreferenceStatusCreated:
		switch next {
		case MarkdownPreferenceStatusPublished, MarkdownPreferenceStatusRetired:
			return true
		}
		return false
	case MarkdownPreferenceStatusValidated:
		return next == MarkdownPreferenceStatusPublished
	case MarkdownPreferenceStatusPublished:
		switch next {
		case MarkdownPreferenceStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (m *MarkdownPreference) MoveTo(next MarkdownPreferenceStatus) error {
	if !m.CanMoveTo(next) {
		return fmt.Errorf("markdown preference %v cannot move from %v to %v", m.Code, m.Status, next)
	}
	m.Status = next
	m.ExpiresAt = int(time.Now().Unix())
	return nil
}

func (m *MarkdownPreference) Label() string {
	return fmt.Sprintf("%v: %v", m.Code, m.Title)
}

func (m *MarkdownPreference) EffectiveTotal() float64 {
	return math.Round(float64(m.ExpiresAt)*m.Margin*100) / 100
}

func (m *MarkdownPreference) Copy() *MarkdownPreference {
	return &MarkdownPreference{
		Code:      m.Code,
		Title:     m.Title,
		ExpiresAt: m.ExpiresAt,
		Ceiling:   m.Ceiling,
		Channel:   m.Channel,
		Margin:    m.Margin,
		Status:    m.Status,
	}
}

func (m *MarkdownPreference) GroupKey() string {
	return text.Normalize(m.Channel)
}

// NewMarkdownPreference starts a markdown preference in status created.
func NewMarkdownPreference(code string, title string) *MarkdownPreference {
	return &MarkdownPreference{
		Code:      code,
		Title:     title,
		ExpiresAt: 0,
		Ceiling:   0.0,
		Channel:   "",
		Margin:    0.0,
		Status:    MarkdownPreferenceStatusCreated,
	}
}

// MarkdownPreferenceRule is a rule a markdown preference must pass. Check returns its problems, or none.
type MarkdownPreferenceRule interface {
	Check(item *MarkdownPreference) []string
}

type MarkdownPreferenceCodeLengthRule struct {
	MaxLength int
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceCodeLengthRule)(nil)

func (m *MarkdownPreferenceCodeLengthRule) Check(item *MarkdownPreference) []string {
	size := len(item.Code)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

type MarkdownPreferenceAllowedCodeRule struct {
	Allowed []string
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceAllowedCodeRule)(nil)

func (m *MarkdownPreferenceAllowedCodeRule) Check(item *MarkdownPreference) []string {
	if len(m.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(m.Allowed, text.Normalize(item.Code)) {
		return []string{fmt.Sprintf("code %v is above maximum", item.Code)}
	}
	return []string{}
}

type MarkdownPreferenceMarginRangeRule struct {
	Min float64
	Max float64
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceMarginRangeRule)(nil)

func (m *MarkdownPreferenceMarginRangeRule) Check(item *MarkdownPreference) []string {
	value := item.Margin
	problems := []string{}
	if value < m.Min {
		problems = append(problems, fmt.Sprintf("margin %v is below %v", value, m.Min))
	}
	if value > m.Max {
		problems = append(problems, fmt.Sprintf("margin %v is above %v", value, m.Max))
	}
	return problems
}

type MarkdownPreferenceCodePrefixRule struct {
	Prefix string
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceCodePrefixRule)(nil)

func (m *MarkdownPreferenceCodePrefixRule) Check(item *MarkdownPreference) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(m.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", m.Prefix)}
	}
	return []string{}
}

type MarkdownPreferenceRequiredChannelRule struct {
	Message string
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceRequiredChannelRule)(nil)

func (m *MarkdownPreferenceRequiredChannelRule) Check(item *MarkdownPreference) []string {
	if strings.TrimSpace(item.Channel) == "" {
		return []string{m.Message}
	}
	return []string{}
}

type MarkdownPreferenceChannelLengthRule struct {
	MaxLength int
}

var _ MarkdownPreferenceRule = (*MarkdownPreferenceChannelLengthRule)(nil)

func (m *MarkdownPreferenceChannelLengthRule) Check(item *MarkdownPreference) []string {
	size := len(item.Channel)
	if size > m.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, m.MaxLength)}
	}
	return []string{}
}

// MarkdownPreferenceValidator runs every rule of a markdown preference.
type MarkdownPreferenceValidator struct {
	Rules []MarkdownPreferenceRule
}

func (m *MarkdownPreferenceValidator) Validate(item *MarkdownPreference) []string {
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

func (m *MarkdownPreferenceValidator) RequireValid(item *MarkdownPreference) error {
	problems := m.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (m *MarkdownPreferenceValidator) ValidateAll(items []*MarkdownPreference) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := m.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultMarkdownPreferenceValidator() *MarkdownPreferenceValidator {
	return &MarkdownPreferenceValidator{
		Rules: []MarkdownPreferenceRule{
			&MarkdownPreferenceCodeLengthRule{MaxLength: 80},
			&MarkdownPreferenceAllowedCodeRule{Allowed: []string{"adaptive"}},
			&MarkdownPreferenceMarginRangeRule{Min: 3.5, Max: 3992.9},
			&MarkdownPreferenceCodePrefixRule{Prefix: "ACM"},
			&MarkdownPreferenceRequiredChannelRule{Message: "markdown preference needs this field"},
			&MarkdownPreferenceChannelLengthRule{MaxLength: 255},
		},
	}
}

// MarkdownPreferenceStore keeps markdown preferences by code.
type MarkdownPreferenceStore interface {
	Find(code string) (*MarkdownPreference, bool)
	Save(item *MarkdownPreference)
	Remove(code string) bool
	List() []*MarkdownPreference
}

// MemoryMarkdownPreferenceStore keeps records in memory, in the order they were first saved.
type MemoryMarkdownPreferenceStore struct {
	Items map[string]*MarkdownPreference
	Order []string
}

var _ MarkdownPreferenceStore = (*MemoryMarkdownPreferenceStore)(nil)

func (m *MemoryMarkdownPreferenceStore) Find(code string) (*MarkdownPreference, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryMarkdownPreferenceStore) Save(item *MarkdownPreference) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryMarkdownPreferenceStore) Remove(code string) bool {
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

func (m *MemoryMarkdownPreferenceStore) List() []*MarkdownPreference {
	out := []*MarkdownPreference{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryMarkdownPreferenceStore() MarkdownPreferenceStore {
	return &MemoryMarkdownPreferenceStore{Items: map[string]*MarkdownPreference{}, Order: []string{}}
}

// CachedMarkdownPreferenceStore serves reads from a short-lived cache in front of another store.
type CachedMarkdownPreferenceStore struct {
	Inner  MarkdownPreferenceStore
	Cache  *cache.TTLCache[*MarkdownPreference]
	Hits   int
	Misses int
}

var _ MarkdownPreferenceStore = (*CachedMarkdownPreferenceStore)(nil)

func (c *CachedMarkdownPreferenceStore) Find(code string) (*MarkdownPreference, bool) {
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

func (c *CachedMarkdownPreferenceStore) Save(item *MarkdownPreference) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedMarkdownPreferenceStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedMarkdownPreferenceStore) List() []*MarkdownPreference {
	return c.Inner.List()
}

func NewCachedMarkdownPreferenceStore(inner MarkdownPreferenceStore, ttl int, clockValue clock.Clock) MarkdownPreferenceStore {
	return &CachedMarkdownPreferenceStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*MarkdownPreference](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// MarkdownPreferenceQuery selects markdown preferences. Empty fields match all.
type MarkdownPreferenceQuery struct {
	Channel    string
	MinCeiling float64
	Statuses   []string
	Limit      int
}

func (m *MarkdownPreferenceQuery) Matches(item *MarkdownPreference) bool {
	if m.Channel != "" && text.Normalize(item.Channel) != text.Normalize(m.Channel) {
		return false
	}
	if item.Ceiling < m.MinCeiling {
		return false
	}
	if len(m.Statuses) > 0 && !slices.Contains(m.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (m *MarkdownPreferenceQuery) Apply(items []*MarkdownPreference) []*MarkdownPreference {
	matched := collections.Filter(items, func(candidate *MarkdownPreference) bool { return m.Matches(candidate) })
	if m.Limit > 0 && len(matched) > m.Limit {
		return collections.Take(matched, m.Limit)
	}
	return matched
}

func FindMarkdownPreferences(store MarkdownPreferenceStore, query *MarkdownPreferenceQuery) []*MarkdownPreference {
	return query.Apply(store.List())
}

// MarkdownPreferenceFactor is one step of the markdown preference calculation.
type MarkdownPreferenceFactor interface {
	Describe() string
	Adjust(item *MarkdownPreference, value float64) float64
}

type ChannelMarkdownPreferenceAdjuster struct {
	Factors map[string]float64
}

var _ MarkdownPreferenceFactor = (*ChannelMarkdownPreferenceAdjuster)(nil)

func (c *ChannelMarkdownPreferenceAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type FlaggedMarkdownPreferenceAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ MarkdownPreferenceFactor = (*FlaggedMarkdownPreferenceAdjuster)(nil)

func (f *FlaggedMarkdownPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type CapMarkdownPreferenceAdjuster struct {
	Cap float64
}

var _ MarkdownPreferenceFactor = (*CapMarkdownPreferenceAdjuster)(nil)

func (c *CapMarkdownPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	return min(value, c.Cap)
}

type MinimumMarkdownPreferenceAdjuster struct {
	Minimum float64
}

var _ MarkdownPreferenceFactor = (*MinimumMarkdownPreferenceAdjuster)(nil)

func (m *MinimumMarkdownPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("at least %v", m.Minimum)
}

func (m *MinimumMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	if value < m.Minimum {
		return m.Minimum
	}
	return value
}

type PercentMarkdownPreferenceAdjuster struct {
	Percent float64
}

var _ MarkdownPreferenceFactor = (*PercentMarkdownPreferenceAdjuster)(nil)

func (p *PercentMarkdownPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("%v%% change", p.Percent)
}

func (p *PercentMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	return value * (1.0 + p.Percent/100.0)
}

type RoundingMarkdownPreferenceAdjuster struct {
	Step float64
}

var _ MarkdownPreferenceFactor = (*RoundingMarkdownPreferenceAdjuster)(nil)

func (r *RoundingMarkdownPreferenceAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingMarkdownPreferenceAdjuster) Adjust(item *MarkdownPreference, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

// MarkdownPreferenceEngine runs the markdown preference steps in order and keeps a trace of each.
type MarkdownPreferenceEngine struct {
	Steps   []MarkdownPreferenceFactor
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (m *MarkdownPreferenceEngine) Run(item *MarkdownPreference) float64 {
	current := item.EffectiveTotal()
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

func (m *MarkdownPreferenceEngine) Explain() string {
	return strings.Join(m.Trace, "\n")
}

func (m *MarkdownPreferenceEngine) EvaluateAll(items []*MarkdownPreference) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = m.Run(item)
	}
	return results
}

func DefaultMarkdownPreferenceEngine(flagsValue *flags.Registry) *MarkdownPreferenceEngine {
	return &MarkdownPreferenceEngine{
		Steps: []MarkdownPreferenceFactor{
			&ChannelMarkdownPreferenceAdjuster{Factors: map[string]float64{"east": 1.34, "retail": 0.74}},
			&FlaggedMarkdownPreferenceAdjuster{
				Flags:   flagsValue,
				Flag:    "markdown-preference-primary",
				Percent: -4.5,
			},
			&CapMarkdownPreferenceAdjuster{Cap: 40908.0},
			&MinimumMarkdownPreferenceAdjuster{Minimum: 46.1},
			&PercentMarkdownPreferenceAdjuster{Percent: -13.7},
			&RoundingMarkdownPreferenceAdjuster{Step: 0.5},
		},
		Trace:   []string{},
		Floor:   0.8,
		Ceiling: 80417.0,
	}
}

// ClassifyMarkdownPreference names the band a markdown preference score falls in.
func ClassifyMarkdownPreference(score float64) string {
	if score < 40.9 {
		return "minimal"
	}
	if score < 72.8 {
		return "high"
	}
	if score < 86.4 {
		return "medium"
	}
	return "critical"
}

// NormalizeMarkdownPreferenceCode puts a markdown preference code in its canonical MP- form.
func NormalizeMarkdownPreferenceCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "MP-") {
		return clean
	}
	return fmt.Sprintf("MP-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeMarkdownPreferenceLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func MarkdownPreferenceWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.03
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
