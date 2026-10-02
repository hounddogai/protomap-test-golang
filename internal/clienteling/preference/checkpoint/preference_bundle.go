package checkpoint

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceBundleStatus where a preference bundle is in its life cycle.
type PreferenceBundleStatus string

const (
	PreferenceBundleStatusRequested PreferenceBundleStatus = "requested"
	PreferenceBundleStatusGranted   PreferenceBundleStatus = "granted"
	PreferenceBundleStatusRevoked   PreferenceBundleStatus = "revoked"
	PreferenceBundleStatusExpired   PreferenceBundleStatus = "expired"
)

// PreferenceBundle is a preference bundle. Its code is unique within a tenant.
type PreferenceBundle struct {
	Code     string
	Title    string
	Score    float64
	Version  int
	PackSize int
	Channel  string
	Cost     float64
	Limit    int
	Status   PreferenceBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceBundle) IsTerminal() bool {
	switch p.Status {
	case PreferenceBundleStatusExpired:
		return true
	}
	return false
}

func (p *PreferenceBundle) CanMoveTo(next PreferenceBundleStatus) bool {
	switch p.Status {
	case PreferenceBundleStatusRequested:
		return next == PreferenceBundleStatusExpired
	case PreferenceBundleStatusGranted:
		switch next {
		case PreferenceBundleStatusRevoked, PreferenceBundleStatusExpired:
			return true
		}
		return false
	case PreferenceBundleStatusRevoked:
		return next == PreferenceBundleStatusExpired
	}
	return false
}

func (p *PreferenceBundle) MoveTo(next PreferenceBundleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference bundle %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.Version += 1
	return nil
}

func (p *PreferenceBundle) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PreferenceBundle) NetTotal() float64 {
	return math.Round((float64(p.Version)-p.Cost)*100) / 100
}

func (p *PreferenceBundle) Copy() *PreferenceBundle {
	return &PreferenceBundle{
		Code:     p.Code,
		Title:    p.Title,
		Score:    p.Score,
		Version:  p.Version,
		PackSize: p.PackSize,
		Channel:  p.Channel,
		Cost:     p.Cost,
		Limit:    p.Limit,
		Status:   p.Status,
	}
}

func (p *PreferenceBundle) GroupKey() string {
	return text.Normalize(p.Channel)
}

// NewPreferenceBundle starts a preference bundle in status requested.
func NewPreferenceBundle(code string, title string) *PreferenceBundle {
	return &PreferenceBundle{
		Code:     code,
		Title:    title,
		Score:    0.0,
		Version:  0,
		PackSize: 0,
		Channel:  "",
		Cost:     0.0,
		Limit:    0,
		Status:   PreferenceBundleStatusRequested,
	}
}

// PreferenceBundleRule is a rule a preference bundle must pass. Check returns its problems, or none.
type PreferenceBundleRule interface {
	Check(item *PreferenceBundle) []string
}

type PreferenceBundleScoreRangeRule struct {
	Min float64
	Max float64
}

var _ PreferenceBundleRule = (*PreferenceBundleScoreRangeRule)(nil)

func (p *PreferenceBundleScoreRangeRule) Check(item *PreferenceBundle) []string {
	value := item.Score
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("score %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceBundleTitleLengthRule struct {
	MaxLength int
}

var _ PreferenceBundleRule = (*PreferenceBundleTitleLengthRule)(nil)

func (p *PreferenceBundleTitleLengthRule) Check(item *PreferenceBundle) []string {
	size := len(item.Title)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceBundlePackSizeRangeRule struct {
	Min int
	Max int
}

var _ PreferenceBundleRule = (*PreferenceBundlePackSizeRangeRule)(nil)

func (p *PreferenceBundlePackSizeRangeRule) Check(item *PreferenceBundle) []string {
	value := item.PackSize
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("pack size %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PreferenceBundleRequiredCodeRule struct {
	Message string
}

var _ PreferenceBundleRule = (*PreferenceBundleRequiredCodeRule)(nil)

func (p *PreferenceBundleRequiredCodeRule) Check(item *PreferenceBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceBundleChannelLengthRule struct {
	MaxLength int
}

var _ PreferenceBundleRule = (*PreferenceBundleChannelLengthRule)(nil)

func (p *PreferenceBundleChannelLengthRule) Check(item *PreferenceBundle) []string {
	size := len(item.Channel)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("channel is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceBundleValidator runs every rule of a preference bundle.
type PreferenceBundleValidator struct {
	Rules []PreferenceBundleRule
}

func (p *PreferenceBundleValidator) Validate(item *PreferenceBundle) []string {
	problems := []string{}
	for _, rule := range p.Rules {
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

func (p *PreferenceBundleValidator) RequireValid(item *PreferenceBundle) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceBundleValidator) ValidateAll(items []*PreferenceBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceBundleValidator() *PreferenceBundleValidator {
	return &PreferenceBundleValidator{
		Rules: []PreferenceBundleRule{
			&PreferenceBundleScoreRangeRule{Min: 7.3, Max: 930.3},
			&PreferenceBundleTitleLengthRule{MaxLength: 3600},
			&PreferenceBundlePackSizeRangeRule{Min: 32, Max: 80},
			&PreferenceBundleRequiredCodeRule{Message: "preference bundle needs this field"},
			&PreferenceBundleChannelLengthRule{MaxLength: 255},
		},
	}
}

// PreferenceBundleStore keeps preference bundles by code.
type PreferenceBundleStore interface {
	Find(code string) (*PreferenceBundle, bool)
	Save(item *PreferenceBundle)
	Remove(code string) bool
	List() []*PreferenceBundle
}

// MemoryPreferenceBundleStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceBundleStore struct {
	Items map[string]*PreferenceBundle
	Order []string
}

var _ PreferenceBundleStore = (*MemoryPreferenceBundleStore)(nil)

func (m *MemoryPreferenceBundleStore) Find(code string) (*PreferenceBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceBundleStore) Save(item *PreferenceBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceBundleStore) Remove(code string) bool {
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

func (m *MemoryPreferenceBundleStore) List() []*PreferenceBundle {
	out := []*PreferenceBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceBundleStore() PreferenceBundleStore {
	return &MemoryPreferenceBundleStore{Items: map[string]*PreferenceBundle{}, Order: []string{}}
}

// CachedPreferenceBundleStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceBundleStore struct {
	Inner  PreferenceBundleStore
	Cache  *cache.TTLCache[*PreferenceBundle]
	Hits   int
	Misses int
}

var _ PreferenceBundleStore = (*CachedPreferenceBundleStore)(nil)

func (c *CachedPreferenceBundleStore) Find(code string) (*PreferenceBundle, bool) {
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

func (c *CachedPreferenceBundleStore) Save(item *PreferenceBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceBundleStore) List() []*PreferenceBundle {
	return c.Inner.List()
}

func NewCachedPreferenceBundleStore(inner PreferenceBundleStore, ttl int, clockValue clock.Clock) PreferenceBundleStore {
	return &CachedPreferenceBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceBundle](64, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceBundleQuery selects preference bundles. Empty fields match all.
type PreferenceBundleQuery struct {
	Channel     string
	MinPackSize int
	Statuses    []string
	Limit       int
}

func (p *PreferenceBundleQuery) Matches(item *PreferenceBundle) bool {
	if p.Channel != "" && text.Normalize(item.Channel) != text.Normalize(p.Channel) {
		return false
	}
	if item.PackSize < p.MinPackSize {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceBundleQuery) Apply(items []*PreferenceBundle) []*PreferenceBundle {
	matched := collections.Filter(items, func(candidate *PreferenceBundle) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceBundles(store PreferenceBundleStore, query *PreferenceBundleQuery) []*PreferenceBundle {
	return query.Apply(store.List())
}

func MergePreferenceBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ProbePreferenceBundle runs the default retry policy against a probe that succeeds late.
func ProbePreferenceBundle() int {
	policy := retry.DefaultPolicy("preference-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
