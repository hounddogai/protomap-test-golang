package tieredpreferenceestimate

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PreferenceScheduleStatus where a preference schedule is in its life cycle.
type PreferenceScheduleStatus string

const (
	PreferenceScheduleStatusNew     PreferenceScheduleStatus = "new"
	PreferenceScheduleStatusQueued  PreferenceScheduleStatus = "queued"
	PreferenceScheduleStatusRunning PreferenceScheduleStatus = "running"
	PreferenceScheduleStatusDone    PreferenceScheduleStatus = "done"
	PreferenceScheduleStatusFailed  PreferenceScheduleStatus = "failed"
)

// PreferenceSchedule is a preference schedule as the preference team keeps it.
type PreferenceSchedule struct {
	Code        string
	Title       string
	Phone       string
	ExternalRef string
	Rate        float64
	Cost        float64
	Region      string
	SKU         string
	Status      PreferenceScheduleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PreferenceSchedule) IsTerminal() bool {
	switch p.Status {
	case PreferenceScheduleStatusFailed:
		return true
	}
	return false
}

func (p *PreferenceSchedule) CanMoveTo(next PreferenceScheduleStatus) bool {
	switch p.Status {
	case PreferenceScheduleStatusNew:
		switch next {
		case PreferenceScheduleStatusQueued, PreferenceScheduleStatusRunning:
			return true
		}
		return false
	case PreferenceScheduleStatusQueued:
		switch next {
		case PreferenceScheduleStatusDone, PreferenceScheduleStatusFailed:
			return true
		}
		return false
	case PreferenceScheduleStatusRunning:
		return next == PreferenceScheduleStatusFailed
	case PreferenceScheduleStatusDone:
		switch next {
		case PreferenceScheduleStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PreferenceSchedule) MoveTo(next PreferenceScheduleStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("preference schedule %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PreferenceSchedule) Label() string {
	return fmt.Sprintf("%v [%v]", p.Code, p.Title)
}

func (p *PreferenceSchedule) NetVolume() float64 {
	return math.Round(p.Cost*p.Rate*100) / 100
}

func (p *PreferenceSchedule) Copy() *PreferenceSchedule {
	return &PreferenceSchedule{
		Code:        p.Code,
		Title:       p.Title,
		Phone:       p.Phone,
		ExternalRef: p.ExternalRef,
		Rate:        p.Rate,
		Cost:        p.Cost,
		Region:      p.Region,
		SKU:         p.SKU,
		Status:      p.Status,
	}
}

func (p *PreferenceSchedule) GroupKey() string {
	return text.Normalize(p.Region)
}

// NewPreferenceSchedule starts a preference schedule in status new.
func NewPreferenceSchedule(code string, title string) *PreferenceSchedule {
	return &PreferenceSchedule{
		Code:        code,
		Title:       title,
		Phone:       "",
		ExternalRef: "",
		Rate:        0.0,
		Cost:        0.0,
		Region:      "",
		SKU:         "",
		Status:      PreferenceScheduleStatusNew,
	}
}

// PreferenceScheduleRule is a rule a preference schedule must pass. Check returns its problems, or none.
type PreferenceScheduleRule interface {
	Check(item *PreferenceSchedule) []string
}

type PreferenceScheduleCodeLengthRule struct {
	MaxLength int
}

var _ PreferenceScheduleRule = (*PreferenceScheduleCodeLengthRule)(nil)

func (p *PreferenceScheduleCodeLengthRule) Check(item *PreferenceSchedule) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceScheduleExternalRefLengthRule struct {
	MaxLength int
}

var _ PreferenceScheduleRule = (*PreferenceScheduleExternalRefLengthRule)(nil)

func (p *PreferenceScheduleExternalRefLengthRule) Check(item *PreferenceSchedule) []string {
	size := len(item.ExternalRef)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("external ref is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PreferenceScheduleRequiredExternalRefRule struct {
	Message string
}

var _ PreferenceScheduleRule = (*PreferenceScheduleRequiredExternalRefRule)(nil)

func (p *PreferenceScheduleRequiredExternalRefRule) Check(item *PreferenceSchedule) []string {
	if strings.TrimSpace(item.ExternalRef) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PreferenceSchedulePhoneLengthRule struct {
	MaxLength int
}

var _ PreferenceScheduleRule = (*PreferenceSchedulePhoneLengthRule)(nil)

func (p *PreferenceSchedulePhoneLengthRule) Check(item *PreferenceSchedule) []string {
	size := len(item.Phone)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("phone is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PreferenceScheduleValidator runs every rule of a preference schedule.
type PreferenceScheduleValidator struct {
	Rules []PreferenceScheduleRule
}

func (p *PreferenceScheduleValidator) Validate(item *PreferenceSchedule) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PreferenceScheduleValidator) RequireValid(item *PreferenceSchedule) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PreferenceScheduleValidator) ValidateAll(items []*PreferenceSchedule) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPreferenceScheduleValidator() *PreferenceScheduleValidator {
	return &PreferenceScheduleValidator{
		Rules: []PreferenceScheduleRule{
			&PreferenceScheduleCodeLengthRule{MaxLength: 255},
			&PreferenceScheduleExternalRefLengthRule{MaxLength: 255},
			&PreferenceScheduleRequiredExternalRefRule{Message: "preference schedule needs a value"},
			&PreferenceSchedulePhoneLengthRule{MaxLength: 64},
		},
	}
}

// PreferenceScheduleStore keeps preference schedules by code.
type PreferenceScheduleStore interface {
	Find(code string) (*PreferenceSchedule, bool)
	Save(item *PreferenceSchedule)
	Remove(code string) bool
	List() []*PreferenceSchedule
}

// MemoryPreferenceScheduleStore keeps records in memory, in the order they were first saved.
type MemoryPreferenceScheduleStore struct {
	Items map[string]*PreferenceSchedule
	Order []string
}

var _ PreferenceScheduleStore = (*MemoryPreferenceScheduleStore)(nil)

func (m *MemoryPreferenceScheduleStore) Find(code string) (*PreferenceSchedule, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPreferenceScheduleStore) Save(item *PreferenceSchedule) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPreferenceScheduleStore) Remove(code string) bool {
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

func (m *MemoryPreferenceScheduleStore) List() []*PreferenceSchedule {
	out := []*PreferenceSchedule{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPreferenceScheduleStore() PreferenceScheduleStore {
	return &MemoryPreferenceScheduleStore{Items: map[string]*PreferenceSchedule{}, Order: []string{}}
}

// CachedPreferenceScheduleStore serves reads from a short-lived cache in front of another store.
type CachedPreferenceScheduleStore struct {
	Inner  PreferenceScheduleStore
	Cache  *cache.TTLCache[*PreferenceSchedule]
	Hits   int
	Misses int
}

var _ PreferenceScheduleStore = (*CachedPreferenceScheduleStore)(nil)

func (c *CachedPreferenceScheduleStore) Find(code string) (*PreferenceSchedule, bool) {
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

func (c *CachedPreferenceScheduleStore) Save(item *PreferenceSchedule) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPreferenceScheduleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPreferenceScheduleStore) List() []*PreferenceSchedule {
	return c.Inner.List()
}

func NewCachedPreferenceScheduleStore(inner PreferenceScheduleStore, ttl int, clockValue clock.Clock) PreferenceScheduleStore {
	return &CachedPreferenceScheduleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PreferenceSchedule](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PreferenceScheduleQuery selects preference schedules. Empty fields match all.
type PreferenceScheduleQuery struct {
	Region   string
	MinCost  float64
	Statuses []string
	Limit    int
}

func (p *PreferenceScheduleQuery) Matches(item *PreferenceSchedule) bool {
	if p.Region != "" && text.Normalize(item.Region) != text.Normalize(p.Region) {
		return false
	}
	if item.Cost < p.MinCost {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PreferenceScheduleQuery) Apply(items []*PreferenceSchedule) []*PreferenceSchedule {
	matched := collections.Filter(items, func(candidate *PreferenceSchedule) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPreferenceSchedules(store PreferenceScheduleStore, query *PreferenceScheduleQuery) []*PreferenceSchedule {
	return query.Apply(store.List())
}

// PreferenceScheduleView how screens and exports show a preference schedule.
type PreferenceScheduleView struct {
	CodeText        string
	Title           string
	Phone           string
	ExternalRefText string
	RateText        string
	Cost            string
	Region          string
	SKU             string
	StatusLabel     string
}

func ToPreferenceScheduleView(item *PreferenceSchedule) *PreferenceScheduleView {
	return &PreferenceScheduleView{
		CodeText:        item.Code,
		Title:           item.Title,
		Phone:           item.Phone,
		ExternalRefText: item.ExternalRef,
		RateText:        strconv.FormatFloat(item.Rate, 'f', 2, 64),
		Cost:            strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Region:          text.Truncate(item.Region, 40),
		SKU:             item.SKU,
		StatusLabel:     strings.ToUpper(string(item.Status)),
	}
}

func ToPreferenceScheduleViews(items []*PreferenceSchedule) []*PreferenceScheduleView {
	views := []*PreferenceScheduleView{}
	for _, item := range items {
		views = append(views, ToPreferenceScheduleView(item))
	}
	return views
}

func SumPreferenceScheduleView(view *PreferenceScheduleView) (float64, error) {
	parsedRate, err := strconv.ParseFloat(view.RateText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rate: %w", err)
	}
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	return parsedRate + parsedCost, nil
}

func MergePreferenceScheduleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

func PreferenceScheduleBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

// ClassifyPreferenceSchedule names the band a preference schedule score falls in.
func ClassifyPreferenceSchedule(score float64) string {
	if score < 16.8 {
		return "elevated"
	}
	if score < 51.1 {
		return "medium"
	}
	if score < 64.6 {
		return "low"
	}
	if score < 73.2 {
		return "critical"
	}
	return "high"
}
