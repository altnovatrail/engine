package engine

import (
	"cmp"
	"slices"
	"strings"

	learnermodel "github.com/altnovatrail/learner-model"
)

// The goal for the tutor: which skills each item of the goal leads to, in the order the goal
// takes them, and the turns of its items. An area leads to its skills in every module of the
// engine; a skill to its prerequisites of its module not mastered, then to itself; a skill the
// current version of its module retired, to the skills that replaced it. A list holds only the
// skills the choice could give now — within reach, not mastered, and not waiting for a lesson of
// the author's order — so an item whose list is empty leads nowhere this time, and its turn goes
// to the next item.
//
// In a choice across the modules, two choices of every three are the goal's turns, the third the
// modules' turn as with no goal, so that no module loses its probes and repetitions; a turn of the
// goal comes after the lesson of an open run and consolidation, which take it, and gives the first
// skill of its item's list, unless the module of that skill is still placing the learner, which
// takes the turn as the module's own, or has its probe or its repetition on their turn.

const (
	goalItemsMost = 3 // the most items a goal has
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

// goalSkill is a skill an item of the goal leads to: its module's place in Input.Modules, its tier,
// and its view in the pass.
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

// goalLists gives the list of each item of the goal, by the item's place in Input.Goal: the skills
// it leads to now, in the order the goal takes them. skillsOf gives the skills with a verdict of
// the module at place i in the pass, as pr.skills reads them.
func (pr prepared) goalLists(skillsOf func(i int) []skillView) [][]goalSkill {
	lists := make([][]goalSkill, len(pr.in.Goal))
	for k, item := range pr.in.Goal {
		if item.Area != "" {
			lists[k] = pr.areaList(item.Area, skillsOf)
		} else {
			lists[k] = pr.skillList(item.Skill, skillsOf)
		}
	}
	return lists
}

// byDepth orders the skills of the goal by depth: by tier, then by the full ID of the module, then
// of the skill, byte by byte.
func (pr prepared) byDepth(a, b goalSkill) int {
	return cmp.Or(cmp.Compare(a.tier, b.tier),
		strings.Compare(pr.in.Modules[a.module].Graph.Module, pr.in.Modules[b.module].Graph.Module),
		strings.Compare(a.view.id, b.view.id))
}

// areaList is the list of an area: its skills across the modules of the engine, those in progress
// — with evidence of their own, and not mastered — first, then the rest, each part by depth.
func (pr prepared) areaList(area string, skillsOf func(i int) []skillView) []goalSkill {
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

// skillList is the list of a skill: its prerequisites of its module not mastered, through their
// prerequisites too, by depth, then the skill itself; a skill mastered leads nowhere, its
// prerequisites neither, since the goal is reached. A skill its module's current version retired
// leads to the skills that replaced it, by the graph's retired skills, one step, as the learner
// model carries the progress: the prerequisites of those not mastered, then them, by depth. A
// skill of no module of the engine leads nowhere. An anchor skill is no prerequisite of the list:
// whether it holds a skill back is the rule "open", and a skill it holds is out of reach.
func (pr prepared) skillList(skill string, skillsOf func(i int) []skillView) []goalSkill {
	for _, i := range byID(len(pr.in.Modules), func(i int) string { return pr.in.Modules[i].Graph.Module }) {
		m, ms := pr.in.Modules[i], pr.mods[i]
		if !strings.HasPrefix(skill, m.Graph.Module+"/") {
			continue
		}
		targets := []string{skill}
		if _, ok := ms.at(skill); !ok {
			retired := sortedBy(m.Graph.Retired, func(r learnermodel.RetiredSkill) string { return r.ID })
			r, found := lookup(retired, func(r learnermodel.RetiredSkill) string { return r.ID }, skill)
			if !found {
				continue
			}
			targets = sortedCopy(r.ReplacedBy)
		}
		views := skillsOf(i)
		mastered := func(id string) bool {
			j := slices.IndexFunc(views, func(v skillView) bool { return v.id == id })
			return j >= 0 && views[j].read.Mastered
		}
		var needs []string
		for _, t := range targets {
			if k, ok := ms.at(t); ok && !mastered(t) {
				needs = append(needs, ms.needs[k]...)
			}
		}
		needs = slices.DeleteFunc(slices.Compact(sortedCopy(needs)), func(id string) bool { return slices.Contains(targets, id) })
		pick := func(ids []string) []goalSkill {
			var out []goalSkill
			for _, v := range views {
				if towardGoal(v) && slices.Contains(ids, v.id) {
					out = append(out, pr.goalSkillOf(i, v))
				}
			}
			slices.SortFunc(out, pr.byDepth)
			return out
		}
		return slices.Concat(pick(needs), pick(targets))
	}
	return nil
}

// goalSkillOf is a skill with a verdict of the module at place i, with its tier, for the lists.
func (pr prepared) goalSkillOf(i int, v skillView) goalSkill {
	ms := pr.mods[i]
	k, _ := ms.at(v.id)
	return goalSkill{module: i, tier: ms.tiers[k], view: v}
}

// goalQueue gives the turns of the goal's items, by their places in the goal: one item [0], two
// [0, 1], three [0, 1, 0, 2] — the first item every other turn, the rest by turns.
func goalQueue(items int) []int {
	switch {
	case items <= 0:
		return nil
	case items == 1:
		return []int{0}
	case items == 2:
		return []int{0, 1}
	}
	return []int{0, 1, 0, 2}
}

// goalTurn gives the item of the goal whose list the goal's turn k takes, turns counted from zero:
// the item at k in the queue, round, and when its list is empty the next in the queue whose list
// is not; false when every list is empty.
func goalTurn(lists [][]goalSkill, k int64) (int, bool) {
	q := goalQueue(len(lists))
	if len(q) == 0 {
		return 0, false
	}
	at := int(k % int64(len(q)))
	if at < 0 {
		at += len(q)
	}
	for step := range len(q) {
		if item := q[(at+step)%len(q)]; len(lists[item]) > 0 {
			return item, true
		}
	}
	return 0, false
}

// goalTurnOf tells whether the choice across the modules with the count n before it is a turn of
// the goal, and which: the turns of the goal before it, counted from zero.
func goalTurnOf(n int64) (int64, bool) {
	return goalTurns*(n/goalRound) + n%goalRound, n%goalRound < goalTurns
}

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
// of the choices across the modules, the first skill of the list whose item the turn takes. While
// the module of that skill is placing the learner, the turn is that module's own turn, branches
// 4–9, with their codes; else in that module the probe or the repetition on their turn come first,
// with their codes; else the lesson on the skill when there is one, else the task on it in the
// corridor, with ReasonToGoal and the item's number. A skill of a list is within reach in the pass,
// so either gives a lesson or a task. Off the goal's turns, with no goal, and when every list of
// the pass is empty, it gives nothing, and the modules take the turn.
func (pr prepared) onGoalTurn(skillsOf func(i int) []skillView, second bool) (Choice, bool) {
	k, turn := goalTurnOf(pr.in.Summary.AcrossChoices)
	if len(pr.in.Goal) == 0 || !turn {
		return Choice{}, false
	}
	lists := pr.goalLists(skillsOf)
	item, ok := goalTurn(lists, k)
	if !ok {
		return Choice{}, false
	}
	s := lists[item][0]
	if pr.placing(s.module, skillsOf(s.module)) {
		return pr.turn(s.module, skillsOf(s.module), second)
	}
	if c, ok := pr.onItsTurn(s.module, skillsOf(s.module)); ok {
		return c, true
	}
	c, _ := pr.give(s.module, s.view, ReasonToGoal)
	c.Item = int32(item + 1)
	return c, true
}

// PreviewGoal gives the first skills toward the goal for the tutor, in.Goal: five at most, each
// once, with its module and the number of the goal's item it leads to, in the order the turns of
// the goal's items take them from the queue's first turn, a turn taking the first skill of its
// item's list not given before it in the preview. It gives none when the goal has no items, and
// fewer than five when the lists hold fewer.
//
// It reads the input as Choose does, over every module of the engine, with the second pass's
// candidates — the tasks on pause too —, so that a pause after a lesson does not hide a skill;
// it does not read MapSkill, nor Summary.AcrossChoices. A list holds a skill only within reach,
// so a skill with no task in the pool api gives is in none: the pool sets which skills the
// preview leaves out. Consolidation, the probe, repetition and a module's placement are no part
// of it. It writes nothing, neither to its input nor anywhere else, and the same input gives the
// same preview, whatever the order of its lists.
//
// It refuses, with ErrInvalid, what Choose refuses, the goal's checks last: a goal of more than
// three items, an item that names neither an area nor a skill or both, an item twice, a skill twice
// in a module's areas or one its module's graph does not have, a retired skill twice in a graph,
// and a count of the choices across the modules below zero.
func PreviewGoal(in Input) ([]PreviewSkill, error) {
	pr, err := prepare(in)
	if err != nil {
		return nil, err
	}
	return pr.preview(), nil
}

// preview is PreviewGoal once the input's checks have passed.
func (pr prepared) preview() []PreviewSkill {
	in := pr.in
	views := make([][]skillView, len(in.Modules))
	read := make([]bool, len(in.Modules))
	skillsOf := func(i int) []skillView {
		if !read[i] {
			views[i], read[i] = pr.skills(i, true), true
		}
		return views[i]
	}
	lists := pr.goalLists(skillsOf)
	var out []PreviewSkill
	for k := int64(0); len(out) < previewSkills; k++ {
		item, ok := goalTurn(lists, k)
		if !ok {
			break
		}
		s := lists[item][0]
		out = append(out, PreviewSkill{Skill: s.view.id, Module: in.Modules[s.module].Graph.Module, Item: int32(item + 1)})
		for j := range lists {
			lists[j] = slices.DeleteFunc(lists[j], func(g goalSkill) bool { return g.view.id == s.view.id })
		}
	}
	return out
}

// checkGoal refuses a goal of more than three items, an item that names neither an area nor a
// skill or both, by its place, and an item twice, the least; in a module, by the modules' order of
// IDs, a skill twice in its areas or one its graph does not have, and a retired skill twice in its
// graph, the least, which would make a retired skill's list hang on the order of the input; and a
// count of the choices across the modules below zero.
func (pr prepared) checkGoal() error {
	in := pr.in
	if in.Summary.AcrossChoices < 0 {
		return invalid("the summary counts " + itoa(in.Summary.AcrossChoices) + " choices across the modules")
	}
	if len(in.Goal) > goalItemsMost {
		return invalid("the goal has " + itoa(int64(len(in.Goal))) + " items, more than " + itoa(goalItemsMost))
	}
	var keys []string
	for k, item := range in.Goal {
		if (item.Area == "") == (item.Skill == "") {
			return invalid("item " + itoa(int64(k+1)) + " of the goal names neither an area nor a skill, or both")
		}
		if item.Area != "" {
			keys = append(keys, "area "+shown(item.Area))
		} else {
			keys = append(keys, "skill "+shown(item.Skill))
		}
	}
	if key, ok := firstDuplicate(keys); ok {
		return invalid(key + " comes twice in the goal")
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
		var retired []string
		for _, r := range m.Graph.Retired {
			retired = append(retired, r.ID)
		}
		if id, ok := firstDuplicate(retired); ok {
			return invalid("retired skill " + shown(id) + " comes twice in the graph of module " + shown(m.Graph.Module))
		}
	}
	return nil
}
