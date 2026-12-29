package utility

import (
	"fmt"
	"strings"
)

// BoolToYesNo returns Yes or No depending on the value of a boolean
// This wouldn't be as necessary if Go had a ternary operator
func BoolToYesNo(d bool) string {
	ret := "No"
	if d {
		ret = "Yes"
	}
	return ret
}

// GetStringMap converts a string in the format a:1,b:2,c:3 to map[string]string.
// An entry without a colon is rejected so that a typo in a flag fails loudly.
func GetStringMap(s string) (map[string]string, error) {
	m := make(map[string]string)
	if strings.TrimSpace(s) == "" {
		return m, nil
	}

	for _, e := range strings.Split(s, ",") {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		tokens := strings.SplitN(e, ":", 2)
		if len(tokens) != 2 {
			return nil, fmt.Errorf("invalid entry '%s', expected key:value", e)
		}
		k := strings.TrimSpace(tokens[0])
		v := strings.TrimSpace(tokens[1])
		m[k] = v
	}

	return m, nil
}

// SliceToString converts a slice of strings to a single string, with elements separated by a comma and a space.
func SliceToString(slice []string) string {
	if len(slice) == 0 {
		return ""
	}
	result := slice[0]
	for _, element := range slice[1:] {
		result += ", " + element
	}

	return result
}
