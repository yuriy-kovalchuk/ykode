package config

// Secret is a value that never prints: formatting a whole Config must not spell the key it carries
type Secret string

func (s Secret) String() string {
	if s == "" {
		return "(not set)"
	}
	return "(set)"
}

// GoString covers %#v, which does not ask String.
func (s Secret) GoString() string { return s.String() }
