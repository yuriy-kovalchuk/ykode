package agent

import (
	"sort"
	"strings"

	"github.com/yuriy-kovalchuk/ykode/internal/skills"
)

const skillCommandPrefix = "/skill:"

// expandSkill loads a skill only when the user explicitly names it.
func (a *Agent) expandSkill(prompt string) (string, error) {
	return skills.Expand(prompt, a.opts.Skills)
}

// SkillsLine lists the global catalog without adding it to the system prompt.
func (a *Agent) SkillsLine() string { return skills.List(a.opts.Skills) }

// SkillSuggestions returns the loaded skills that match a skill command prefix.
func (a *Agent) SkillSuggestions(typed string) []CommandSpec {
	if strings.ContainsAny(typed, " \n") ||
		(typed != "/skill" && !strings.HasPrefix(typed, skillCommandPrefix)) {
		return nil
	}
	var list []CommandSpec
	for _, skill := range a.opts.Skills {
		name := skillCommandPrefix + skill.Name
		if !strings.HasPrefix(name, typed) {
			continue
		}
		list = append(list, CommandSpec{
			Name: name,
			Args: "[arguments]",
			Note: strings.Join(strings.Fields(skill.Description), " "),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}
