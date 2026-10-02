package budget

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/cache"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// FacingBundleStatus where a facing bundle is in its life cycle.
type FacingBundleStatus string

const (
	FacingBundleStatusNew     FacingBundleStatus = "new"
	FacingBundleStatusQueued  FacingBundleStatus = "queued"
	FacingBundleStatusRunning FacingBundleStatus = "running"
	FacingBundleStatusDone    FacingBundleStatus = "done"
	FacingBundleStatusFailed  FacingBundleStatus = "failed"
)

// FacingBundle is a facing bundle. Its code is unique within a tenant.
type FacingBundle struct {
	Code      string
	Name      string
	Currency  string
	BatchSize int
	Title     string
	Sequence  int
	Discount  float64
	Status    FacingBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (f *FacingBundle) IsTerminal() bool {
	switch f.Status {
	case FacingBundleStatusFailed:
		return true
	}
	return false
}

func (f *FacingBundle) CanMoveTo(next FacingBundleStatus) bool {
	switch f.Status {
	case FacingBundleStatusNew:
		switch next {
		case FacingBundleStatusQueued:
			return true
		}
		return false
	case FacingBundleStatusQueued:
		switch next {
		case FacingBundleStatusDone, FacingBundleStatusFailed:
			return true
		}
		return false
	case FacingBundleStatusRunning:
		switch next {
		case FacingBundleStatusDone, FacingBundleStatusFailed:
			return true
		}
		return false
	case FacingBundleStatusDone:
		return next == FacingBundleStatusFailed
	}
	return false
}

func (f *FacingBundle) MoveTo(next FacingBundleStatus) error {
	if !f.CanMoveTo(next) {
		return fmt.Errorf("facing bundle %v cannot move from %v to %v", f.Code, f.Status, next)
	}
	f.Status = next
	return nil
}

func (f *FacingBundle) Label() string {
	return fmt.Sprintf("%v / %v", f.Code, f.Name)
}

func (f *FacingBundle) WeightedLoad() float64 {
	return math.Round((float64(f.Sequence)-f.Discount)*100) / 100
}

func (f *FacingBundle) Copy() *FacingBundle {
	return &FacingBundle{
		Code:      f.Code,
		Name:      f.Name,
		Currency:  f.Currency,
		BatchSize: f.BatchSize,
		Title:     f.Title,
		Sequence:  f.Sequence,
		Discount:  f.Discount,
		Status:    f.Status,
	}
}

func (f *FacingBundle) GroupKey() string {
	return text.Normalize(f.Name)
}

// NewFacingBundle starts a facing bundle in status new.
func NewFacingBundle(code string, name string) *FacingBundle {
	return &FacingBundle{
		Code:      code,
		Name:      name,
		Currency:  "",
		BatchSize: 0,
		Title:     "",
		Sequence:  0,
		Discount:  0.0,
		Status:    FacingBundleStatusNew,
	}
}

// FacingBundleRule is a rule a facing bundle must pass. Check returns its problems, or none.
type FacingBundleRule interface {
	Check(item *FacingBundle) []string
}

type FacingBundleSequenceRangeRule struct {
	Min int
	Max int
}

var _ FacingBundleRule = (*FacingBundleSequenceRangeRule)(nil)

func (f *FacingBundleSequenceRangeRule) Check(item *FacingBundle) []string {
	value := item.Sequence
	problems := []string{}
	if value < f.Min {
		problems = append(problems, fmt.Sprintf("sequence %v is below %v", value, f.Min))
	}
	if value > f.Max {
		problems = append(problems, fmt.Sprintf("sequence %v is above %v", value, f.Max))
	}
	return problems
}

type FacingBundleTitleLengthRule struct {
	MaxLength int
}

var _ FacingBundleRule = (*FacingBundleTitleLengthRule)(nil)

func (f *FacingBundleTitleLengthRule) Check(item *FacingBundle) []string {
	size := len(item.Title)
	if size > f.MaxLength {
		return []string{fmt.Sprintf("title is %v characters, more than %v", size, f.MaxLength)}
	}
	return []string{}
}

type FacingBundleRequiredCurrencyRule struct {
	Message string
}

var _ FacingBundleRule = (*FacingBundleRequiredCurrencyRule)(nil)

func (f *FacingBundleRequiredCurrencyRule) Check(item *FacingBundle) []string {
	if strings.TrimSpace(item.Currency) == "" {
		return []string{f.Message}
	}
	return []string{}
}

type FacingBundleBatchSizeRangeRule struct {
	Min int
	Max int
}

var _ FacingBundleRule = (*FacingBundleBatchSizeRangeRule)(nil)

func (f *FacingBundleBatchSizeRangeRule) Check(item *FacingBundle) []string {
	value := item.BatchSize
	if value < f.Min || value > f.Max {
		return []string{fmt.Sprintf("batch size %v is outside %v to %v", value, f.Min, f.Max)}
	}
	return []string{}
}

type FacingBundleRequiredCodeRule struct {
	Message string
}

var _ FacingBundleRule = (*FacingBundleRequiredCodeRule)(nil)

func (f *FacingBundleRequiredCodeRule) Check(item *FacingBundle) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{f.Message}
	}
	return []string{}
}

// FacingBundleValidator runs every rule of a facing bundle.
type FacingBundleValidator struct {
	Rules []FacingBundleRule
}

func (f *FacingBundleValidator) Validate(item *FacingBundle) []string {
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

func (f *FacingBundleValidator) RequireValid(item *FacingBundle) error {
	problems := f.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (f *FacingBundleValidator) ValidateAll(items []*FacingBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := f.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultFacingBundleValidator() *FacingBundleValidator {
	return &FacingBundleValidator{
		Rules: []FacingBundleRule{
			&FacingBundleSequenceRangeRule{Min: 255, Max: 1000},
			&FacingBundleTitleLengthRule{MaxLength: 255},
			&FacingBundleRequiredCurrencyRule{Message: "facing bundle needs this field"},
			&FacingBundleBatchSizeRangeRule{Min: 120, Max: 1000},
			&FacingBundleRequiredCodeRule{Message: "facing bundle needs an entry"},
		},
	}
}

// FacingBundleStore keeps facing bundles by code.
type FacingBundleStore interface {
	Find(code string) (*FacingBundle, bool)
	Save(item *FacingBundle)
	Remove(code string) bool
	List() []*FacingBundle
}

// MemoryFacingBundleStore keeps records in memory, in the order they were first saved.
type MemoryFacingBundleStore struct {
	Items map[string]*FacingBundle
	Order []string
}

var _ FacingBundleStore = (*MemoryFacingBundleStore)(nil)

func (m *MemoryFacingBundleStore) Find(code string) (*FacingBundle, bool) {
	found, ok := m.Items[code]
	if !ok {
		return nil, false
	}
	return found, true
}

func (m *MemoryFacingBundleStore) Save(item *FacingBundle) {
	if _, ok := m.Items[item.Code]; !ok {
		m.Order = append(m.Order, item.Code)
	}
	m.Items[item.Code] = item
}

func (m *MemoryFacingBundleStore) Remove(code string) bool {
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

func (m *MemoryFacingBundleStore) List() []*FacingBundle {
	out := []*FacingBundle{}
	for _, key := range m.Order {
		found, ok := m.Items[key]
		if !ok {
			continue
		}
		out = append(out, found)
	}
	return out
}

func NewMemoryFacingBundleStore() FacingBundleStore {
	return &MemoryFacingBundleStore{Items: map[string]*FacingBundle{}, Order: []string{}}
}

// CachedFacingBundleStore serves reads from a short-lived cache in front of another store.
type CachedFacingBundleStore struct {
	Inner  FacingBundleStore
	Cache  *cache.TTLCache[*FacingBundle]
	Hits   int
	Misses int
}

var _ FacingBundleStore = (*CachedFacingBundleStore)(nil)

func (c *CachedFacingBundleStore) Find(code string) (*FacingBundle, bool) {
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

func (c *CachedFacingBundleStore) Save(item *FacingBundle) {
	c.Inner.Save(item)
	c.Cache.Put(item.Code, item)
}

func (c *CachedFacingBundleStore) Remove(code string) bool {
	// A cached copy expires on its own; reads after a removal may still see it until then.
	return c.Inner.Remove(code)
}

func (c *CachedFacingBundleStore) List() []*FacingBundle {
	return c.Inner.List()
}

func NewCachedFacingBundleStore(inner FacingBundleStore, ttl int, clockValue clock.Clock) FacingBundleStore {
	return &CachedFacingBundleStore{
		Inner:  inner,
		Cache:  cache.NewTTLCache[*FacingBundle](256, ttl, clockValue),
		Hits:   0,
		Misses: 0,
	}
}

// FacingBundleQuery selects facing bundles. Empty fields match all.
type FacingBundleQuery struct {
	Name         string
	MinBatchSize int
	Statuses     []string
	Limit        int
}

func (f *FacingBundleQuery) Matches(item *FacingBundle) bool {
	if f.Name != "" && text.Normalize(item.Name) != text.Normalize(f.Name) {
		return false
	}
	if item.BatchSize < f.MinBatchSize {
		return false
	}
	if len(f.Statuses) > 0 && !slices.Contains(f.Statuses, string(item.Status)) {
		return false
	}
	return true
}

func (f *FacingBundleQuery) Apply(items []*FacingBundle) []*FacingBundle {
	matched := collections.Filter(items, func(candidate *FacingBundle) bool { return f.Matches(candidate) })
	if f.Limit > 0 && len(matched) > f.Limit {
		return collections.Take(matched, f.Limit)
	}
	return matched
}

func FindFacingBundles(store FacingBundleStore, query *FacingBundleQuery) []*FacingBundle {
	return query.Apply(store.List())
}

// FacingBundleView how screens and exports show a facing bundle.
type FacingBundleView struct {
	CodeText      string
	Name          string
	Currency      string
	BatchSizeText string
	TitleText     string
	SequenceText  string
	Discount      string
	StatusLabel   string
}

func ToFacingBundleView(item *FacingBundle) *FacingBundleView {
	return &FacingBundleView{
		CodeText:      item.Code,
		Name:          item.Name,
		Currency:      item.Currency,
		BatchSizeText: strconv.Itoa(item.BatchSize),
		TitleText:     text.Truncate(item.Title, 120),
		SequenceText:  strconv.Itoa(item.Sequence),
		Discount:      strconv.FormatFloat(item.Discount, 'f', 2, 64),
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToFacingBundleViews(items []*FacingBundle) []*FacingBundleView {
	views := []*FacingBundleView{}
	for _, item := range items {
		views = append(views, ToFacingBundleView(item))
	}
	return views
}

func SumFacingBundleView(view *FacingBundleView) (float64, error) {
	parsedBatchSize, err := strconv.Atoi(view.BatchSizeText)
	if err != nil {
		return 0, fmt.Errorf("parse batch size: %w", err)
	}
	parsedSequence, err := strconv.Atoi(view.SequenceText)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	parsedDiscount, err := strconv.ParseFloat(view.Discount, 64)
	if err != nil {
		return 0, fmt.Errorf("parse discount: %w", err)
	}
	return float64(parsedBatchSize) + float64(parsedSequence) + parsedDiscount, nil
}

// FacingBundleService moves facing bundles through their life cycle and keeps a journal of what it did.
type FacingBundleService struct {
	Store     FacingBundleStore
	Validator *FacingBundleValidator
	Clock     clock.Clock
	Journal   []string
}

func (f *FacingBundleService) note(message string) {
	f.Journal = append(f.Journal, fmt.Sprintf("%v %v", f.Clock.Now(), message))
}

func (f *FacingBundleService) Submit(code string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing bundle %v not found", code)
	}
	if err := f.Validator.RequireValid(item); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if err := item.MoveTo(FacingBundleStatusQueued); err != nil {
		return fmt.Errorf("move: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is queued", code))
	return nil
}

func (f *FacingBundleService) Complete(code string, reason string) error {
	item, ok := f.Store.Find(code)
	if !ok {
		return fmt.Errorf("facing bundle %v not found", code)
	}
	if item.IsTerminal() {
		f.note(fmt.Sprintf("%v already closed", code))
		return nil
	}
	if err := item.MoveTo(FacingBundleStatusFailed); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	f.Store.Save(item)
	f.note(fmt.Sprintf("%v is failed: %v", code, reason))
	return nil
}

func (f *FacingBundleService) Sweep(cutoff int) int {
	changed := 0
	for _, item := range f.Store.List() {
		if item.IsTerminal() {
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

func NewFacingBundleService(store FacingBundleStore, clockValue clock.Clock) *FacingBundleService {
	return &FacingBundleService{
		Store:     store,
		Validator: DefaultFacingBundleValidator(),
		Clock:     clockValue,
		Journal:   []string{},
	}
}

// ProbeFacingBundle runs the default retry policy against a probe that succeeds late.
func ProbeFacingBundle() int {
	policy := retry.DefaultPolicy("facing-bundle")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 1 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

// FacingBundleBudgetFit counts how many amounts fit in a budget of 63748.0, in order.
func FacingBundleBudgetFit(amounts []float64) int {
	spent := 0.0
	accepted := 0
	for _, amount := range amounts {
		if spent+amount > 63748.0 {
			break
		}
		spent += amount
		accepted += 1
	}
	return accepted
}

// NormalizeFacingBundleCode puts a facing bundle code in its canonical FB- form.
func NormalizeFacingBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "FB-") {
		return clean
	}
	return fmt.Sprintf("FB-%v", strings.ReplaceAll(clean, " ", "-"))
}

func MergeFacingBundleLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
