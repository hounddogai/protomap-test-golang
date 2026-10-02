package baseline

import (
	"fmt"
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

// OnboardingRollupStatus where a onboarding rollup is in its life cycle.
type OnboardingRollupStatus string

const (
	OnboardingRollupStatusNew     OnboardingRollupStatus = "new"
	OnboardingRollupStatusQueued  OnboardingRollupStatus = "queued"
	OnboardingRollupStatusRunning OnboardingRollupStatus = "running"
	OnboardingRollupStatusDone    OnboardingRollupStatus = "done"
	OnboardingRollupStatusFailed  OnboardingRollupStatus = "failed"
)

// OnboardingRollup is a onboarding rollup. Its code is unique within a tenant.
type OnboardingRollup struct {
	Code      string
	Name      string
	BatchSize int
	Summary   string
	Country   string
	Category  string
	Currency  string
	Status    OnboardingRollupStatus
}

// IsTerminal reports whether the record can no longer change status.
func (o *OnboardingRollup) IsTerminal() bool {
	switch o.Status {
	case OnboardingRollupStatusFailed:
		return true
	}
	return false
}

func (o *OnboardingRollup) CanMoveTo(next OnboardingRollupStatus) bool {
	switch o.Status {
	case OnboardingRollupStatusNew:
		return next == OnboardingRollupStatusQueued || next == OnboardingRollupStatusRunning
	case OnboardingRollupStatusQueued:
		switch next {
		case OnboardingRollupStatusRunning:
			return true
		}
		return false
	case OnboardingRollupStatusRunning:
		return next == OnboardingRollupStatusDone || next == OnboardingRollupStatusFailed
	case OnboardingRollupStatusDone:
		switch next {
		case OnboardingRollupStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (o *OnboardingRollup) MoveTo(next OnboardingRollupStatus) error {
	if !o.CanMoveTo(next) {
		return fmt.Errorf("onboarding rollup %v cannot move from %v to %v", o.Code, o.Status, next)
	}
	o.Status = next
	return nil
}

func (o *OnboardingRollup) Label() string {
	return fmt.Sprintf("%v [%v]", o.Code, o.Name)
}

func (o *OnboardingRollup) MeasuredValue() float64 {
	return float64(o.BatchSize)
}

func (o *OnboardingRollup) Copy() *OnboardingRollup {
	return &OnboardingRollup{
		Code:      o.Code,
		Name:      o.Name,
		BatchSize: o.BatchSize,
		Summary:   o.Summary,
		Country:   o.Country,
		Category:  o.Category,
		Currency:  o.Currency,
		Status:    o.Status,
	}
}

func (o *OnboardingRollup) GroupKey() string {
	return text.Normalize(o.Country)
}

// NewOnboardingRollup starts a onboarding rollup in status new.
func NewOnboardingRollup(code string, name string) *OnboardingRollup {
	return &OnboardingRollup{
		Code:      code,
		Name:      name,
		BatchSize: 0,
		Summary:   "",
		Country:   "",
		Category:  "",
		Currency:  "",
		Status:    OnboardingRollupStatusNew,
	}
}

// OnboardingRollupRule is a rule a onboarding rollup must pass. Check returns its problems, or none.
type OnboardingRollupRule interface {
	Check(item *OnboardingRollup) []string
}

type OnboardingRollupRequiredSummaryRule struct {
	Message string
}

var _ OnboardingRollupRule = (*OnboardingRollupRequiredSummaryRule)(nil)

func (o *OnboardingRollupRequiredSummaryRule) Check(item *OnboardingRollup) []string {
	if strings.TrimSpace(item.Summary) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingRollupSummaryLengthRule struct {
	MaxLength int
}

var _ OnboardingRollupRule = (*OnboardingRollupSummaryLengthRule)(nil)

func (o *OnboardingRollupSummaryLengthRule) Check(item *OnboardingRollup) []string {
	size := len(item.Summary)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("summary is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingRollupRequiredCodeRule struct {
	Message string
}

var _ OnboardingRollupRule = (*OnboardingRollupRequiredCodeRule)(nil)

func (o *OnboardingRollupRequiredCodeRule) Check(item *OnboardingRollup) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{o.Message}
	}
	return []string{}
}

type OnboardingRollupNameLengthRule struct {
	MaxLength int
}

var _ OnboardingRollupRule = (*OnboardingRollupNameLengthRule)(nil)

func (o *OnboardingRollupNameLengthRule) Check(item *OnboardingRollup) []string {
	size := len(item.Name)
	if size > o.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, o.MaxLength)}
	}
	return []string{}
}

type OnboardingRollupAllowedNameRule struct {
	Allowed []string
}

var _ OnboardingRollupRule = (*OnboardingRollupAllowedNameRule)(nil)

func (o *OnboardingRollupAllowedNameRule) Check(item *OnboardingRollup) []string {
	if len(o.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(o.Allowed, text.Normalize(item.Name)) {
		return []string{fmt.Sprintf("name %v is stale", item.Name)}
	}
	return []string{}
}

type OnboardingRollupRequiredCountryRule struct {
	Message string
}

var _ OnboardingRollupRule = (*OnboardingRollupRequiredCountryRule)(nil)

func (o *OnboardingRollupRequiredCountryRule) Check(item *OnboardingRollup) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{o.Message}
	}
	return []string{}
}

// OnboardingRollupValidator runs every rule of a onboarding rollup.
type OnboardingRollupValidator struct {
	Rules []OnboardingRollupRule
}

func (o *OnboardingRollupValidator) Validate(item *OnboardingRollup) []string {
	problems := []string{}
	for _, rule := range o.Rules {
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

func (o *OnboardingRollupValidator) RequireValid(item *OnboardingRollup) error {
	problems := o.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (o *OnboardingRollupValidator) ValidateAll(items []*OnboardingRollup) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := o.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultOnboardingRollupValidator() *OnboardingRollupValidator {
	return &OnboardingRollupValidator{
		Rules: []OnboardingRollupRule{
			&OnboardingRollupRequiredSummaryRule{Message: "onboarding rollup needs an entry"},
			&OnboardingRollupSummaryLengthRule{MaxLength: 16},
			&OnboardingRollupRequiredCodeRule{Message: "onboarding rollup needs a value"},
			&OnboardingRollupNameLengthRule{MaxLength: 86400},
			&OnboardingRollupAllowedNameRule{Allowed: []string{"manual", "legacy", "adaptive"}},
			&OnboardingRollupRequiredCountryRule{Message: "onboarding rollup needs this field"},
		},
	}
}

// OnboardingRollupStore keeps onboarding rollups by code.
type OnboardingRollupStore interface {
	Find(code string) (*OnboardingRollup, bool)
	Save(item *OnboardingRollup)
	Remove(code string) bool
	List() []*OnboardingRollup
}

// MemoryOnboardingRollupStore keeps records in memory, in the order they were first saved.
type MemoryOnboardingRollupStore struct {
	Items map[string]*OnboardingRollup
	Order []string
}

var _ OnboardingRollupStore = (*MemoryOnboardingRollupStore)(nil)

func (m *MemoryOnboardingRollupStore) Find(code string) (*OnboardingRollup, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryOnboardingRollupStore) Save(item *OnboardingRollup) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryOnboardingRollupStore) Remove(code string) bool {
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

func (m *MemoryOnboardingRollupStore) List() []*OnboardingRollup {
	out := []*OnboardingRollup{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryOnboardingRollupStore() OnboardingRollupStore {
	return &MemoryOnboardingRollupStore{Items: map[string]*OnboardingRollup{}, Order: []string{}}
}

// CachedOnboardingRollupStore serves reads from a short-lived cache in front of another store.
type CachedOnboardingRollupStore struct {
	Inner  OnboardingRollupStore
	Cache  *cache.TTLCache[*OnboardingRollup]
	Hits   int
	Misses int
}

var _ OnboardingRollupStore = (*CachedOnboardingRollupStore)(nil)

func (c *CachedOnboardingRollupStore) Find(code string) (*OnboardingRollup, bool) {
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

func (c *CachedOnboardingRollupStore) Save(item *OnboardingRollup) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedOnboardingRollupStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedOnboardingRollupStore) List() []*OnboardingRollup {
	return c.Inner.List()
}

func NewCachedOnboardingRollupStore(inner OnboardingRollupStore, ttl int, clockValue clock.Clock) OnboardingRollupStore {
	return &CachedOnboardingRollupStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*OnboardingRollup](1024, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// OnboardingRollupQuery selects onboarding rollups. Empty fields match all.
type OnboardingRollupQuery struct {
	Country      string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (o *OnboardingRollupQuery) Matches(item *OnboardingRollup) bool {
	if o.Country != "" && text.Normalize(item.Country) != text.Normalize(o.Country) {
		return false
	}
	if item.BatchSize < o.MinBatchSize {
		return false
	}
	if len(o.Statuses) > 0 && !slices.Contains(o.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (o *OnboardingRollupQuery) Apply(items []*OnboardingRollup) []*OnboardingRollup {
	matched := collections.Filter(items, func(candidate *OnboardingRollup) bool { return o.Matches(candidate) })
	if o.Limit > 0 && len(matched) > o.Limit {
		return collections.Take(matched, o.Limit)
	}
	return matched
}

func FindOnboardingRollups(store OnboardingRollupStore, query *OnboardingRollupQuery) []*OnboardingRollup {
	return query.Apply(store.List())
}

// OnboardingRollupView how screens and exports show a onboarding rollup.
type OnboardingRollupView struct {
	CodeText      string
	Name          string
	BatchSizeText string
	SummaryText   string
	Country       string
	Category      string
	CurrencyText  string
	StatusLabel   string
}

func ToOnboardingRollupView(item *OnboardingRollup) *OnboardingRollupView {
	return &OnboardingRollupView{
		CodeText:      text.Truncate(item.Code, 80),
		Name:          item.Name,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		SummaryText:   item.Summary,
		Country:       item.Country,
		Category:      text.Truncate(item.Category, 40),
		CurrencyText:  item.Currency,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToOnboardingRollupViews(items []*OnboardingRollup) []*OnboardingRollupView {
	views := []*OnboardingRollupView{}
	for _, item := range items {
		views = append(views, ToOnboardingRollupView(item))
	}
	return views
}

func SumOnboardingRollupView(view *OnboardingRollupView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	return float64(parsedBatchSize), nil
}

// ProbeOnboardingRollup runs the default retry policy against a probe that succeeds late.
func ProbeOnboardingRollup() int {
	policy := retry.DefaultPolicy("onboarding-rollup")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergeOnboardingRollupLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func OnboardingRollupBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func OnboardingRollupSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	if span < 900 {
		return 0
	}
	return span / 3600
}
