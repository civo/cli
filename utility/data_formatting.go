package utility

import "strings"

// BoolToYesNo returns Yes or No depending on the value of a boolean
// This wouldn't be as necessary if Go had a ternary operator
func BoolToYesNo(d bool) string {
	ret := "No"
	if d {
		ret = "Yes"
	}
	return ret
}

// GetStringMap getStringMap convert string in the format a:1,b:2,c:3
// in map[string]string, this is util for the flags StringArrayVarP
func GetStringMap(s string) map[string]string {
	entries := strings.Split(s, ",")

	m := make(map[string]string)
	for _, e := range entries {
		tokens := strings.SplitN(e, ":", 2)
		if len(tokens) != 2 {
			continue
		}
		k := strings.TrimSpace(tokens[0])
		v := strings.TrimSpace(tokens[1])
		m[k] = v
	}

	return m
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
