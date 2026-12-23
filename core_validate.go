package mfnav

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Allowed path values for fund plan and option endpoints.
var (
	allowedPlans   = []string{"direct", "regular"}
	allowedOptions = []string{"growth", "idcw"}
)

// validatePage verifies that page is between minPage and maxPage inclusive.
// If page is out of range, validatePage returns an error that wraps [ErrInvalidArgument].
func validatePage(page int, endpoint string) error {
	if page < minPage || page > maxPage {
		return fmt.Errorf("%w: %s page must be between %d and %d (got %d)", ErrInvalidArgument, endpoint, minPage, maxPage, page)
	}
	return nil
}

// validateLimit verifies that value is between minVal and maxVal inclusive.
// If value is out of range, validateLimit returns an error that wraps [ErrInvalidArgument].
func validateLimit(value, minVal, maxVal int, endpoint, field string) error {
	if value < minVal || value > maxVal {
		return fmt.Errorf("%w: %s %s must be between %d and %d (got %d)", ErrInvalidArgument, endpoint, field, minVal, maxVal, value)
	}
	return nil
}

// validateQuery trims whitespace from value and returns the trimmed string.
// If the trimmed string is empty, validateQuery returns an error that wraps [ErrInvalidArgument].
func validateQuery(value, endpoint, field string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%w: %s %s must not be empty", ErrInvalidArgument, endpoint, field)
	}
	return trimmed, nil
}

// validateQueryLength trims whitespace from value and verifies the rune count against minLen and maxLen.
// If value is empty or out of bounds, validateQueryLength returns an error that wraps [ErrInvalidArgument].
func validateQueryLength(value string, minLen, maxLen int, endpoint, field string) (string, error) {
	trimmed, err := validateQuery(value, endpoint, field)
	if err != nil {
		return "", err
	}
	n := utf8.RuneCountInString(trimmed)
	if minLen > 0 && n < minLen {
		return "", fmt.Errorf("%w: %s %s must contain a minimum of %d characters (got %d)", ErrInvalidArgument, endpoint, field, minLen, n)
	}
	if maxLen > 0 && n > maxLen {
		return "", fmt.Errorf("%w: %s %s must contain a maximum of %d characters (got %d)", ErrInvalidArgument, endpoint, field, maxLen, n)
	}
	return trimmed, nil
}

// validatePathSegment trims whitespace from value and returns the path-escaped segment.
// If value is empty, "." or "..", validatePathSegment returns an error that wraps [ErrInvalidArgument].
func validatePathSegment(value, endpoint, field string) (string, error) {
	trimmed, err := validateQuery(value, endpoint, field)
	if err != nil {
		return "", err
	}
	if trimmed == "." || trimmed == ".." {
		return "", fmt.Errorf("%w: %s %s must not be a relative path segment (got %q)", ErrInvalidArgument, endpoint, field, value)
	}
	return url.PathEscape(trimmed), nil
}

// validateIDSegment validates and path-escapes value for a single identifier path segment.
// If value is empty, ".", ".." or a non-positive integer, validateIDSegment returns an error that wraps [ErrInvalidArgument].
func validateIDSegment(value, endpoint, field string) (string, error) {
	escaped, err := validatePathSegment(value, endpoint, field)
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(value)
	// ParseInt returns ErrRange with MinInt64 on negative overflow, so n <= 0 catches negative overflows too.
	if n, err := strconv.ParseInt(trimmed, 10, 64); (err == nil || errors.Is(err, strconv.ErrRange)) && n <= 0 {
		return "", fmt.Errorf("%w: %s %s must be positive when numeric (got %q)", ErrInvalidArgument, endpoint, field, value)
	}
	return escaped, nil
}

// validateAllowed trims whitespace from value and matches the result case-insensitively against allowed.
// If no entry matches, validateAllowed returns an error that wraps [ErrInvalidArgument].
func validateAllowed(value string, allowed []string, endpoint, field string) (string, error) {
	trimmed := strings.TrimSpace(value)
	for _, option := range allowed {
		if strings.EqualFold(trimmed, option) {
			return option, nil
		}
	}
	return "", fmt.Errorf("%w: %s %s must be one of [%s] (got %q)", ErrInvalidArgument, endpoint, field, strings.Join(allowed, ", "), value)
}

// validateDate trims whitespace from value and verifies a valid calendar date in strict YYYY-MM-DD format.
// If value is empty or malformed, validateDate returns an error that wraps [ErrInvalidArgument].
func validateDate(value, endpoint, field string) (string, error) {
	trimmed, err := validateQuery(value, endpoint, field)
	if err != nil {
		return "", err
	}
	parsed, err := time.Parse(time.DateOnly, trimmed)
	// Require exact round-trip formatting so non-padded dates or extended years fail validation.
	if err != nil || len(trimmed) != len(time.DateOnly) || parsed.Format(time.DateOnly) != trimmed {
		return "", fmt.Errorf("%w: %s %s must be in YYYY-MM-DD format (got %q)", ErrInvalidArgument, endpoint, field, value)
	}
	return trimmed, nil
}

// validateDateRange validates optional start_date and end_date values in strict YYYY-MM-DD format.
// When startSet and endSet are true, validateDateRange verifies that start_date is not after end_date.
// If validation fails, validateDateRange returns an error that wraps [ErrInvalidArgument].
func validateDateRange(start string, startSet bool, end string, endSet bool, endpoint string) (string, string, error) {
	var (
		validStart string
		validEnd   string
	)
	if startSet {
		var err error
		validStart, err = validateDate(start, endpoint, "start_date")
		if err != nil {
			return "", "", err
		}
	}
	if endSet {
		var err error
		validEnd, err = validateDate(end, endpoint, "end_date")
		if err != nil {
			return "", "", err
		}
	}
	// Strict YYYY-MM-DD strings sort chronologically in lexicographical order.
	if startSet && endSet && validStart > validEnd {
		return "", "", fmt.Errorf("%w: %s start_date (%s) must not be after end_date (%s)", ErrInvalidArgument, endpoint, validStart, validEnd)
	}
	return validStart, validEnd, nil
}

// validateOutputPointer verifies that output is a non-nil pointer for JSON decoding.
// If output is nil or not a non-nil pointer, validateOutputPointer returns an error that wraps [ErrInvalidArgument].
func validateOutputPointer(output any, endpoint string) error {
	if output == nil {
		return fmt.Errorf("%w: %s output must be a non-nil pointer", ErrInvalidArgument, endpoint)
	}
	rv := reflect.ValueOf(output)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("%w: %s output must be a non-nil pointer", ErrInvalidArgument, endpoint)
	}
	return nil
}
