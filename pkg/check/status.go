package check

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Status is serialized by name rather than by its integer value. The names
// are part of the published report format: a consumer that gates an upgrade
// on "FAIL" must keep working if a status is ever inserted into the iota
// ordering here.

// MarshalJSON renders a Status as its name.
func (s Status) MarshalJSON() ([]byte, error) {
	if s.String() == "UNKNOWN" {
		return nil, fmt.Errorf("check: refusing to marshal unknown status %d", int(s))
	}
	return json.Marshal(s.String())
}

// UnmarshalJSON parses a Status from its name.
func (s *Status) UnmarshalJSON(b []byte) error {
	var name string
	if err := json.Unmarshal(b, &name); err != nil {
		return fmt.Errorf("check: status must be a string: %w", err)
	}
	parsed, err := ParseStatus(name)
	if err != nil {
		return err
	}
	*s = parsed
	return nil
}

// ParseStatus converts a status name back into a Status. It is
// case-insensitive so that hand-written fixtures and jq pipelines are not
// tripped up by case.
func ParseStatus(name string) (Status, error) {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "PASS":
		return Pass, nil
	case "WARN":
		return Warn, nil
	case "FAIL":
		return Fail, nil
	case "SKIP":
		return Skip, nil
	default:
		return Pass, fmt.Errorf("check: unknown status %q", name)
	}
}
