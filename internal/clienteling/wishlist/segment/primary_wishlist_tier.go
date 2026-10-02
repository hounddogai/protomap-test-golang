package segment

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/collections"
	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// PrimaryWishlistTierStatus where a primary wishlist tier is in its life cycle.
type PrimaryWishlistTierStatus string

const (
	PrimaryWishlistTierStatusNew     PrimaryWishlistTierStatus = "new"
	PrimaryWishlistTierStatusQueued  PrimaryWishlistTierStatus = "queued"
	PrimaryWishlistTierStatusRunning PrimaryWishlistTierStatus = "running"
	PrimaryWishlistTierStatusDone    PrimaryWishlistTierStatus = "done"
	PrimaryWishlistTierStatusFailed  PrimaryWishlistTierStatus = "failed"
)

// PrimaryWishlistTier is a primary wishlist tier as the wishlist team keeps it.
type PrimaryWishlistTier struct {
	Code         string
	Name         string
	Segment      string
	Cost         float64
	Threshold    float64
	Budget       float64
	ListPrice    float64
	ContactEmail string
	OwnerID      string
	Status       PrimaryWishlistTierStatus
}

// IsTerminal reports whether the record can no longer change status.
func (p *PrimaryWishlistTier) IsTerminal() bool {
	switch p.Status {
	case PrimaryWishlistTierStatusFailed:
		return true
	}
	return false
}

func (p *PrimaryWishlistTier) CanMoveTo(next PrimaryWishlistTierStatus) bool {
	switch p.Status {
	case PrimaryWishlistTierStatusNew:
		switch next {
		case PrimaryWishlistTierStatusQueued, PrimaryWishlistTierStatusRunning:
			return true
		}
		return false
	case PrimaryWishlistTierStatusQueued:
		switch next {
		case PrimaryWishlistTierStatusRunning, PrimaryWishlistTierStatusDone:
			return true
		}
		return false
	case PrimaryWishlistTierStatusRunning:
		switch next {
		case PrimaryWishlistTierStatusDone, PrimaryWishlistTierStatusFailed:
			return true
		}
		return false
	case PrimaryWishlistTierStatusDone:
		switch next {
		case PrimaryWishlistTierStatusFailed:
			return true
		}
		return false
	}
	return false
}

func (p *PrimaryWishlistTier) MoveTo(next PrimaryWishlistTierStatus) error {
	if !p.CanMoveTo(next) {
		return fmt.Errorf("primary wishlist tier %v cannot move from %v to %v", p.Code, p.Status, next)
	}
	p.Status = next
	return nil
}

func (p *PrimaryWishlistTier) Label() string {
	return fmt.Sprintf("%v / %v", p.Code, p.Name)
}

func (p *PrimaryWishlistTier) NetLoad() float64 {
	return math.Round((p.ListPrice+p.Threshold)*100) / 100
}

func (p *PrimaryWishlistTier) Copy() *PrimaryWishlistTier {
	return &PrimaryWishlistTier{
		Code:         p.Code,
		Name:         p.Name,
		Segment:      p.Segment,
		Cost:         p.Cost,
		Threshold:    p.Threshold,
		Budget:       p.Budget,
		ListPrice:    p.ListPrice,
		ContactEmail: p.ContactEmail,
		OwnerID:      p.OwnerID,
		Status:       p.Status,
	}
}

func (p *PrimaryWishlistTier) GroupKey() string {
	return text.Normalize(p.Segment)
}

// NewPrimaryWishlistTier starts a primary wishlist tier in status new.
func NewPrimaryWishlistTier(code string, name string) *PrimaryWishlistTier {
	return &PrimaryWishlistTier{
		Code:         code,
		Name:         name,
		Segment:      "",
		Cost:         0.0,
		Threshold:    0.0,
		Budget:       0.0,
		ListPrice:    0.0,
		ContactEmail: "",
		OwnerID:      "",
		Status:       PrimaryWishlistTierStatusNew,
	}
}

// PrimaryWishlistTierRule is a rule a primary wishlist tier must pass. Check returns its problems, or none.
type PrimaryWishlistTierRule interface {
	Check(item *PrimaryWishlistTier) []string
}

type PrimaryWishlistTierBudgetRangeRule struct {
	Min float64
	Max float64
}

var _ PrimaryWishlistTierRule = (*PrimaryWishlistTierBudgetRangeRule)(nil)

func (p *PrimaryWishlistTierBudgetRangeRule) Check(item *PrimaryWishlistTier) []string {
	value := item.Budget
	problems := []string{}
	if value < p.Min {
		problems = append(problems, fmt.Sprintf("budget %v is below %v", value, p.Min))
	}
	if value > p.Max {
		problems = append(problems, fmt.Sprintf("budget %v is above %v", value, p.Max))
	}
	return problems
}

type PrimaryWishlistTierContactEmailLengthRule struct {
	MaxLength int
}

var _ PrimaryWishlistTierRule = (*PrimaryWishlistTierContactEmailLengthRule)(nil)

func (p *PrimaryWishlistTierContactEmailLengthRule) Check(item *PrimaryWishlistTier) []string {
	size := len(item.ContactEmail)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("contact email is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

type PrimaryWishlistTierCodeLengthRule struct {
	MaxLength int
}

var _ PrimaryWishlistTierRule = (*PrimaryWishlistTierCodeLengthRule)(nil)

func (p *PrimaryWishlistTierCodeLengthRule) Check(item *PrimaryWishlistTier) []string {
	size := len(item.Code)
	if size > p.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, p.MaxLength)}
	}
	return []string{}
}

// PrimaryWishlistTierValidator runs every rule of a primary wishlist tier.
type PrimaryWishlistTierValidator struct {
	Rules []PrimaryWishlistTierRule
}

func (p *PrimaryWishlistTierValidator) Validate(item *PrimaryWishlistTier) []string {
	problems := []string{}
	for _, rule := range p.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (p *PrimaryWishlistTierValidator) RequireValid(item *PrimaryWishlistTier) error {
	problems := p.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (p *PrimaryWishlistTierValidator) ValidateAll(items []*PrimaryWishlistTier) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := p.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultPrimaryWishlistTierValidator() *PrimaryWishlistTierValidator {
	return &PrimaryWishlistTierValidator{
		Rules: []PrimaryWishlistTierRule{
			&PrimaryWishlistTierBudgetRangeRule{Min: 1.9, Max: 2625.3},
			&PrimaryWishlistTierContactEmailLengthRule{MaxLength: 3600},
			&PrimaryWishlistTierCodeLengthRule{MaxLength: 86400},
		},
	}
}

// PrimaryWishlistTierView how screens and exports show a primary wishlist tier.
type PrimaryWishlistTierView struct {
	Code         string
	Name         string
	SegmentText  string
	Cost         string
	Threshold    string
	Budget       string
	ListPrice    string
	ContactEmail string
	OwnerID      string
	StatusLabel  string
}

func ToPrimaryWishlistTierView(item *PrimaryWishlistTier) *PrimaryWishlistTierView {
	return &PrimaryWishlistTierView{
		Code:         item.Code,
		Name:         item.Name,
		SegmentText:  item.Segment,
		Cost:         strconv.FormatFloat(item.Cost, 'f', 2, 64),
		Threshold:    strconv.FormatFloat(item.Threshold, 'f', 2, 64),
		Budget:       strconv.FormatFloat(item.Budget, 'f', 2, 64),
		ListPrice:    strconv.FormatFloat(item.ListPrice, 'f', 2, 64),
		ContactEmail: item.ContactEmail,
		OwnerID:      item.OwnerID,
		StatusLabel:  strings.ToUpper(string(item.Status)),
	}
}

func ToPrimaryWishlistTierViews(items []*PrimaryWishlistTier) []*PrimaryWishlistTierView {
	views := []*PrimaryWishlistTierView{}
	for _, item := range items {
		views = append(views, ToPrimaryWishlistTierView(item))
	}
	return views
}

func SumPrimaryWishlistTierView(view *PrimaryWishlistTierView) (float64, error) {
	parsedCost, err := strconv.ParseFloat(view.Cost, 64)
	if err != nil {
		return 0, fmt.Errorf("parse cost: %w", err)
	}
	parsedThreshold, err := strconv.ParseFloat(view.Threshold, 64)
	if err != nil {
		return 0, fmt.Errorf("parse threshold: %w", err)
	}
	parsedBudget, err := strconv.ParseFloat(view.Budget, 64)
	if err != nil {
		return 0, fmt.Errorf("parse budget: %w", err)
	}
	return parsedCost + parsedThreshold + parsedBudget, nil
}

// ProbePrimaryWishlistTier runs the default retry policy against a probe that succeeds late.
func ProbePrimaryWishlistTier() int {
	policy := retry.DefaultPolicy("primary-wishlist-tier")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 4 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}

func MergePrimaryWishlistTierLabels(left []string, right []string) []string {
	merged := slices.Clone(left)
	for _, tag := range right {
		merged = append(merged, text.Normalize(tag))
	}
	return collections.UniqueStrings(merged)
}

// ClassifyPrimaryWishlistTier names the band a primary wishlist tier score falls in.
func ClassifyPrimaryWishlistTier(score float64) string {
	if score < 16.9 {
		return "high"
	}
	if score < 25.7 {
		return "low"
	}
	if score < 38.4 {
		return "ok"
	}
	if score < 77.4 {
		return "watch"
	}
	return "medium"
}

func PrimaryWishlistTierBucket(value float64) string {
	lower := numbers.RoundTo(value-25.0, 50.0)
	return fmt.Sprintf("%v-%v", lower, lower+50.0)
}
