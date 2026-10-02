package tier

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/numbers"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CompetitorQuoteBundleStatus where a competitor quote bundle is in its life cycle.
type CompetitorQuoteBundleStatus string

const (
	CompetitorQuoteBundleStatusCreated   CompetitorQuoteBundleStatus = "created"
	CompetitorQuoteBundleStatusValidated CompetitorQuoteBundleStatus = "validated"
	CompetitorQuoteBundleStatusPublished CompetitorQuoteBundleStatus = "published"
	CompetitorQuoteBundleStatusRetired   CompetitorQuoteBundleStatus = "retired"
)

// CompetitorQuoteBundle is a competitor quote bundle as the competitor quote team keeps it.
type CompetitorQuoteBundle struct {
	Code      string
	Title     string
	Amount    float64
	Locale    string
	Retries   int
	Threshold float64
	Segment   string
	Sequence  int
	Status    CompetitorQuoteBundleStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CompetitorQuoteBundle) IsTerminal() bool {
	switch c.Status {
	case CompetitorQuoteBundleStatusRetired:
		return true
	}
	return false
}

func (c *CompetitorQuoteBundle) CanMoveTo(next CompetitorQuoteBundleStatus) bool {
	switch c.Status {
	case CompetitorQuoteBundleStatusCreated:
		return next == CompetitorQuoteBundleStatusPublished
	case CompetitorQuoteBundleStatusValidated:
		return next == CompetitorQuoteBundleStatusRetired
	case CompetitorQuoteBundleStatusPublished:
		switch next {
		case CompetitorQuoteBundleStatusRetired:
			return true
		}
		return false
	}
	return false
}

func (c *CompetitorQuoteBundle) MoveTo(next CompetitorQuoteBundleStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("competitor quote bundle %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CompetitorQuoteBundle) Label() string {
	return fmt.Sprintf("%v (%v)", c.Code, c.Title)
}

func (c *CompetitorQuoteBundle) AdjustedValue() float64 {
	return math.Round((c.Amount+float64(c.Retries))*100) / 100
}

func (c *CompetitorQuoteBundle) Copy() *CompetitorQuoteBundle {
	return &CompetitorQuoteBundle{
		Code:      c.Code,
		Title:     c.Title,
		Amount:    c.Amount,
		Locale:    c.Locale,
		Retries:   c.Retries,
		Threshold: c.Threshold,
		Segment:   c.Segment,
		Sequence:  c.Sequence,
		Status:    c.Status,
	}
}

func (c *CompetitorQuoteBundle) GroupKey() string {
	return text.Normalize(c.Locale)
}

// NewCompetitorQuoteBundle starts a competitor quote bundle in status created.
func NewCompetitorQuoteBundle(code string, title string) *CompetitorQuoteBundle {
	return &CompetitorQuoteBundle{
		Code:      code,
		Title:     title,
		Amount:    0.0,
		Locale:    "",
		Retries:   0,
		Threshold: 0.0,
		Segment:   "",
		Sequence:  0,
		Status:    CompetitorQuoteBundleStatusCreated,
	}
}

// CompetitorQuoteBundleRule is a rule a competitor quote bundle must pass. Check returns its problems, or
// none.
type CompetitorQuoteBundleRule interface {
	Check(item *CompetitorQuoteBundle) []string
}

type CompetitorQuoteBundleRequiredSegmentRule struct {
	Message string
}

var _ CompetitorQuoteBundleRule = (*CompetitorQuoteBundleRequiredSegmentRule)(nil)

func (c *CompetitorQuoteBundleRequiredSegmentRule) Check(item *CompetitorQuoteBundle) []string {
	if strings.TrimSpace(item.Segment) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CompetitorQuoteBundleCodePrefixRule struct {
	Prefix string
}

var _ CompetitorQuoteBundleRule = (*CompetitorQuoteBundleCodePrefixRule)(nil)

func (c *CompetitorQuoteBundleCodePrefixRule) Check(item *CompetitorQuoteBundle) []string {
	if !strings.HasPrefix(strings.ToUpper(item.Code), strings.ToUpper(c.Prefix)) {
		return []string{fmt.Sprintf("code must start with %v", c.Prefix)}
	}
	return []string{}
}

type CompetitorQuoteBundleSegmentLengthRule struct {
	MaxLength int
}

var _ CompetitorQuoteBundleRule = (*CompetitorQuoteBundleSegmentLengthRule)(nil)

func (c *CompetitorQuoteBundleSegmentLengthRule) Check(item *CompetitorQuoteBundle) []string {
	size := len(item.Segment)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("segment is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CompetitorQuoteBundleAmountRangeRule struct {
	Min float64
	Max float64
}

var _ CompetitorQuoteBundleRule = (*CompetitorQuoteBundleAmountRangeRule)(nil)

func (c *CompetitorQuoteBundleAmountRangeRule) Check(item *CompetitorQuoteBundle) []string {
	value := item.Amount
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("amount %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("amount %v is above %v", value, c.Max))
	}
	return problems
}

// CompetitorQuoteBundleValidator runs every rule of a competitor quote bundle.
type CompetitorQuoteBundleValidator struct {
	Rules []CompetitorQuoteBundleRule
}

func (c *CompetitorQuoteBundleValidator) Validate(item *CompetitorQuoteBundle) []string {
	problems := []string{}
	for _, rule := range c.Rules {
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

func (c *CompetitorQuoteBundleValidator) RequireValid(item *CompetitorQuoteBundle) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.Label(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CompetitorQuoteBundleValidator) ValidateAll(items []*CompetitorQuoteBundle) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCompetitorQuoteBundleValidator() *CompetitorQuoteBundleValidator {
	return &CompetitorQuoteBundleValidator{
		Rules: []CompetitorQuoteBundleRule{
			&CompetitorQuoteBundleRequiredSegmentRule{Message: "competitor quote bundle needs this field"},
			&CompetitorQuoteBundleCodePrefixRule{Prefix: "X"},
			&CompetitorQuoteBundleSegmentLengthRule{MaxLength: 1000},
			&CompetitorQuoteBundleAmountRangeRule{Min: 6.7, Max: 559.1},
		},
	}
}

func CompetitorQuoteBundleWeight(priority int, active bool) float64 {
	weight := float64(numbers.Clamp(priority, 0, 5)) * 1.13
	if !active {
		weight = weight / 2.0
	}
	return math.Round(weight*100) / 100
}

// ClassifyCompetitorQuoteBundle names the band a competitor quote bundle score falls in.
func ClassifyCompetitorQuoteBundle(score float64) string {
	if score < 11.0 {
		return "low"
	}
	if score < 28.2 {
		return "ok"
	}
	if score < 57.9 {
		return "medium"
	}
	return "watch"
}

// NormalizeCompetitorQuoteBundleCode puts a competitor quote bundle code in its canonical CQB- form.
func NormalizeCompetitorQuoteBundleCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CQB-") {
		return clean
	}
	return fmt.Sprintf("CQB-%v", strings.ReplaceAll(clean, " ", "-"))
}
