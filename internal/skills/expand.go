package skills

import (
	"fmt"
	"sort"
	"strings"
)

// Expand turns /skill:name [arguments] into the selected skill's instructions.
func Expand(prompt string, catalog []Skill) (string, error) {
	if !strings.HasPrefix(prompt, "/skill:") {
		return prompt, nil
	}
	rest := strings.TrimPrefix(prompt, "/skill:")
	name, args := invocation(rest)
	if name == "" {
		return "", fmt.Errorf("usage: /skill:name [arguments]")
	}
	for _, skill := range catalog {
		if skill.Name != name {
			continue
		}
		block := fmt.Sprintf(`<skill name="%s" location="%s">

%s
</skill>`, escape(skill.Name), escape(skill.Path), skill.Body)
		if args != "" {
			block += "\n\n" + args
		}
		return block, nil
	}
	return "", fmt.Errorf("unknown skill %q; use /skills to list available skills", name)
}

// invocation splits a skill name from the user's arguments at the first whitespace.
func invocation(rest string) (string, string) {
	at := strings.IndexAny(rest, " \t\r\n")
	if at < 0 {
		return rest, ""
	}
	return rest[:at], strings.TrimSpace(rest[at+1:])
}

// List describes the global catalog without loading any skill body.
func List(catalog []Skill) string {
	if len(catalog) == 0 {
		return "skills: none found\n"
	}
	ordered := append([]Skill(nil), catalog...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	rows := []string{"skills:"}
	for _, skill := range ordered {
		description := strings.Join(strings.Fields(skill.Description), " ")
		rows = append(rows, fmt.Sprintf("  /skill:%s  %s", skill.Name, description))
	}
	return strings.Join(rows, "\n") + "\n"
}

var xmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	"\"", "&quot;",
	"'", "&apos;",
)

func escape(text string) string { return xmlEscaper.Replace(text) }
