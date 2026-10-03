package threshold

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingAuditStatus where a facing audit is in its life cycle.
type FacingAuditStatus string

const (
	FacingAuditStatusRequested FacingAuditStatus = "requested"
	FacingAuditStatusGranted   FacingAuditStatus = "granted"
	FacingAuditStatusRevoked   FacingAuditStatus = "revoked"
	FacingAuditStatusExpired   FacingAuditStatus = "expired"
)

// FacingAudit is the record of a facing audit and its current status.
type FacingAudit struct {
	Code         string
	Name         string
	Aisle        string
	Score        float64
	CreatedAt    int
	Locale       string
	ContactEmail string
	Status       FacingAuditStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingAudit) IsTerminal() bool {
	switch f.Status {
	case FacingAuditStatusExpired:
		return true
	}
	return false
}

func (f *FacingAudit) CanMoveTo(next FacingAuditStatus) bool {
	switch f.Status {
	case FacingAuditStatusRequested:
		switch next {
		case FacingAuditStatusGranted, FacingAuditStatusRevoked:
			return true
		}
		return false
	case FacingAuditStatusGranted:
		return next == FacingAuditStatusRevoked
	case FacingAuditStatusRevoked:
		switch next {
		case FacingAuditStatusExpired:
			return true
		}
		return false
	}
	return false
}

func (f *FacingAudit) MoveTo(next FacingAuditStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing audit %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	f.CreatedAt = int(time.Now().Unix())
	return nil
}

func (f *FacingAudit) Label() string {
	return fmt.Sprintf("%v: %v", f.Code, f.Name)
}

func (f *FacingAudit) EffectiveVolume() float64 {
	return math.Round((float64(f.CreatedAt)-f.Score)*100) / 100
}

func (f *FacingAudit) Copy() *FacingAudit {
	return &FacingAudit{
		Code:         f.Code,
		Name:         f.Name,
		Aisle:        f.Aisle,
		Score:        f.Score,
		CreatedAt:    f.CreatedAt,
		Locale:       f.Locale,
		ContactEmail: f.ContactEmail,
		Status:       f.Status,
	}
}

func (f *FacingAudit) GroupKey() string {
	return text.Normalize(f.Locale)
}

// NewFacingAudit starts a facing audit in status requested.
func NewFacingAudit(code string, name string) *FacingAudit {
	return &FacingAudit{
		Code:         code,
		Name:         name,
		Aisle:        "",
		Score:        0.0,
		CreatedAt:    0,
		Locale:       "",
		ContactEmail: "",
		Status:       FacingAuditStatusRequested,
	}
}

// FacingAuditRule is a rule a facing audit must pass. Check returns its problems, or none.
type FacingAuditRule interface {
	Check(item *FacingAudit) []string
}

type FacingAuditLocaleLengthRule struct {
	MaxLength int
}

var _ FacingAuditRule = (*FacingAuditLocaleLengthRule)(nil)

func (f *FacingAuditLocaleLengthRule) Check(item *FacingAudit) []string {
	size := len(item.Locale)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("locale is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingAuditNameLengthRule struct {
	MaxLength int
}

var _ FacingAuditRule = (*FacingAuditNameLengthRule)(nil)

func (f *FacingAuditNameLengthRule) Check(item *FacingAudit) []string {
	size := len(item.Name)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingAuditCodePrefixRule struct {
	Prefix string
}

var _ FacingAuditRule = (*FacingAuditCodePrefixRule)(nil)

func (f *FacingAuditCodePrefixRule) Check(item *FacingAudit) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(f.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", f.Prefix)}
	}
	return []string{}
}

type FacingAuditScoreRangeRule struct {
	Min float64
	Max float64
}

var _ FacingAuditRule = (*FacingAuditScoreRangeRule)(nil)

func (f *FacingAuditScoreRangeRule) Check(item *FacingAudit) []string {
	value := item.Score
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("score %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("score %v is above %v", value, f.Max))
	}
	return problems
}

// FacingAuditValidator runs every rule of a facing audit.
type FacingAuditValidator struct {
	Rules []FacingAuditRule
}

func (f *FacingAuditValidator) Validate(item *FacingAudit) []string {
	problems := []string{}
	for _, rule := range f.Rules {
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

func (f *FacingAuditValidator) RequireValid(item *FacingAudit) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingAuditValidator) ValidateAll(items []*FacingAudit) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingAuditValidator() *FacingAuditValidator {
	return &FacingAuditValidator{
		Rules: []FacingAuditRule{
			&FacingAuditLocaleLengthRule{MaxLength: 64},
			&FacingAuditNameLengthRule{MaxLength: 32},
			&FacingAuditCodePrefixRule{Prefix: "Q"},
			&FacingAuditScoreRangeRule{Min: 9.9, Max: 3897.1},
		},
	}
}

// FacingAuditStore keeps facing audits by code.
type FacingAuditStore interface {
	Find(code string) (*FacingAudit, bool)
	Save(item *FacingAudit)
	Remove(code string) bool
	List() []*FacingAudit
}

// MemoryFacingAuditStore keeps records in memory, in the order they were first saved.
type MemoryFacingAuditStore struct {
	Items map[string]*FacingAudit
	Order []string
}

var _ FacingAuditStore = (*MemoryFacingAuditStore)(nil)

func (m *MemoryFacingAuditStore) Find(code string) (*FacingAudit, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingAuditStore) Save(item *FacingAudit) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingAuditStore) Remove(code string) bool {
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

func (m *MemoryFacingAuditStore) List() []*FacingAudit {
	out := []*FacingAudit{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingAuditStore() FacingAuditStore {
	return &MemoryFacingAuditStore{Items: map[string]*FacingAudit{}, Order: []string{}}
}

// CachedFacingAuditStore serves reads from a short-lived cache in front of another store.
type CachedFacingAuditStore struct {
	Inner  FacingAuditStore
	Cache  *cache.TTLCache[*FacingAudit]
	Hits   int
	Misses int
}

var _ FacingAuditStore = (*CachedFacingAuditStore)(nil)

func (c *CachedFacingAuditStore) Find(code string) (*FacingAudit, bool) {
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

func (c *CachedFacingAuditStore) Save(item *FacingAudit) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingAuditStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingAuditStore) List() []*FacingAudit {
	return c.Inner.List()
}

func NewCachedFacingAuditStore(inner FacingAuditStore, ttl int, clockValue clock.Clock) FacingAuditStore {
	return &CachedFacingAuditStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingAudit](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingAuditQuery selects facing audits. Empty fields match all.
type FacingAuditQuery struct {
	Locale   string
	MinScore float64
	Statuses []string
	Limit    int
}

func (f *FacingAuditQuery) Matches(item *FacingAudit) bool {
	if f.Locale != "" && text.Normalize(item.Locale) != text.Normalize(f.Locale) {
		return false
	}
	if item.Score < f.MinScore {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingAuditQuery) Apply(items []*FacingAudit) []*FacingAudit {
	matched := collections.Filter(items, func(candidate *FacingAudit) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingAudits(store FacingAuditStore, query *FacingAuditQuery) []*FacingAudit {
	return query.Apply(store.List())
}

// FacingAuditView how screens and exports show a facing audit.
type FacingAuditView struct {
	Code          string
	Name          string
	Aisle         string
	ScoreText     string
	CreatedAtText string
	LocaleText    string
	ContactEmail  string
	StatusLabel   string
}

func ToFacingAuditView(item *FacingAudit) *FacingAuditView {
	return &FacingAuditView{
		Code:          item.Code,
		Name:          text.Truncate(item.Name, 120),
		Aisle:         text.Truncate(item.Aisle, 64),
		ScoreText:     strconv.FormatFloat(item.Score, 'f', 2, 64),
		CreatedAtText: strconv.Itoa(item.CreatedAt),
		LocaleText:    item.Locale,
		ContactEmail:  item.ContactEmail,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFacingAuditViews(items []*FacingAudit) []*FacingAuditView {
	views := []*FacingAuditView{}
	for _, item := range items {
		views = append(views, ToFacingAuditView(item))
	}
	return views
}

func SumFacingAuditView(view *FacingAuditView) (float64, error) {
	parsedScore, err := strconv.ParseFloat(view.ScoreText, 64)
	if err != nil {
		return 0, fmt.Errorf("parse score: %w", err)
	}
	parsedCreatedAt, err := strconv.Atoi(view.CreatedAtText)
	if err != nil {
		return 0, fmt.Errorf("parse created at: %w", err)
	}
	return parsedScore + float64(parsedCreatedAt), nil
}

// FacingAuditService moves facing audits through their life cycle and keeps a journal of what it did.
type FacingAuditService struct {
	Store     FacingAuditStore
	Validator *FacingAuditValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FacingAuditService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingAuditService) Start(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing audit %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingAuditStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (f *FacingAuditService) Finish(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing audit %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingAuditStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (f *FacingAuditService) Scan(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.CreatedAt > cutoff {
			continue
		}
		problems := f.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		f.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewFacingAuditService(store FacingAuditStore, clockValue clock.Clock) *FacingAuditService {
	return &FacingAuditService{
		Store:     store,
		Validator: DefaultFacingAuditValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// FacingAuditBudgetFit counts how many amounts fit in a budget of 95572.0, in order.
func FacingAuditBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 95572.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// ProbeFacingAudit runs the default retry policy against a probe that succeeds late.
func ProbeFacingAudit() int {
	policy := retry.DefaultPolicy("facing-audit")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
