package engine

import (
	"cmp"
	"math"
	"slices"
	"strings"

	learnermodel "github.com/altnovatrail/learner-model"
)

// Lessons, the author's order and nothing to give: the order of the lessons, the lesson on a skill,
// branch 1 — the lesson of an open run —, branch 6a — the author's order —, and the skill chosen on
// the map without a verdict.

// moduleSkills is what the lessons read of the graph of a module: its skills by ID, sorted, with
// the assessability and the tier of each, and the skills of the module each needs through its
// prerequisites, sorted.
type moduleSkills struct {
	ids    []string
	assess []learnermodel.Assessability
	tiers  []int32
	needs  [][]string
}

func newModuleSkills(g learnermodel.Graph) moduleSkills {
	skills := sortedBy(g.Skills, func(s learnermodel.Skill) string { return s.ID })
	ms := moduleSkills{
		ids: make([]string, len(skills)), assess: make([]learnermodel.Assessability, len(skills)),
		tiers: make([]int32, len(skills)), needs: make([][]string, len(skills)),
	}
	for k, s := range skills {
		ms.ids[k], ms.assess[k], ms.tiers[k] = s.ID, s.Assessability, s.Tier
	}
	for k := range skills {
		seen := make([]bool, len(skills))
		stack := []int{k}
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, p := range skills[v].Prerequisites {
				if j, ok := ms.at(p); ok && !seen[j] {
					seen[j] = true
					stack = append(stack, j)
				}
			}
		}
		for j, s := range seen {
			if s {
				ms.needs[k] = append(ms.needs[k], ms.ids[j])
			}
		}
	}
	return ms
}

func (ms moduleSkills) at(id string) (int, bool) { return slices.BinarySearch(ms.ids, id) }

// verdict tells whether a skill of the module has the assessability verdict.
func (ms moduleSkills) verdict(id string) bool {
	k, ok := ms.at(id)
	return ok && ms.assess[k] == learnermodel.AssessabilityVerdict
}

// authorOrder tells whether a lesson of these skills goes by the author's order: not all of its
// skills have a verdict, a mixed one too.
func (ms moduleSkills) authorOrder(skills []string) bool {
	return slices.ContainsFunc(skills, func(s string) bool { return !ms.verdict(s) })
}

// after tells whether a lesson of the skills a comes after one of the skills b, as the module
// format has it: a skill of a needs, through its prerequisites among the module's skills, a skill
// of b that is not one of a's own. An anchor skill orders nothing.
func (ms moduleSkills) after(a, b []string) bool {
	for _, x := range a {
		k, ok := ms.at(x)
		if !ok {
			continue
		}
		for _, y := range b {
			if _, needs := slices.BinarySearch(ms.needs[k], y); needs && !slices.Contains(a, y) {
				return true
			}
		}
	}
	return false
}

// tier gives the tier of a lesson of these skills: the least of theirs, each computed from the
// graph by the module format.
func (ms moduleSkills) tier(skills []string) int32 {
	t := int32(math.MaxInt32)
	for _, s := range skills {
		if k, ok := ms.at(s); ok {
			t = min(t, ms.tiers[k])
		}
	}
	return t
}

// lessonAt is a lesson — or the lesson of a run — among those whose first in the order of the
// lessons is sought: its module's place in Input.Modules, its full ID and its skills.
type lessonAt struct {
	module int
	id     string
	skills []string
}

// firstLesson gives the first of the lessons in the order of the lessons. Of each module's, the
// first is one that comes after no other of them, of the least tier, then by ID byte by byte; of
// the modules' firsts, by full ID: the lessons of two modules are not ordered, and each module's
// tiers are its own. The runs of one module on a package before may each come after another by
// the graph of the current one; with none that comes after no other, its first is by tier and ID
// among them all.
func (pr prepared) firstLesson(ls []lessonAt) (lessonAt, bool) {
	comesAfter := func(l lessonAt) bool {
		return slices.ContainsFunc(ls, func(o lessonAt) bool { return o.module == l.module && pr.mods[l.module].after(l.skills, o.skills) })
	}
	var firsts []lessonAt
	for _, l := range ls {
		ms := pr.mods[l.module]
		if comesAfter(l) && slices.ContainsFunc(ls, func(o lessonAt) bool { return o.module == l.module && !comesAfter(o) }) {
			continue
		}
		j := slices.IndexFunc(firsts, func(f lessonAt) bool { return f.module == l.module })
		switch {
		case j < 0:
			firsts = append(firsts, l)
		case cmp.Or(cmp.Compare(ms.tier(l.skills), ms.tier(firsts[j].skills)), strings.Compare(l.id, firsts[j].id)) < 0:
			firsts[j] = l
		}
	}
	if len(firsts) == 0 {
		return lessonAt{}, false
	}
	return slices.MinFunc(firsts, func(a, b lessonAt) int { return strings.Compare(a.id, b.id) }), true
}

// isPassed tells whether a lesson has a run that ended "passed", on any package; isRunning,
// whether it has an open run.
func (pr prepared) isPassed(lesson string) bool {
	_, found := slices.BinarySearch(pr.passed, lesson)
	return found
}

func (pr prepared) isRunning(lesson string) bool {
	_, found := slices.BinarySearch(pr.running, lesson)
	return found
}

// isIssued tells whether a skill was handed out before, by the summary.
func (pr prepared) isIssued(skill string) bool {
	_, found := slices.BinarySearch(pr.issued, skill)
	return found
}

// lastPassed gives when the latest run of a lesson that ended "passed" ended.
func (pr prepared) lastPassed(lesson string) int64 {
	var at int64
	found := false
	for _, r := range pr.in.Runs {
		if r.Lesson == lesson && r.End == RunPassed && (!found || r.EndedAt > at) {
			at, found = r.EndedAt, true
		}
	}
	return at
}

// suits tells whether a lesson suits a band: the band is one of its tasks', or it has no task.
func suits(l Lesson, band int32) bool {
	return len(l.Tasks) == 0 || slices.ContainsFunc(l.Tasks, func(t learnermodel.Task) bool { return t.Band.Place == band })
}

// lessonOnSkill gives the lesson on a skill with a verdict of the module at place i: a lesson not
// passed and with no open run, whose skills all have a verdict and are open — on the map, whatever
// their state, as the map's tasks are —, the skill among them, and which suits the band of the
// skill's recommended task; with no recommended task, any. Off the map, a lesson that names another
// skill which awaits its lesson of the author's order is none: that skill comes by that lesson. Of
// several, the first in the order of the lessons.
func (pr prepared) lessonOnSkill(i int, skill string, rec candidate, hasRec, onMap bool) (string, bool) {
	ms := pr.mods[i]
	var ls []lessonAt
	for _, l := range pr.in.Modules[i].Lessons {
		if !slices.Contains(l.Skills, skill) || pr.isPassed(l.ID) || pr.isRunning(l.ID) || ms.authorOrder(l.Skills) ||
			!onMap && slices.ContainsFunc(l.Skills, func(s string) bool { return !pr.isOpen(s) || s != skill && !pr.isIssued(s) && pr.awaitsLesson(i, s) }) ||
			hasRec && !suits(l, rec.band) {
			continue
		}
		ls = append(ls, lessonAt{i, l.ID, l.Skills})
	}
	l, ok := pr.firstLesson(ls)
	return l.id, ok
}

// awaitsLesson tells whether a lesson of the author's order not passed teaches a skill of the
// module at place i: a skill with a verdict not handed out comes by that lesson, and branches 6–9
// do not take it.
func (pr prepared) awaitsLesson(i int, skill string) bool {
	ms := pr.mods[i]
	return slices.ContainsFunc(pr.in.Modules[i].Lessons, func(l Lesson) bool {
		return slices.Contains(l.Skills, skill) && ms.authorOrder(l.Skills) && !pr.isPassed(l.ID)
	})
}

// openRun is branch 1, the lesson of an open run of a module of the engine, with the code
// REASON_CODE_OPEN_RUN: of several, the first in the order of the lessons, read by the skills of
// the run, which may be on a package before. It does not give the run whose segment's attempt the
// learner has just left, asking for something else; on the map it gives only the run of a lesson
// that teaches the skill chosen there.
func (pr prepared) openRun() (Choice, bool) {
	in := pr.in
	var ls []lessonAt
	for _, r := range in.Runs {
		i := slices.IndexFunc(in.Modules, func(m Module) bool { return strings.HasPrefix(r.Lesson, m.Graph.Module+"/") })
		if r.End != RunOpen || i < 0 || in.HasLast && in.Last.Left && in.Last.InLesson && in.Last.Lesson == r.Lesson ||
			in.MapSkill != "" && !slices.Contains(r.Skills, in.MapSkill) {
			continue
		}
		ls = append(ls, lessonAt{i, r.Lesson, r.Skills})
	}
	if l, ok := pr.firstLesson(ls); ok {
		return Choice{Kind: ChoiceLesson, ID: l.id, Reason: ReasonOpenRun}, true
	}
	return Choice{}, false
}

// authorOrder is branch 6a in the module at place i, with the code REASON_CODE_AUTHOR_ORDER: the
// first lesson of the author's order not passed and with no open run, all of whose lessons of the
// author's order it comes after are passed. A lesson whose skills all have a verdict holds none
// back: it is given on the new and by band.
func (pr prepared) authorOrder(i int) (Choice, bool) {
	ms := pr.mods[i]
	m := pr.in.Modules[i]
	waits := func(skills []string) bool {
		return slices.ContainsFunc(m.Lessons, func(o Lesson) bool {
			return ms.authorOrder(o.Skills) && !pr.isPassed(o.ID) && ms.after(skills, o.Skills)
		})
	}
	var ls []lessonAt
	for _, l := range m.Lessons {
		if ms.authorOrder(l.Skills) && !pr.isPassed(l.ID) && !pr.isRunning(l.ID) && !waits(l.Skills) {
			ls = append(ls, lessonAt{i, l.ID, l.Skills})
		}
	}
	if l, ok := pr.firstLesson(ls); ok {
		return Choice{Kind: ChoiceLesson, ID: l.id, Reason: ReasonAuthorOrder}, true
	}
	return Choice{}, false
}

// lessonsOn splits the lessons of the module at place i that teach a skill into those not passed
// and those passed, leaving out a lesson with an open run, which is branch 1's.
func (pr prepared) lessonsOn(i int, skill string) (fresh, passed []lessonAt) {
	for _, l := range pr.in.Modules[i].Lessons {
		if !slices.Contains(l.Skills, skill) || pr.isRunning(l.ID) {
			continue
		}
		if pr.isPassed(l.ID) {
			passed = append(passed, lessonAt{i, l.ID, l.Skills})
		} else {
			fresh = append(fresh, lessonAt{i, l.ID, l.Skills})
		}
	}
	return fresh, passed
}

// passedLongestAgo gives, of lessons passed, the one whose latest run "passed" ended longest ago,
// then by ID, for a new run.
func (pr prepared) passedLongestAgo(passed []lessonAt) lessonAt {
	return slices.MinFunc(passed, func(a, b lessonAt) int {
		return cmp.Or(cmp.Compare(pr.lastPassed(a.id), pr.lastPassed(b.id)), strings.Compare(a.id, b.id))
	})
}

// mapLessonAgain is the last step of the skill chosen on the map with a verdict, in the module at
// place i, when no lesson on the skill and no task on it is left: a lesson not passed that teaches
// it — of the author's order, or of another band than the skill's recommended task on pause —, in
// the order of the lessons; and on the second pass, after the tasks on pause, the lesson passed
// longest ago, by a new run, as mapAuthor gives one. So the learner's choice gives something while
// the lessons hold one.
func (pr prepared) mapLessonAgain(i int, skill string, second bool) (Choice, bool) {
	fresh, passed := pr.lessonsOn(i, skill)
	if l, ok := pr.firstLesson(fresh); ok {
		return Choice{Kind: ChoiceLesson, ID: l.id, Reason: ReasonSkillChosen}, true
	}
	if !second || len(passed) == 0 {
		return Choice{}, false
	}
	return Choice{Kind: ChoiceLesson, ID: pr.passedLongestAgo(passed).id, Reason: ReasonSkillChosen}, true
}

// mapAuthor is the skill chosen on the map without a verdict, in the module at place i, with the
// code REASON_CODE_SKILL_CHOSEN: a lesson not passed that teaches it, without waiting for those it
// comes after, since the learner chose the skill; else the lesson of it whose latest run "passed"
// ended longest ago, by a new run. A lesson with an open run is branch 1's.
func (pr prepared) mapAuthor(i int, skill string) (Choice, bool) {
	fresh, passed := pr.lessonsOn(i, skill)
	if l, ok := pr.firstLesson(fresh); ok {
		return Choice{Kind: ChoiceLesson, ID: l.id, Reason: ReasonSkillChosen}, true
	}
	if len(passed) > 0 {
		return Choice{Kind: ChoiceLesson, ID: pr.passedLongestAgo(passed).id, Reason: ReasonSkillChosen}, true
	}
	return Choice{}, false
}
