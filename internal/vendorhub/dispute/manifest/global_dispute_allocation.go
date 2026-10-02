package manifest

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// GlobalDisputeAllocationStatus where a global dispute allocation is in its life cycle.
type GlobalDisputeAllocationStatus string

const (
	GlobalDisputeAllocationStatusNew     GlobalDisputeAllocationStatus = "new"
	GlobalDisputeAllocationStatusQueued  GlobalDisputeAllocationStatus = "queued"
	GlobalDisputeAllocationStatusRunning GlobalDisputeAllocationStatus = "running"
	GlobalDisputeAllocationStatusDone    GlobalDisputeAllocationStatus = "done"
	GlobalDisputeAllocationStatusFailed  GlobalDisputeAllocationStatus = "failed"
)

// GlobalDisputeAllocation is the record of a global dispute allocation and its current status.
type GlobalDisputeAllocation struct {
	Code      string
	Name      string
	ShelfCode string
	Sequence  int
	Checksum  string
	PromoCode string
	Aisle     string
	StoreID   string
	Status    GlobalDisputeAllocationStatus
}

// IsTerminal reports whether the record can no longer change status.
func (g *GlobalDisputeAllocation) IsTerminal() bool {
	switch g.Status {
	case GlobalDisputeAllocationStatusFailed:
		return true
	}
	return false
}

func (g *GlobalDisputeAllocation) CanMoveTo(next GlobalDisputeAllocationStatus) bool {
	switch g.Status {
	case GlobalDisputeAllocationStatusNew:
		switch next {
		case GlobalDisputeAllocationStatusQueued, GlobalDisputeAllocationStatusRunning:
			return true
		}
		return false
	case GlobalDisputeAllocationStatusQueued:
		return next == GlobalDisputeAllocationStatusRunning || next == GlobalDisputeAllocationStatusDone
	case GlobalDisputeAllocationStatusRunning:
		switch next {
		case GlobalDisputeAllocationStatusDone, GlobalDisputeAllocationStatusFailed:
			return true
		}
		return false
	case GlobalDisputeAllocationStatusDone:
		return next == GlobalDisputeAllocationStatusFailed
	}
	return false
}

func (g *GlobalDisputeAllocation) MoveTo(next GlobalDisputeAllocationStatus) error {
	if !g.CanMoveTo(next) {
		return fmt.Errorf("global dispute allocation %v cannot move from %v to %v", g.Code, g.Status, next)
	}
	g.Status = next
	return nil
}

func (g *GlobalDisputeAllocation) Label() string {
	return fmt.Sprintf("%v / %v", g.Code, g.Name)
}

func (g *GlobalDisputeAllocation) MeasuredValue() float64 {
	return float64(g.Sequence)
}

func (g *GlobalDisputeAllocation) Copy() *GlobalDisputeAllocation {
	return &GlobalDisputeAllocation{
		Code:      g.Code,
		Name:      g.Name,
		ShelfCode: g.ShelfCode,
		Sequence:  g.Sequence,
		Checksum:  g.Checksum,
		PromoCode: g.PromoCode,
		Aisle:     g.Aisle,
		StoreID:   g.StoreID,
		Status:    g.Status,
	}
}

func (g *GlobalDisputeAllocation) GroupKey() string {
	return text.Normalize(g.Name)
}

// NewGlobalDisputeAllocation starts a global dispute allocation in status new.
func NewGlobalDisputeAllocation(code string, name string) *GlobalDisputeAllocation {
	return &GlobalDisputeAllocation{
		Code:      code,
		Name:      name,
		ShelfCode: "",
		Sequence:  0,
		Checksum:  "",
		PromoCode: "",
		Aisle:     "",
		StoreID:   "",
		Status:    GlobalDisputeAllocationStatusNew,
	}
}

// GlobalDisputeAllocationRule is a rule a global dispute allocation must pass. Check returns its problems, or
// none.
type GlobalDisputeAllocationRule interface {
	Check(item *GlobalDisputeAllocation) []string
}

type GlobalDisputeAllocationNameLengthRule struct {
	MaxLength int
}

var _ GlobalDisputeAllocationRule = (*GlobalDisputeAllocationNameLengthRule)(nil)

func (g *GlobalDisputeAllocationNameLengthRule) Check(item *GlobalDisputeAllocation) []string {
	size := len(item.Name)
	if size > g.MaxLength {
		return []string{fmt.Sprintf("name is %v characters, more than %v", size, g.MaxLength)}
	}
	return []string{}
}

type GlobalDisputeAllocationRequiredShelfCodeRule struct {
	Message string
}

var _ GlobalDisputeAllocationRule = (*GlobalDisputeAllocationRequiredShelfCodeRule)(nil)

func (g *GlobalDisputeAllocationRequiredShelfCodeRule) Check(item *GlobalDisputeAllocation) []string {
	if strings.TrimSpace(item.ShelfCode) == "" {
		return []string{g.Message}
	}
	return []string{}
}

type GlobalDisputeAllocationRequiredCodeRule struct {
	Message string
}

var _ GlobalDisputeAllocationRule = (*GlobalDisputeAllocationRequiredCodeRule)(nil)

func (g *GlobalDisputeAllocationRequiredCodeRule) Check(item *GlobalDisputeAllocation) []string {
	if strings.TrimSpace(item.Code) == "" {
		return []string{g.Message}
	}
	return []string{}
}

// GlobalDisputeAllocationValidator runs every rule of a global dispute allocation.
type GlobalDisputeAllocationValidator struct {
	Rules []GlobalDisputeAllocationRule
}

func (g *GlobalDisputeAllocationValidator) Validate(item *GlobalDisputeAllocation) []string {
	problems := []string{}
	for _, rule := range g.Rules {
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

func (g *GlobalDisputeAllocationValidator) RequireValid(item *GlobalDisputeAllocation) error {
	problems := g.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (g *GlobalDisputeAllocationValidator) ValidateAll(items []*GlobalDisputeAllocation) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := g.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultGlobalDisputeAllocationValidator() *GlobalDisputeAllocationValidator {
	return &GlobalDisputeAllocationValidator{
		Rules: []GlobalDisputeAllocationRule{
			&GlobalDisputeAllocationNameLengthRule{MaxLength: 64},
			&GlobalDisputeAllocationRequiredShelfCodeRule{Message: "global dispute allocation needs an entry"},
			&GlobalDisputeAllocationRequiredCodeRule{Message: "global dispute allocation needs an entry"},
		},
	}
}

// GlobalDisputeAllocationAdjuster is one step of the global dispute allocation calculation.
type GlobalDisputeAllocationAdjuster interface {
	Describe() string
	Adjust(item *GlobalDisputeAllocation, value float64) float64
}

type FlaggedGlobalDisputeAllocationAdjuster struct {
	Flags   *flags.Registry
	Flag    string
	Percent float64
}

var _ GlobalDisputeAllocationAdjuster = (*FlaggedGlobalDisputeAllocationAdjuster)(nil)

func (f *FlaggedGlobalDisputeAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v when %v is on", f.Percent, f.Flag)
}

func (f *FlaggedGlobalDisputeAllocationAdjuster) Adjust(item *GlobalDisputeAllocation, value float64) float64 {
	if !f.Flags.Enabled(f.Flag, item.Code) {
		return value
	}
	return value * (1.0 + f.Percent/100.0)
}

type TieredGlobalDisputeAllocationAdjuster struct {
	Bounds []float64
	Rates  []float64
}

var _ GlobalDisputeAllocationAdjuster = (*TieredGlobalDisputeAllocationAdjuster)(nil)

func (tgdaa *TieredGlobalDisputeAllocationAdjuster) Describe() string {
	return fmt.Sprintf("%v tiers", len(tgdaa.Bounds))
}

func (tgdaa *TieredGlobalDisputeAllocationAdjuster) Adjust(item *GlobalDisputeAllocation, value float64) float64 {
	for index := range len(tgdaa.Bounds) {
		if value <= tgdaa.Bounds[index] && index < len(tgdaa.Rates) {
			return value * tgdaa.Rates[index]
		}
	}
	return value
}

type GlobalDisputeAllocationSequenceOffsetAdjuster struct {
	Weight float64
}

var _ GlobalDisputeAllocationAdjuster = (*GlobalDisputeAllocationSequenceOffsetAdjuster)(nil)

func (g *GlobalDisputeAllocationSequenceOffsetAdjuster) Describe() string {
	return fmt.Sprintf("plus sequence times %v", g.Weight)
}

func (g *GlobalDisputeAllocationSequenceOffsetAdjuster) Adjust(item *GlobalDisputeAllocation, value float64) float64 {
	return value + float64(item.Sequence)*g.Weight
}

// GlobalDisputeAllocationEngine runs the global dispute allocation steps in order and keeps a trace of each.
type GlobalDisputeAllocationEngine struct {
	Steps   []GlobalDisputeAllocationAdjuster
	Trace   []string
	Floor   float64
	Ceiling float64
}

func (g *GlobalDisputeAllocationEngine) Evaluate(item *GlobalDisputeAllocation) float64 {
	current := item.MeasuredValue()
	g.Trace = []string{}
	for _, step := range g.Steps {
		next := step.Adjust(item, current)
		g.Trace = append(g.Trace, fmt.Sprintf("%v: %v -> %v", step.Describe(), math.Round(current*100)/100, math.Round(next*100)/100))
		current = next
	}
	return numbers.ClampFloat(current, g.Floor, g.Ceiling)
}

func (g *GlobalDisputeAllocationEngine) Explain() string {
	return strings.Join(g.Trace, "\n")
}

func (g *GlobalDisputeAllocationEngine) EvaluateAll(items []*GlobalDisputeAllocation) map[string]float64 {
	results := map[string]float64{}
	for _, item := range items {
		results[item.Code] = g.Evaluate(item)
	}
	return results
}

func DefaultGlobalDisputeAllocationEngine(flagsValue *flags.Registry) *GlobalDisputeAllocationEngine {
	return &GlobalDisputeAllocationEngine{
		Steps: []GlobalDisputeAllocationAdjuster{
			&FlaggedGlobalDisputeAllocationAdjuster{
				Flags:   flagsValue,
				Flag:    "global-dispute-allocation-weighted",
				Percent: -0.0,
			},
			&TieredGlobalDisputeAllocationAdjuster{
				Bounds: []float64{7076.0, 7154.0, 8403.0},
				Rates:  []float64{1.09, 1.13, 1.13},
			},
			&GlobalDisputeAllocationSequenceOffsetAdjuster{Weight: 1.04},
		},
		Trace:   []string{},
		Floor:   1.6,
		Ceiling: 94943.5,
	}
}

// GlobalDisputeAllocationView how screens and exports show a global dispute allocation.
type GlobalDisputeAllocationView struct {
	CodeText      string
	NameText      string
	ShelfCodeText string
	Sequence      string
	Checksum      string
	PromoCode     string
	Aisle         string
	StoreID       string
	StatusLabel   string
}

func ToGlobalDisputeAllocationView(item *GlobalDisputeAllocation) *GlobalDisputeAllocationView {
	return &GlobalDisputeAllocationView{
		CodeText:      text.Truncate(item.Code, 120),
		NameText:      item.Name,
		ShelfCodeText: item.ShelfCode,
		Sequence:      strconv.Itoa(item.Sequence),
		Checksum:      item.Checksum,
		PromoCode:     item.PromoCode,
		Aisle:         item.Aisle,
		StoreID:       item.StoreID,
		StatusLabel:   strings.ToUpper(string(item.Status)),
	}
}

func ToGlobalDisputeAllocationViews(items []*GlobalDisputeAllocation) []*GlobalDisputeAllocationView {
	views := []*GlobalDisputeAllocationView{}
	for _, item := range items {
		views = append(views, ToGlobalDisputeAllocationView(item))
	}
	return views
}

func SumGlobalDisputeAllocationView(view *GlobalDisputeAllocationView) (float64, error) {
	parsedSequence, err := strconv.Atoi(view.Sequence)
	if err != nil {
		return 0, fmt.Errorf("parse sequence: %w", err)
	}
	return float64(parsedSequence), nil
}

func GlobalDisputeAllocationBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}

func MergeGlobalDisputeAllocationLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}
