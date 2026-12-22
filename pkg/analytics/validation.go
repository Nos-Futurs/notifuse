package analytics

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"time"
)

// ValidateFunc is a function type for validating queries against schema definitions
type ValidateFunc func(query Query, schemas map[string]SchemaDefinition) error

// DefaultValidate provides the default validation logic for analytics queries
func DefaultValidate(query Query, schemas map[string]SchemaDefinition) error {
	// Check if schema exists
	schema, exists := schemas[query.Schema]
	if !exists {
		return ErrInvalidSchema
	}

	// Validate measures
	for _, measure := range query.Measures {
		if _, exists := schema.Measures[measure]; !exists {
			return ErrUnsupportedMeasure
		}
	}

	// Validate dimensions
	for _, dimension := range query.Dimensions {
		if _, exists := schema.Dimensions[dimension]; !exists {
			return ErrUnsupportedDimension
		}
	}

	if len(query.TimeDimensions) > 1 {
		return errors.New("select only one time dimension")
	}
	if query.Timezone != nil && *query.Timezone == "Local" {
		return ErrInvalidTimezone
	}
	if query.Limit != nil && *query.Limit > maxRows {
		return tooManyRows
	}
	// Validate time dimensions
	for _, timeDim := range query.TimeDimensions {
		// Check if dimension exists
		if _, exists := schema.Dimensions[timeDim.Dimension]; !exists {
			return ErrUnsupportedDimension
		}

		if schema.Dimensions[timeDim.Dimension].Type != "time" {
			return errors.New("select a time dimension for timeDimensions")
		}
		// Check granularity
		validGranularities := map[string]bool{
			"hour": true, "day": true, "week": true, "month": true, "year": true,
		}
		if !validGranularities[timeDim.Granularity] {
			return ErrUnsupportedGranularity
		}
		if timeDim.DateRange != nil {
			start, end, err := seriesBounds(timeDim, query.GetDefaultTimezone())
			if err != nil {
				return err
			}
			if timeDim.Granularity == "hour" && end.Sub(start) >= time.Hour*maxRows || timeDim.Granularity == "day" && end.Sub(start) >= 24*time.Hour*maxRows {
				return tooManyRows
			}
			if (timeDim.Granularity == "week" || timeDim.Granularity == "month") && len(generateTimeRange(start, end, timeDim.Granularity)) > maxRows {
				return tooManyRows
			}
		}
	}

	// Validate filters
	for _, filter := range query.Filters {
		// Check if dimension exists
		if _, exists := schema.Dimensions[filter.Member]; !exists {
			if _, ok := schema.Measures[filter.Member]; ok {
				return errors.New("use having to filter measures")
			}
			if _, exists := schema.Measures[filter.Member]; !exists {
				return ErrUnsupportedDimension
			}
		}

		// Check operator
		validOperators := map[string]bool{
			"equals": true, "notEquals": true, "contains": true, "notContains": true,
			"startsWith": true, "notStartsWith": true, "endsWith": true, "notEndsWith": true,
			"gt": true, "gte": true, "lt": true, "lte": true,
			"in": true, "notIn": true, "set": true, "notSet": true,
			"inDateRange": true, "notInDateRange": true, "beforeDate": true, "afterDate": true,
		}
		if !validOperators[filter.Operator] {
			return ErrUnsupportedOperator
		}

		if err := validateValues(filter, schema.Dimensions[filter.Member].Type); err != nil {
			return err
		}
		// Check values (allow empty values for set/notSet operators)
		if len(filter.Values) == 0 && filter.Operator != "set" && filter.Operator != "notSet" {
			return errors.New("filter values cannot be empty")
		}
	}

	// Validate having (metric filters): members must be aggregated measures.
	for _, having := range query.Having {
		if _, exists := schema.Measures[having.Member]; !exists {
			return errors.New("having member must be a measure of the schema")
		}
		validHavingOperators := map[string]bool{
			"equals": true, "notEquals": true,
			"gt": true, "gte": true, "lt": true, "lte": true,
		}
		if !validHavingOperators[having.Operator] {
			return ErrUnsupportedOperator
		}
		if err := validateValues(having, "number"); err != nil {
			return err
		}
		if len(having.Values) == 0 {
			return errors.New("having values cannot be empty")
		}
	}

	// Validate timezone if provided
	if query.Timezone != nil {
		_, err := time.LoadLocation(*query.Timezone)
		if err != nil {
			return ErrInvalidTimezone
		}
	}

	// Validate limits
	if query.Limit != nil && *query.Limit < 0 {
		return errors.New("limit cannot be negative")
	}
	if query.Offset != nil && *query.Offset < 0 {
		return errors.New("offset cannot be negative")
	}

	// Validate order fields
	for field := range query.Order {
		if _, ok := schema.Dimensions[field]; ok && !slices.Contains(query.Dimensions, field) && (len(query.TimeDimensions) == 0 || query.TimeDimensions[0].Dimension != field) {
			return errors.New("group by a dimension before ordering by it")
		}
		// Check if field exists in dimensions or measures
		if _, exists := schema.Dimensions[field]; !exists {
			if _, exists := schema.Measures[field]; !exists {
				return errors.New("order field does not exist in schema")
			}
		}
	}

	return nil
}

// Validate validates the analytics query using the default validation logic
func (q *Query) Validate(schemas map[string]SchemaDefinition) error {
	return DefaultValidate(*q, schemas)
}

const maxRows = 50000

// InputError only contains messages safe for the API client.
type InputError struct{ Err error }

func (e *InputError) Error() string { return e.Err.Error() }
func (e *InputError) Unwrap() error { return e.Err }

var tooManyRows = &InputError{errors.New("reduce the date range or number of groups to at most 50000 rows")}

func validateValues(f Filter, kind string) error {
	switch f.Operator {
	case "contains", "notContains", "startsWith", "notStartsWith", "endsWith", "notEndsWith":
		if kind != "string" {
			return errors.New("text matching requires a string dimension")
		}
	case "inDateRange", "notInDateRange", "beforeDate", "afterDate":
		if kind != "time" {
			return errors.New("date comparisons require a time dimension")
		}
	}
	switch f.Operator {
	case "inDateRange", "notInDateRange":
		if len(f.Values) != 2 {
			return errors.New("provide two date bounds")
		}
	case "set", "notSet":
		return nil
	case "equals", "notEquals", "in", "notIn":
	default:
		if len(f.Values) > 1 {
			return errors.New("provide a single comparison value")
		}
	}
	for _, v := range f.Values {
		switch kind {
		case "number":
			n, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return errors.New("provide a numeric filter value")
			}
		case "time":
			if _, err := parseDateRangeBound(v, "UTC"); err != nil {
				return errors.New("provide an ISO date or timestamp")
			}
		}
	}
	return nil
}

func seriesBounds(d TimeDimension, zone string) (time.Time, time.Time, error) {
	var bounds [2]time.Time
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidTimezone
	}
	for i, s := range *d.DateRange {
		t, err := parseDateRangeBound(s, zone)
		if err != nil {
			return time.Time{}, time.Time{}, errors.New("provide valid ISO date bounds")
		}
		t = t.In(loc)
		if i == 1 && isDateOnlyBound(s) {
			t = t.AddDate(0, 0, 1).Add(-time.Microsecond)
		}
		bounds[i] = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	}
	if bounds[1].Before(bounds[0]) {
		return time.Time{}, time.Time{}, errors.New("end must follow start")
	}
	return bounds[0], bounds[1], nil
}
