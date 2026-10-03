package summary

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
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PlanogramExceptionStatus where a planogram exception is in its life cycle.
type PlanogramExceptionStatus string

const (
	PlanogramExceptionStatusRequested PlanogramExceptionStatus = "requested"
	PlanogramExceptionStatusGranted   PlanogramExceptionStatus = "granted"
	PlanogramExceptionStatusRevoked   PlanogramExceptionStatus = "revoked"
	PlanogramExceptionStatusExpired   PlanogramExceptionStatus = "expired"
)

// PlanogramException is one planogram exception, with what the planners need to act on it.
type PlanogramException struct {
	Code        string
	Title       string
	Archived    bool
	Retries     int
	Country     string
	ShelfCode   string
	Ratio       float64
	Description string
	EndsAt      int
	Status      PlanogramExceptionStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PlanogramException) IsTerminal() bool {
	switch p.Status {
	case PlanogramExceptionStatusExpired:
		return true
	}
	return false
}

func (p *PlanogramException) CanMoveTo(next PlanogramExceptionStatus) bool {
	switch p.Status {
	case PlanogramExceptionStatusRequested:
		return next == PlanogramExceptionStatusGranted
	case PlanogramExceptionStatusGranted:
		switch next {
		case PlanogramExceptionStatusRevoked, PlanogramExceptionStatusExpired:
			return true
		}
		return false
	case PlanogramExceptionStatusRevoked:
		return next == PlanogramExceptionStatusExpired
	}
	return false
}

func (p *PlanogramException) MoveTo(next PlanogramExceptionStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("planogram exception %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	p.EndsAt = int(time.Now().Unix())
	return nil
}

func (p *PlanogramException) Label() string {
	return fmt.Sprintf("%v %v", "planogram exception", p.Code)
}

func (p *PlanogramException) AdjustedVolume() float64 {
	return math.Round(float64(p.Retries)*p.Ratio*100) / 100
}

func (p *PlanogramException) Copy() *PlanogramException {
	return &PlanogramException{
		Code:        p.Code,
		Title:       p.Title,
		Archived:    p.Archived,
		Retries:     p.Retries,
		Country:     p.Country,
		ShelfCode:   p.ShelfCode,
		Ratio:       p.Ratio,
		Description: p.Description,
		EndsAt:      p.EndsAt,
		Status:      p.Status,
	}
}

func (p *PlanogramException) GroupKey() string {
	return text.Normalize(p.Country)
}

// NewPlanogramException starts a planogram exception in status requested.
func NewPlanogramException(code string, title string) *PlanogramException {
	return &PlanogramException{
		Code:        code,
		Title:       title,
		Archived:    false,
		Retries:     0,
		Country:     "",
		ShelfCode:   "",
		Ratio:       0.0,
		Description: "",
		EndsAt:      0,
		Status:      PlanogramExceptionStatusRequested,
	}
}

// PlanogramExceptionRule is a rule a planogram exception must pass. Check returns its problems, or none.
type PlanogramExceptionRule interface {
	Check(item *PlanogramException) []string
}

type PlanogramExceptionRatioRangeRule struct {
	Min float64
	Max float64
}

var _ PlanogramExceptionRule = (*PlanogramExceptionRatioRangeRule)(nil)

func (p *PlanogramExceptionRatioRangeRule) Check(item *PlanogramException) []string {
	value := item.Ratio
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("ratio %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramExceptionRetriesRangeRule struct {
	Min int
	Max int
}

var _ PlanogramExceptionRule = (*PlanogramExceptionRetriesRangeRule)(nil)

func (p *PlanogramExceptionRetriesRangeRule) Check(item *PlanogramException) []string {
	value := item.Retries
	if value < p.Min || value > p.Max {
		return []string{fmt.Sprintf("retries %v is outside %v to %v", value, p.Min, p.Max)}
	}
	return []string{}
}

type PlanogramExceptionRequiredCountryRule struct {
	Message string
}

var _ PlanogramExceptionRule = (*PlanogramExceptionRequiredCountryRule)(nil)

func (p *PlanogramExceptionRequiredCountryRule) Check(item *PlanogramException) []string {
	if strings.TrimSpace(item.Country) == "" {
		return []string{p.Message}
	}
	return []string{}
}

type PlanogramExceptionCountryLengthRule struct {
	MaxLength int
}

var _ PlanogramExceptionRule = (*PlanogramExceptionCountryLengthRule)(nil)

func (p *PlanogramExceptionCountryLengthRule) Check(item *PlanogramException) []string {
	size := len(item.Country)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("country is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PlanogramExceptionAllowedShelfCodeRule struct {
	Allowed []string
}

var _ PlanogramExceptionRule = (*PlanogramExceptionAllowedShelfCodeRule)(nil)

func (p *PlanogramExceptionAllowedShelfCodeRule) Check(item *PlanogramException) []string {
	if len(p.Allowed) == 0 {
		return []string{}
	}
	if !slices.Contains(p.Allowed, text.Normalize(item.ShelfCode)) {
		return []string{fmt.Sprintf("shelf code %v is not allowed", item.ShelfCode)}
	}
	return []string{}
}

type PlanogramExceptionRequiredShelfCodeRule struct {
	Message string
}

var _ PlanogramExceptionRule = (*PlanogramExceptionRequiredShelfCodeRule)(nil)

func (p *PlanogramExceptionRequiredShelfCodeRule) Check(item *PlanogramException) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{p.Message}
	}
	return []string{}
}

// PlanogramExceptionValidator runs every rule of a planogram exception.
type PlanogramExceptionValidator struct {
	Rules []PlanogramExceptionRule
}

func (p *PlanogramExceptionValidator) Validate(item *PlanogramException) []string {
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

func (p *PlanogramExceptionValidator) RequireValid(item *PlanogramException) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PlanogramExceptionValidator) ValidateAll(items []*PlanogramException) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPlanogramExceptionValidator() *PlanogramExceptionValidator {
	return &PlanogramExceptionValidator{
		Rules: []PlanogramExceptionRule{
			&PlanogramExceptionRatioRangeRule{Min: 6.9, Max: 2731.2},
			&PlanogramExceptionRetriesRangeRule{Min: 16, Max: 255},
			&PlanogramExceptionRequiredCountryRule{Message: "planogram exception needs this field"},
			&PlanogramExceptionCountryLengthRule{MaxLength: 32},
			&PlanogramExceptionAllowedShelfCodeRule{Allowed: []string{"fallback"}},
			&PlanogramExceptionRequiredShelfCodeRule{Message: "planogram exception needs this field"},
		},
	}
}

// PlanogramExceptionStore keeps planogram exceptions by code.
type PlanogramExceptionStore interface {
	Find(code string) (*PlanogramException, bool)
	Save(item *PlanogramException)
	Remove(code string) bool
	List() []*PlanogramException
}

// MemoryPlanogramExceptionStore keeps records in memory, in the order they were first saved.
type MemoryPlanogramExceptionStore struct {
	Items map[string]*PlanogramException
	Order []string
}

var _ PlanogramExceptionStore = (*MemoryPlanogramExceptionStore)(nil)

func (m *MemoryPlanogramExceptionStore) Find(code string) (*PlanogramException, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryPlanogramExceptionStore) Save(item *PlanogramException) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryPlanogramExceptionStore) Remove(code string) bool {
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

func (m *MemoryPlanogramExceptionStore) List() []*PlanogramException {
	out := []*PlanogramException{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryPlanogramExceptionStore() PlanogramExceptionStore {
	return &MemoryPlanogramExceptionStore{Items: map[string]*PlanogramException{}, Order: []string{}}
}

// CachedPlanogramExceptionStore serves reads from a short-lived cache in front of another store.
type CachedPlanogramExceptionStore struct {
	Inner  PlanogramExceptionStore
	Cache  *cache.TTLCache[*PlanogramException]
	Hits   int
	Misses int
}

var _ PlanogramExceptionStore = (*CachedPlanogramExceptionStore)(nil)

func (c *CachedPlanogramExceptionStore) Find(code string) (*PlanogramException, bool) {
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

func (c *CachedPlanogramExceptionStore) Save(item *PlanogramException) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedPlanogramExceptionStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedPlanogramExceptionStore) List() []*PlanogramException {
	return c.Inner.List()
}

func NewCachedPlanogramExceptionStore(inner PlanogramExceptionStore, ttl int, clockValue clock.Clock) PlanogramExceptionStore {
	return &CachedPlanogramExceptionStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*PlanogramException](128, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// PlanogramExceptionQuery selects planogram exceptions. Empty fields match all.
type PlanogramExceptionQuery struct {
	Country   string
	MinEndsAt int
	Statuses  []string
	Limit     int
}

func (p *PlanogramExceptionQuery) Matches(item *PlanogramException) bool {
	if p.Country != "" && text.Normalize(item.Country) != text.Normalize(p.Country) {
		return false
	}
	if item.EndsAt < p.MinEndsAt {
		return false
	}
	if len(p.Statuses) > 0 && !slices.Contains(p.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (p *PlanogramExceptionQuery) Apply(items []*PlanogramException) []*PlanogramException {
	matched := collections.Filter(items, func(candidate *PlanogramException) bool { return p.Matches(candidate) })
	if p.Limit > 0 && len(matched) > p.Limit {
		return collections.Take(matched, p.Limit)
	}
	return matched
}

func FindPlanogramExceptions(store PlanogramExceptionStore, query *PlanogramExceptionQuery) []*PlanogramException {
	return query.Apply(store.List())
}

// PlanogramExceptionModifier is one step of the planogram exception calculation.
type PlanogramExceptionModifier interface {
	Describe() string
	Adjust(item *PlanogramException, value float64) float64
}

type RoundingPlanogramExceptionAdjuster struct {
	Step float64
}

var _ PlanogramExceptionModifier = (*RoundingPlanogramExceptionAdjuster)(nil)

func (r *RoundingPlanogramExceptionAdjuster) Describe() string {
	return fmt.Sprintf("round to %v", r.Step)
}

func (r *RoundingPlanogramExceptionAdjuster) Adjust(item *PlanogramException, value float64) float64 {
	return numbers.RoundTo(value, r.Step)
}

type CapPlanogramExceptionAdjuster struct {
	Cap float64
}

var _ PlanogramExceptionModifier = (*CapPlanogramExceptionAdjuster)(nil)

func (c *CapPlanogramExceptionAdjuster) Describe() string {
	return fmt.Sprintf("cap at %v", c.Cap)
}

func (c *CapPlanogramExceptionAdjuster) Adjust(item *PlanogramException, value float64) float64 {
	return min(value, c.Cap)
}

type FlaggedPlanogramExceptionAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ PlanogramExceptionModifier = (*FlaggedPlanogramExceptionAdjuster)(nil)

func (f *FlaggedPlanogramExceptionAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedPlanogramExceptionAdjuster) Adjust(item *PlanogramException, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

// PlanogramExceptionEngine runs the planogram exception steps in order and keeps a trace of each.
type PlanogramExceptionEngine struct {
	Steps   []PlanogramExceptionModifier
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (p *PlanogramExceptionEngine) Run(item *PlanogramException) float64 {
	current := item.AdjustedVolume()
	p.Trace = []string{}
	for index := range len(p.Steps) {
		step := p.Steps[index]
		before := current
		current = step.Adjust(item, current)
		if before != current {
			p.Trace = append(p.Trace, fmt.Sprintf("%v. %v changed %v to %v", index+1, step.Describe(), before, current))
		}
	}
	if current < p.Floor {
		return p.Floor
	}
	if current > p.Ceiling {
		return p.Ceiling
	}
	return current
}

func (p *PlanogramExceptionEngine) Explain() string {
	return strings.Join(p.Trace, "\n")
}

func (p *PlanogramExceptionEngine) EvaluateAll(items []*PlanogramException) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = p.Run(item)
	}
	return results
}

func DefaultPlanogramExceptionEngine(flagsValue *flags.Registry) *PlanogramExceptionEngine {
	return &PlanogramExceptionEngine{
		Steps: []PlanogramExceptionModifier{
			&RoundingPlanogramExceptionAdjuster{Step: 1.0},
			&CapPlanogramExceptionAdjuster{Cap: 48083.0},
			&FlaggedPlanogramExceptionAdjuster{
				Flags:   flagsValue,
				Flag:    "planogram-exception-manual",
				Percent: 6.9,
			},
		},
		Trace:   []string{},
		Floor:   0.3,
		Ceiling: 70621.1,
	}
}

// PlanogramExceptionView how screens and exports show a planogram exception.
type PlanogramExceptionView struct {
	Code          string
	TitleText     string
	ArchivedText  string
	RetriesText   string
	CountryText   string
	ShelfCodeText string
	Ratio         string
	Description   string
	EndsAt        string
	StatusLabel   string
}

func ToPlanogramExceptionView(item *PlanogramException) *PlanogramExceptionView {
	return &PlanogramExceptionView{
		Code:          item.Code,
		TitleText:     text.Truncate(item.Title, 120),
		ArchivedText:  fmt.Sprintf("%v", item.Archived),
		RetriesText:   strconv.Itoa(item.Retries),
		CountryText:   item.Country,
		ShelfCodeText: item.ShelfCode,
		Ratio:         strconv.FormatFloat(item.Ratio, 'f', 2, 64),
		Description:   item.Description,
		EndsAt:        strconv.Itoa(item.EndsAt),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToPlanogramExceptionViews(items []*PlanogramException) []*PlanogramExceptionView {
	views := []*PlanogramExceptionView{}
	for _, item := range items {
		views = append(views, ToPlanogramExceptionView(item))
	}
	return views
}

func SumPlanogramExceptionView(view *PlanogramExceptionView) (float64, error) {
	parsedRetries, err := strconv.Atoi(view.RetriesText)
	if err != nil {
		return 0, fmt.Errorf("parse retries: %w", err)
	}
	parsedRatio, err := strconv.ParseFloat(view.Ratio, 64)
	if err != nil {
		return 0, fmt.Errorf("parse ratio: %w", err)
	}
	parsedEndsAt, err := strconv.Atoi(view.EndsAt)
	if err != nil {
		return 0, fmt.Errorf("parse ends at: %w", err)
	}
	return float64(parsedRetries) + parsedRatio + float64(parsedEndsAt), nil
}

// PlanogramExceptionManager moves planogram exceptions through their life cycle and keeps a journal of what
// it did.
type PlanogramExceptionManager struct {
	Store     PlanogramExceptionStore
	Validator *PlanogramExceptionValidator
	Clock     clock.Clock
	Journal   []string
	Engine    *PlanogramExceptionEngine
}

func (p *PlanogramExceptionManager) note(message string) {
	p.Journal = append(p.Journal, fmt.Sprintf("%v %v", p.Clock.Now(), message))
}

func (p *PlanogramExceptionManager) Submit(code string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram exception %v not found", code)
	}
	if err := p.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(PlanogramExceptionStatusGranted); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is granted", code))
	return nil
}

func (p *PlanogramExceptionManager) Retire(code string, reason string) error {
	item, ok := p.Store.Find(code)
	if !ok {
		return fmt.Errorf("planogram exception %v not found", code)
	}
	if item.IsTerminal() {
		p.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(PlanogramExceptionStatusExpired); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	p.Store.Save(item)
	p.note(fmt.Sprintf("%v is expired: %v", code, reason))
	return nil
}

func (p *PlanogramExceptionManager) Score(code string) (float64, error) {
	item, ok := p.Store.Find(code)
	if !ok {
		return 0, fmt.Errorf("planogram exception %v not found", code)
	}
	result := p.Engine.Run(item)
	p.note(fmt.Sprintf("%v evaluated at %v", code, result))
	return result, nil
}

func (p *PlanogramExceptionManager) Sweep(cutoff int) int {
	changed := 0
	for _, item := range p.Store.List() {
		if item.IsTerminal() {
			continue
		}
		if item.EndsAt > cutoff {
			continue
		}
		problems := p.Validator.Validate(item)
		if len(problems) == 0 {
			continue
		}
		p.note(fmt.Sprintf("%v needs attention: %v", item.Code, strings.Join(problems, ", ")))
		changed += 1
	}
	return changed
}

func NewPlanogramExceptionManager(store PlanogramExceptionStore, clockValue clock.Clock, flagsValue *flags.Registry) *PlanogramExceptionManager {
	return &PlanogramExceptionManager{
		Store:     store,
		Validator: DefaultPlanogramExceptionValidator(),
		Clock:     clockValue,
		Journal:   []string{},
		Engine:    DefaultPlanogramExceptionEngine(flagsValue),
	}
}

// ClassifyPlanogramException names the band a planogram exception score falls in.
func ClassifyPlanogramException(score float64) string {
	if score < 21.8 {
		return "elevated"
	}
	if score < 46.1 {
		return "minimal"
	}
	if score < 67.1 {
		return "high"
	}
	return "watch"
}

func PlanogramExceptionBucket(value float64) string {
	lower := numbers.RoundTo(value-12.5, 25.0)
	return fmt.Sprintf("%v-%v", lower, lower+25.0)
}

func PlanogramExceptionWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 9)) * 0.24
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}
