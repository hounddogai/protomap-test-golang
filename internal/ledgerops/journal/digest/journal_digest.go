// Package digest holds the journal digest records of ledgerops's journal work, and the rules, stores, and
// calculations around them.
package digest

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

// JournalDigestStatus where a journal digest is in its life cycle.
type JournalDigestStatus string

const (
	JournalDigestStatusNew     JournalDigestStatus = "new"
	JournalDigestStatusQueued  JournalDigestStatus = "queued"
	JournalDigestStatusRunning JournalDigestStatus = "running"
	JournalDigestStatusDone    JournalDigestStatus = "done"
	JournalDigestStatusFailed  JournalDigestStatus = "failed"
)

// JournalDigest is a journal digest. Its code is unique within a tenant.
type JournalDigest struct {
	Code     string
	Title    string
	Priority int
	Weight   float64
	Summary  string
	Channel  string
	Unit     string
	Status   JournalDigestStatus
}

// IsTerminal reports whether the record can no longer change status.
func (j *JournalDigest) IsTerminal() bool {
	switch j.Status {
	case JournalDigestStatusFailed:
		return true
	}
	return false
}

func (j *JournalDigest) CanMoveTo(next JournalDigestStatus) bool {
	switch j.Status {
	case JournalDigestStatusNew:
		return next == JournalDigestStatusQueued || next == JournalDigestStatusRunning
	case JournalDigestStatusQueued:
		switch next {
		case JournalDigestStatusRunning:
			return true
		}
		return false
	case JournalDigestStatusRunning:
		switch next {
		case JournalDigestStatusDone, JournalDigestStatusFailed:
			return true
		}
		return false
	case JournalDigestStatusDone:
		return next == JournalDigestStatusFailed
	}
	return false
}

func (j *JournalDigest) MoveTo(next JournalDigestStatus) error {
	if !j.CanMoveTo(next) {
		return fmt.Errorf("journal digest %v cannot move from %v to %v", j.Code, j.Status, next)
	}
	j.Status = next
	return nil
}

func (j *JournalDigest) Label() string {
	return fmt.Sprintf("%v (%v)", j.Code, j.Title)
}

func (j *JournalDigest) WeightedVolume() float64 {
	return math.Round((float64(j.Priority)-j.Weight)*100) / 100
}

func (j *JournalDigest) Copy() *JournalDigest {
	return &JournalDigest{
		Code:     j.Code,
		Title:    j.Title,
		Priority: j.Priority,
		Weight:   j.Weight,
		Summary:  j.Summary,
		Channel:  j.Channel,
		Unit:     j.Unit,
		Status:   j.Status,
	}
}

func (j *JournalDigest) GroupKey() string {
	return text.Normalize(j.Channel)
}

// NewJournalDigest starts a journal digest in status new.
func NewJournalDigest(code string, title string) *JournalDigest {
	return &JournalDigest{
		Code:     code,
		Title:    title,
		Priority: 0,
		Weight:   0.0,
		Summary:  "",
		Channel:  "",
		Unit:     "",
		Status:   JournalDigestStatusNew,
	}
}

// JournalDigestRule is a rule a journal digest must pass. Check returns its problems, or none.
type JournalDigestRule interface {
	Check(item *JournalDigest) []string
}

type JournalDigestChannelLengthRule struct {
	MaxLength int
}

var _ JournalDigestRule = (*JournalDigestChannelLengthRule)(nil)

func (j *JournalDigestChannelLengthRule) Check(item *JournalDigest) []string {
	size := len(item.Channel)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalDigestRequiredTitleRule struct {
	Message string
}

var _ JournalDigestRule = (*JournalDigestRequiredTitleRule)(nil)

func (j *JournalDigestRequiredTitleRule) Check(item *JournalDigest) []string {
	if strings.TrimSpace(item.Title) == "" {
		return []string{j.Message}
	}
	return []string{}
}

type JournalDigestCodeLengthRule struct {
	MaxLength int
}

var _ JournalDigestRule = (*JournalDigestCodeLengthRule)(nil)

func (j *JournalDigestCodeLengthRule) Check(item *JournalDigest) []string {
	size := len(item.Code)
	if size > j.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, j.MaxLength)}
	}
	return []string{}
}

type JournalDigestCodePrefixRule struct {
	Prefix string
}

var _ JournalDigestRule = (*JournalDigestCodePrefixRule)(nil)

func (j *JournalDigestCodePrefixRule) Check(item *JournalDigest) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(j.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", j.Prefix)}
	}
	return []string{}
}

// JournalDigestValidator runs every rule of a journal digest.
type JournalDigestValidator struct {
	Rules []JournalDigestRule
}

func (j *JournalDigestValidator) Validate(item *JournalDigest) []string {
	problems := []string{}
	for _, rule := range j.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (j *JournalDigestValidator) RequireValid(item *JournalDigest) error {
	problems := j.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (j *JournalDigestValidator) ValidateAll(items []*JournalDigest) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := j.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultJournalDigestValidator() *JournalDigestValidator {
	return &JournalDigestValidator{
		Rules: []JournalDigestRule{
			&JournalDigestChannelLengthRule{MaxLength: 1000},
			&JournalDigestRequiredTitleRule{Message: "journal digest needs an entry"},
			&JournalDigestCodeLengthRule{MaxLength: 32},
			&JournalDigestCodePrefixRule{Prefix: "OPS"},
		},
	}
}

// JournalDigestStore keeps journal digests by code.
type JournalDigestStore interface {
	Find(code string) (*JournalDigest, bool)
	Save(item *JournalDigest)
	Remove(code string) bool
	List() []*JournalDigest
}

// MemoryJournalDigestStore keeps records in memory, in the order they were first saved.
type MemoryJournalDigestStore struct {
	Items map[string]*JournalDigest
	Order []string
}

var _ JournalDigestStore = (*MemoryJournalDigestStore)(nil)

func (m *MemoryJournalDigestStore) Find(code string) (*JournalDigest, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryJournalDigestStore) Save(item *JournalDigest) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryJournalDigestStore) Remove(code string) bool {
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

func (m *MemoryJournalDigestStore) List() []*JournalDigest {
	out := []*JournalDigest{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryJournalDigestStore() JournalDigestStore {
	return &MemoryJournalDigestStore{Items: map[string]*JournalDigest{}, Order: []string{}}
}

// CachedJournalDigestStore serves reads from a short-lived cache in front of another store.
type CachedJournalDigestStore struct {
	Inner  JournalDigestStore
	Cache  *cache.TTLCache[*JournalDigest]
	Hits   int
	Misses int
}

var _ JournalDigestStore = (*CachedJournalDigestStore)(nil)

func (c *CachedJournalDigestStore) Find(code string) (*JournalDigest, bool) {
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

func (c *CachedJournalDigestStore) Save(item *JournalDigest) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedJournalDigestStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedJournalDigestStore) List() []*JournalDigest {
	return c.Inner.List()
}

func NewCachedJournalDigestStore(inner JournalDigestStore, ttl int, clockValue clock.Clock) JournalDigestStore {
	return &CachedJournalDigestStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*JournalDigest](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// JournalDigestQuery selects journal digests. Empty fields match all.
type JournalDigestQuery struct {
	Channel     string
	MinPriority int
	Statuses    []string
	Limit       int
}

func (j *JournalDigestQuery) Matches(item *JournalDigest) bool {
	if j.Channel != "" && text.Normalize(item.Channel) != text.Normalize(j.Channel) {
		return false
	}
	if item.Priority < j.MinPriority {
		return false
	}
	if len(j.Statuses) > 0 && !slices.Contains(j.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (j *JournalDigestQuery) Apply(items []*JournalDigest) []*JournalDigest {
	matched := collections.Filter(items, func(candidate *JournalDigest) bool { return j.Matches(candidate) })
	if j.Limit > 0 && len(matched) > j.Limit {
		return collections.Take(matched, j.Limit)
	}
	return matched
}

func FindJournalDigests(store JournalDigestStore, query *JournalDigestQuery) []*JournalDigest {
	return query.Apply(store.List())
}

// JournalDigestModifier is one step of the journal digest calculation.
type JournalDigestModifier interface {
	Describe() string
	Adjust(item *JournalDigest, value float64) float64
}

type ChannelJournalDigestAdjuster struct {
	Factors map[string]float64
}

var _ JournalDigestModifier = (*ChannelJournalDigestAdjuster)(nil)

func (c *ChannelJournalDigestAdjuster) Describe() string {
	return "by channel"
}

func (c *ChannelJournalDigestAdjuster) Adjust(item *JournalDigest, value float64) float64 {
	factor, ok := c.Factors[item.GroupKey()]
	if !ok {
		return value
	}
	return value * factor
}

type CapJournalDigestAdjuster struct {
	Cap float64
}

var _ JournalDigestModifier = (*CapJournalDigestAdjuster)(nil)

func (c *CapJournalDigestAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapJournalDigestAdjuster) Adjust(item *JournalDigest, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedJournalDigestAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ JournalDigestModifier = (*FlaggedJournalDigestAdjuster)(nil)

func (f *FlaggedJournalDigestAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedJournalDigestAdjuster) Adjust(item *JournalDigest, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// JournalDigestEngine runs the journal digest steps in order and keeps a trace of each.
type JournalDigestEngine struct {
	Steps   []JournalDigestModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (j *JournalDigestEngine) Price(item *JournalDigest) float64 {
	current := item.WeightedVolume()
	j.Trace = []string{}
	for index := range len(j.Steps) {
		step := j.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			j.Trace = append(j.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < j.Floor {
		return j.Floor
	}
	if current > j.Ceiling {
		return j.Ceiling
	}
	return current
}

func (j *JournalDigestEngine) Explain() string {
	return strings.Join(j.Trace, "\n")
}

func (j *JournalDigestEngine) EvaluateAll(items []*JournalDigest) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = j.Price(item)
	}
	return results
}

func DefaultJournalDigestEngine(flagsValue *flags.Registry) *JournalDigestEngine {
	return &JournalDigestEngine{
		Steps: []JournalDigestModifier{
			&ChannelJournalDigestAdjuster{Factors: map[string]float64{"central": 1.1}},
			&CapJournalDigestAdjuster{Cap: 2678.0},
			&FlaggedJournalDigestAdjuster{Flags: flagsValue, Flag: "journal-digest-seasonal", Percent: 2.5},
		},
		Trace:   []string{},
		Floor:   4.1,
		Ceiling: 11871.5,
	}
}

// JournalDigestManager moves journal digests through their life cycle and keeps a journal of what it did.
type JournalDigestManager struct {
	Store     JournalDigestStore
	Validator *JournalDigestValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *JournalDigestEngine
}

func (j *JournalDigestManager) note(message string) {
	j.Journal = append(j.Journal, fmt.Sprintf("%v %v", j.Clock.Now(), message))
}

func (j *JournalDigestManager) Start(code string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal digest %v not found", code)
	}
	if err := j.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(JournalDigestStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (j *JournalDigestManager) Retire(code string, reason string) error {
	item, ok := j.Store.Find(code)
	if !ok {
		return fmt.Errorf("journal digest %v not found", code)
	}
	if item.IsTerminal() {
		j.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(JournalDigestStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	j.Store.Save(item)
	j.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (j *JournalDigestManager) Quote(code string) (float64, error) {
	item, ok := j.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("journal digest %v not found", code)
	}
	result := j.Engine.Price(item)
	j.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (j *JournalDigestManager) ReviewStale(cutoff int) int {
	changed := 0
	for _, item := range j.Store.List() {
		if item.IsTerminal() {
			continue
		}
		problems := j.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		j.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewJournalDigestManager(store JournalDigestStore, clockValue clock.Clock, flagsValue *flags.Registry) *JournalDigestManager {
	return &JournalDigestManager{
		Store:     store,
		Validator: DefaultJournalDigestValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultJournalDigestEngine(flagsValue),
	}
}

func JournalDigestWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 99)) * 0.36
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

func JournalDigestSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 60
}
