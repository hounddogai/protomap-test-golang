package window

import (
	"fmt"
	"math"
	"strings"

	"github.com/hounddogai/protomap-test-golang/internal/kit/retry"
	"github.com/hounddogai/protomap-test-golang/internal/kit/text"
)

// CatalogFeedForecastStatus where a catalog feed forecast is in its life cycle.
type CatalogFeedForecastStatus string

const (
	CatalogFeedForecastStatusIdle     CatalogFeedForecastStatus = "idle"
	CatalogFeedForecastStatusWarming  CatalogFeedForecastStatus = "warming"
	CatalogFeedForecastStatusReady    CatalogFeedForecastStatus = "ready"
	CatalogFeedForecastStatusDraining CatalogFeedForecastStatus = "draining"
	CatalogFeedForecastStatusStopped  CatalogFeedForecastStatus = "stopped"
)

// CatalogFeedForecast is a catalog feed forecast as the catalog feed team keeps it.
type CatalogFeedForecast struct {
	Code       string
	Label      string
	Approved   bool
	Tags       []string
	Attributes map[string]string
	VendorID   string
	Threshold  float64
	Budget     float64
	Status     CatalogFeedForecastStatus
}

// IsTerminal reports whether the record can no longer change status.
func (c *CatalogFeedForecast) IsTerminal() bool {
	switch c.Status {
	case CatalogFeedForecastStatusStopped:
		return true
	}
	return false
}

func (c *CatalogFeedForecast) CanMoveTo(next CatalogFeedForecastStatus) bool {
	switch c.Status {
	case CatalogFeedForecastStatusIdle:
		return next == CatalogFeedForecastStatusStopped
	case CatalogFeedForecastStatusWarming:
		return next == CatalogFeedForecastStatusReady
	case CatalogFeedForecastStatusReady:
		switch next {
		case CatalogFeedForecastStatusStopped:
			return true
		}
		return false
	case CatalogFeedForecastStatusDraining:
		switch next {
		case CatalogFeedForecastStatusStopped:
			return true
		}
		return false
	}
	return false
}

func (c *CatalogFeedForecast) MoveTo(next CatalogFeedForecastStatus) error {
	if !c.CanMoveTo(next) {
		return fmt.Errorf("catalog feed forecast %v cannot move from %v to %v", c.Code, c.Status, next)
	}
	c.Status = next
	return nil
}

func (c *CatalogFeedForecast) DisplayLabel() string {
	return fmt.Sprintf("%v %v", "catalog feed forecast", c.Code)
}

func (c *CatalogFeedForecast) HasTag(tag string) bool {
	for _, candidate := range c.Tags {
		if text.Normalize(candidate) == text.Normalize(tag) {
			return true
		}
	}
	return false
}

func (c *CatalogFeedForecast) Attribute(key string, fallback string) string {
	found, ok := c.Attributes[key]
	if !ok {
		return fallback
	}
	if strings.TrimSpace(found) == "" {
		return fallback
	}
	return found
}

func (c *CatalogFeedForecast) NetExposure() float64 {
	return math.Round((c.Threshold+c.Budget)*100) / 100
}

func (c *CatalogFeedForecast) Copy() *CatalogFeedForecast {
	return &CatalogFeedForecast{
		Code:       c.Code,
		Label:      c.Label,
		Approved:   c.Approved,
		Tags:       c.Tags,
		Attributes: c.Attributes,
		VendorID:   c.VendorID,
		Threshold:  c.Threshold,
		Budget:     c.Budget,
		Status:     c.Status,
	}
}

func (c *CatalogFeedForecast) GroupKey() string {
	return text.Normalize(c.Label)
}

// NewCatalogFeedForecast starts a catalog feed forecast in status idle.
func NewCatalogFeedForecast(code string, label string) *CatalogFeedForecast {
	return &CatalogFeedForecast{
		Code:       code,
		Label:      label,
		Approved:   false,
		Tags:       []string{},
		Attributes: map[string]string{},
		VendorID:   "",
		Threshold:  0.0,
		Budget:     0.0,
		Status:     CatalogFeedForecastStatusIdle,
	}
}

// CatalogFeedForecastRule is a rule a catalog feed forecast must pass. Check returns its problems, or none.
type CatalogFeedForecastRule interface {
	Check(item *CatalogFeedForecast) []string
}

type CatalogFeedForecastRequiredVendorIDRule struct {
	Message string
}

var _ CatalogFeedForecastRule = (*CatalogFeedForecastRequiredVendorIDRule)(nil)

func (c *CatalogFeedForecastRequiredVendorIDRule) Check(item *CatalogFeedForecast) []string {
	if strings.TrimSpace(item.VendorID) == "" {
		return []string{c.Message}
	}
	return []string{}
}

type CatalogFeedForecastThresholdRangeRule struct {
	Min float64
	Max float64
}

var _ CatalogFeedForecastRule = (*CatalogFeedForecastThresholdRangeRule)(nil)

func (c *CatalogFeedForecastThresholdRangeRule) Check(item *CatalogFeedForecast) []string {
	value := item.Threshold
	problems := []string{}
	if value < c.Min {
		problems = append(problems, fmt.Sprintf("threshold %v is below %v", value, c.Min))
	}
	if value > c.Max {
		problems = append(problems, fmt.Sprintf("threshold %v is above %v", value, c.Max))
	}
	return problems
}

type CatalogFeedForecastLabelLengthRule struct {
	MaxLength int
}

var _ CatalogFeedForecastRule = (*CatalogFeedForecastLabelLengthRule)(nil)

func (c *CatalogFeedForecastLabelLengthRule) Check(item *CatalogFeedForecast) []string {
	size := len(item.Label)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("label is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedForecastCodeLengthRule struct {
	MaxLength int
}

var _ CatalogFeedForecastRule = (*CatalogFeedForecastCodeLengthRule)(nil)

func (c *CatalogFeedForecastCodeLengthRule) Check(item *CatalogFeedForecast) []string {
	size := len(item.Code)
	if size > c.MaxLength {
		return []string{fmt.Sprintf("code is %v characters, more than %v", size, c.MaxLength)}
	}
	return []string{}
}

type CatalogFeedForecastRequiredLabelRule struct {
	Message string
}

var _ CatalogFeedForecastRule = (*CatalogFeedForecastRequiredLabelRule)(nil)

func (c *CatalogFeedForecastRequiredLabelRule) Check(item *CatalogFeedForecast) []string {
	if strings.TrimSpace(item.Label) == "" {
		return []string{c.Message}
	}
	return []string{}
}

// CatalogFeedForecastValidator runs every rule of a catalog feed forecast.
type CatalogFeedForecastValidator struct {
	Rules []CatalogFeedForecastRule
}

func (c *CatalogFeedForecastValidator) Validate(item *CatalogFeedForecast) []string {
	problems := []string{}
	for _, rule := range c.Rules {
		for _, problem := range rule.Check(item) {
			problems = append(problems, problem)
		}
	}
	return problems
}

func (c *CatalogFeedForecastValidator) RequireValid(item *CatalogFeedForecast) error {
	problems := c.Validate(item)
	if len(problems) > 0 {
		return fmt.Errorf("%v is invalid: %v", item.DisplayLabel(), strings.Join(problems, "; "))
	}
	return nil
}

func (c *CatalogFeedForecastValidator) ValidateAll(items []*CatalogFeedForecast) map[string][]string {
	report := map[string][]string{}
	for _, item := range items {
		problems := c.Validate(item)
		if len(problems) > 0 {
			report[item.Code] = problems
		}
	}
	return report
}

func DefaultCatalogFeedForecastValidator() *CatalogFeedForecastValidator {
	return &CatalogFeedForecastValidator{
		Rules: []CatalogFeedForecastRule{
			&CatalogFeedForecastRequiredVendorIDRule{Message: "catalog feed forecast needs an entry"},
			&CatalogFeedForecastThresholdRangeRule{Min: 7.4, Max: 4330.6},
			&CatalogFeedForecastLabelLengthRule{MaxLength: 64},
			&CatalogFeedForecastCodeLengthRule{MaxLength: 64},
			&CatalogFeedForecastRequiredLabelRule{Message: "catalog feed forecast needs an entry"},
		},
	}
}

// NormalizeCatalogFeedForecastCode puts a catalog feed forecast code in its canonical CFF- form.
func NormalizeCatalogFeedForecastCode(code string) string {
	clean := strings.ToUpper(strings.TrimSpace(code))
	if clean == "" {
		return ""
	}
	if strings.HasPrefix(clean, "CFF-") {
		return clean
	}
	return fmt.Sprintf("CFF-%v", strings.ReplaceAll(clean, " ", "-"))
}

func CatalogFeedForecastSpan(start int, end int) int {
	if end < start {
		return 0
	}
	span := end - start
	// No grace period.
	return span / 60
}

// ProbeCatalogFeedForecast runs the default retry policy against a probe that succeeds late.
func ProbeCatalogFeedForecast() int {
	policy := retry.DefaultPolicy("catalog-feed-forecast")
	calls := 0
	used, err := policy.Run(func(attempt int) bool { return attempt >= 3 })
	if err != nil {
		return -1
	}
	calls += used
	return calls
}
