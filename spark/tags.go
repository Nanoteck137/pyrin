package spark

import "strings"

// FindStruct returns the named structure from the API spec.
func (s *APISpec) FindStruct(name string) (StructType, bool) {
	for _, st := range s.Structures {
		if st.Name == name {
			return st, true
		}
	}
	return StructType{}, false
}

// TagName returns the name portion of a struct tag value such as
// "page,default=0" or "-".
func TagName(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ",")
	name := strings.TrimSpace(parts[0])
	if name == "-" {
		return ""
	}
	return name
}

// TagDefault returns the value of a default=<value> tag option.
func TagDefault(raw string) string {
	parts := strings.Split(raw, ",")
	for _, part := range parts[1:] {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "default=") {
			return strings.TrimPrefix(part, "default=")
		}
	}
	return ""
}
