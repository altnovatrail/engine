package engine

import (
	"cmp"
	"slices"
	"strings"
)

// The goal for the tutor: one area, which leads to its skills across the modules of the engine that
// the choice could give now — within reach, not mastered, and not waiting for a lesson of the
// author's order —, in the order the goal takes them. A list empty in a pass leads nowhere in it;
// empty in the preview, it says that the area has nothing left within reach, and api ends the goal
// as reached.
//
// In a choice across the modules, two choices of every three are the goal's turns, the third the
// modules' turn as with no goal, so that no module loses its probes and repetitions; a turn of the
// goal comes after the lesson of an open run and consolidation, which take it, and gives the first
// skill of the area's list, unless the module of that skill is still placing the learner, which
// takes the turn as the module's own, or has its probe or its repetition on their turn.

const (
	previewSkills = 5 // the skills a preview gives at most

	// Of every goalRound choices across the modules, by the count, the first goalTurns are the goal's
	// and the rest the modules' turns.
	goalRound int64 = 3
	goalTurns int64 = 2

	// A module's choices, by its own count, through which its skills of the lowest tier come before
	// the goal, counted before the choice: past it, and not before, its probe and repetition can come.
	// Only a run of sim changes it.
	placementChoices int64 = 5
)

// goalSkill is a skill the goal leads to: its module's place in Input.Modules, its tier, and its
// view in the pass.
type goalSkill struct {
	module int
	tier   int32
	view   skillView
}

// towardGoal tells whether the goal may lead to a skill now: within reach in the pass, not
// mastered by the learner model — the goal leads to mastering it, and the repetition of a mastered
// skill keeps its own turn —, and not waiting for a lesson of the author's order, which branches
// 6–9 leave it to.
func towardGoal(v skillView) bool { return v.reachable && !v.read.Mastered && !v.awaitsLesson }

// byDepth orders the skills of the goal by depth: by tier, then by the full ID of the module, then
// of the skill, byte by byte.
func (pr prepared) byDepth(a, b goalSkill) int {
	return cmp.Or(cmp.Compare(a.tier, b.tier),
		strings.Compare(pr.in.Modules[a.module].Graph.Module, pr.in.Modules[b.module].Graph.Module),
		strings.Compare(a.view.id, b.view.id))
}

// areaList is the list of the goal's area: its skills across the modules of the engine that the
// goal may lead to now, those in progress — with evidence of their own, and not mastered — first,
// then the rest, each part by depth; none with no goal. skillsOf gives the skills with a verdict of
// the module at place i in the pass, as pr.skills reads them.
func (pr prepared) areaList(skillsOf func(i int) []skillView) []goalSkill {
	area := pr.in.Goal
	if area == "" {
		return nil
	}
	var out []goalSkill
	for i, m := range pr.in.Modules {
		areas := sortedBy(m.Areas, func(a SkillArea) string { return a.Skill })
		for _, v := range skillsOf(i) {
			if a, ok := lookup(areas, func(a SkillArea) string { return a.Skill }, v.id); ok && a.Area == area && towardGoal(v) {
				out = append(out, pr.goalSkillOf(i, v))
			}
		}
	}
	slices.SortFunc(out, func(a, b goalSkill) int {
		return cmp.Or(falseFirst(!a.view.evidence, !b.view.evidence), pr.byDepth(a, b))
	})
	return out
}

// goalSkillOf is a skill with a verdict of the module at place i, with its tier, for the list.
func (pr prepared) goalSkillOf(i int, v skillView) goalSkill {
	ms := pr.mods[i]
	k, _ := ms.at(v.id)
	return goalSkill{module: i, tier: ms.tiers[k], view: v}
}

// goalTurnOf tells whether the choice across the modules with the count n before it is a turn of
// the goal.
func goalTurnOf(n int64) bool { return n%goalRound < goalTurns }

// placing tells whether the module at place i is still placing the learner, so that a turn of the
// goal in it is the module's own turn: its trial series is not over, or, with at most
// placementChoices choices of its own before this one, a skill of its lowest tier is within reach,
// was never handed out and waits for no lesson of the author's order.
// The level the model gives a module settles on answers the learner gives across its skills; the
// goal's practice of a few skills, chosen by that level, would set learners of one truth who
// started at different levels on different paths before it settles.
func (pr prepared) placing(i int, skills []skillView) bool {
	module := pr.in.Modules[i].Graph.Module
	if !moduleReadout(pr.in, module).TrialOver {
		return true
	}
	if moduleChoices(pr.in, module) > placementChoices {
		return false
	}
	ms := pr.mods[i]
	tier := func(v skillView) int32 {
		k, _ := ms.at(v.id)
		return ms.tiers[k]
	}
	lowest := tier(slices.MinFunc(skills, func(a, b skillView) int { return cmp.Compare(tier(a), tier(b)) }))
	return slices.ContainsFunc(skills, func(v skillView) bool {
		return tier(v) == lowest && v.reachable && !v.issued && !v.awaitsLesson
	})
}

// onGoalTurn is a turn of the goal in a pass across the modules: with a goal, on a turn by the count
// of the choices across the modules, the first skill of the area's list. While the module of that
// skill is placing the learner, the turn is that module's own turn, branches 4–9, with their codes;
// else in that module the probe or the repetition on their turn come first, with their codes; else
// the lesson on the skill when there is one, else the task on it in the corridor, with
// ReasonToGoal. A skill of the list is within reach in the pass, so either gives a lesson or a
// task. Off the goal's turns, with no goal, and when the list of the pass is empty, it gives
// nothing, and the modules take the turn.
func (pr prepared) onGoalTurn(skillsOf func(i int) []skillView, second bool) (Choice, bool) {
	if pr.in.Goal == "" || !goalTurnOf(pr.in.Summary.AcrossChoices) {
		return Choice{}, false
	}
	list := pr.areaList(skillsOf)
	if len(list) == 0 {
		return Choice{}, false
	}
	s := list[0]
	if pr.placing(s.module, skillsOf(s.module)) {
		return pr.turn(s.module, skillsOf(s.module), second)
	}
	if c, ok := pr.onItsTurn(s.module, skillsOf(s.module)); ok {
		return c, true
	}
	return pr.give(s.module, s.view, ReasonToGoal)
}

// PreviewGoal gives the first skills toward the goal for the tutor, the area in.Goal: five at most,
// each once, with its module, in the order of the area's list; fewer when the list holds fewer, and
// none with no goal. With a goal, none says that the area has nothing left within reach: each of its
// skills with a verdict, across the modules of the engine, is mastered, out of reach, or waits for a
// lesson of the author's order; api then ends the goal as reached.
//
// It reads the input as Choose does, over every module of the engine, with the second pass's
// candidates — the tasks on pause too —, so that a pause after a lesson does not hide a skill;
// it does not read MapSkill, nor Summary.AcrossChoices. The list holds a skill only within reach,
// so a skill with no task in the pool api gives is in none: the pool sets which skills the preview
// leaves out, and api gives it the pool by the age category, whatever the route to AI.
// Consolidation, the probe, repetition and a module's placement are no part of it. It writes
// nothing, neither to its input nor anywhere else, and the same input gives the same preview,
// whatever the order of its lists.
//
// It refuses, with ErrInvalid, what Choose refuses, the goal's checks last: a skill twice in a
// module's areas or one its module's graph does not have, and a count of the choices across the
// modules below zero.
func PreviewGoal(in Input) ([]PreviewSkill, error) {
	pr, err := prepare(in)
	if err != nil {
		return nil, err
	}
	return pr.preview(), nil
}

// preview is PreviewGoal once the input's checks have passed.
func (pr prepared) preview() []PreviewSkill {
	list := pr.areaList(func(i int) []skillView { return pr.skills(i, true) })
	var out []PreviewSkill
	for _, s := range list[:min(len(list), previewSkills)] {
		out = append(out, PreviewSkill{Skill: s.view.id, Module: pr.in.Modules[s.module].Graph.Module})
	}
	return out
}

// checkGoal refuses, in a module, by the modules' order of IDs, a skill twice in its areas, the
// least, or one its graph does not have; and a count of the choices across the modules below zero.
func (pr prepared) checkGoal() error {
	in := pr.in
	if in.Summary.AcrossChoices < 0 {
		return invalid("the summary counts " + itoa(in.Summary.AcrossChoices) + " choices across the modules")
	}
	for _, i := range byID(len(in.Modules), func(i int) string { return in.Modules[i].Graph.Module }) {
		m := in.Modules[i]
		var skills []string
		for _, a := range m.Areas {
			skills = append(skills, a.Skill)
		}
		if id, ok := firstDuplicate(skills); ok {
			return invalid("skill " + shown(id) + " comes twice in the areas of module " + shown(m.Graph.Module))
		}
		for _, id := range sortedCopy(skills) {
			if _, ok := pr.mods[i].at(id); !ok {
				return invalid("skill " + shown(id) + " of the areas of module " + shown(m.Graph.Module) + " is not in its graph")
			}
		}
	}
	return nil
}
