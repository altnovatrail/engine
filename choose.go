package engine

import (
	"cmp"
	"slices"
	"strings"

	learnermodel "github.com/altnovatrail/learner-model"
)

// Choose picks what the learner is given next, and the reason code of the choice. It refuses, with
// ErrInvalid, an input whose rules it relies on are broken: a module, a task of the pool or a
// lesson twice by ID; a skill of a graph, a task of the pool or a lesson that is not its module's
// by ID; a skill of a lesson that is not in the graph of its module; the traps of an item twice, or
// at a place where its task has no item; a run's end outside its list, an open run with a time of
// its end, and two open runs of one lesson; a skill, a module or a task twice in the summary, and a
// reason code of the summary outside its list; a skill twice in the results of the last attempt,
// and a result with first right verdicts fewer than none or more than its first verdicts; a module
// of the engine with no reading of the learner model, and an anchor skill a graph names with none
// or with a status off its list; a candidate task the reading refuses, or one with the P of an
// item outside [0, 1], NaN and the infinities included; and what the goal's checks refuse, as
// PreviewGoal says. The checks run in one order and each names the least ID that breaks it, so that
// the order of the input's lists does not change the error either.
//
// Choose runs the rule: the lesson of an open run; then on the skill chosen on the map, or in "My
// subjects" — consolidation in the module of the last closed attempt, then, on a turn of the goal
// for the tutor, the first skill of its area, then the modules in turn, with the repetition, the
// lessons on the new and the author's order —; then a second pass with the tasks on pause, and
// gives a lesson or a task with the code of its branch, or nothing to give. Two choices across the
// modules of every three, by Summary.AcrossChoices, are the goal's turns, and the third is the
// modules' turn as with no goal.
func Choose(in Input) (Choice, error) {
	pr, err := prepare(in)
	if err != nil {
		return Choice{}, err
	}
	return pr.choose(), nil
}

// prepared is the input once its checks have passed, with what the rule reads beside it.
type prepared struct {
	in Input
	// The tasks of each module's pool with their P, by the module's place in Input.Modules and the
	// task's in its pool, read once a choice; and the skills primary in them, with the places of
	// their tasks.
	pools   [][]poolTask
	bySkill [][]skillTasks
	open    []string // the open skills of the modules of the engine, by full ID, sorted
	// The tasks whose solution went to the device, by ID, sorted.
	solutions []TaskSolution
	mods      []moduleSkills // what the lessons read of each module's graph, by place
	// The lessons with a run that ended "passed", and those with an open run, sorted.
	passed, running []string
	// The skills a run that ended "passed" names, and those primary in a task of an attempt closed
	// by "Done", sorted: a prerequisite with a rubric or none is counted by them.
	passedSkills, doneSkills []string
	// The skills whose tasks are passed, by the summary, sorted: a prerequisite with a verdict is
	// counted by them as by "mastered".
	tasksPassed []string
	// The skills handed out before, by the summary, sorted; and the latest "Done" of each task with a
	// rubric, by task, sorted.
	issued []string
	done   []RubricDone
}

// ready puts what the rule reads beside the input: the P of the candidates, the tasks of the pools
// by skill, what the lessons read of the graphs and the runs, and the open skills.
func ready(in Input, p [][]learnermodel.TaskReadout) prepared {
	return readyBy(in, p, tasksByID(in))
}

// readyBy is ready with the tasks of the pools by ID, which prepare has already.
func readyBy(in Input, p [][]learnermodel.TaskReadout, tasks []at) prepared {
	pr := prepared{in: in, solutions: sortedBy(in.Summary.Tasks, func(t TaskSolution) string { return t.Task })}
	order := make([][]int, len(in.Modules)) // the places of each pool's tasks by ID
	for _, a := range tasks {
		order[a.module] = append(order[a.module], a.item)
	}
	for i, m := range in.Modules {
		pr.mods = append(pr.mods, newModuleSkills(m.Graph))
		pool := make([]poolTask, len(m.Pool))
		for j := range m.Pool {
			pool[j] = newPoolTask(&m.Pool[j], p[i][j])
		}
		pr.pools = append(pr.pools, pool)
		pr.bySkill = append(pr.bySkill, bySkill(pool, order[i]))
	}
	for _, r := range in.Runs {
		switch r.End {
		case RunPassed:
			pr.passed = append(pr.passed, r.Lesson)
			pr.passedSkills = append(pr.passedSkills, r.Skills...)
		case RunOpen:
			pr.running = append(pr.running, r.Lesson)
		}
	}
	// The task of an attempt closed by "Done" is read by its description in a pool or a lesson of
	// the modules of the engine: one found in neither counts for nothing.
	for _, d := range sortedBy(in.RubricDone, func(d RubricDone) string { return d.Task }) {
		if k := len(pr.done) - 1; k >= 0 && pr.done[k].Task == d.Task {
			pr.done[k].At = max(pr.done[k].At, d.At)
		} else {
			pr.done = append(pr.done, d)
		}
	}
	for i, m := range in.Modules {
		for _, t := range pr.pools[i] {
			if pr.isDone(t.c.Task.ID) {
				pr.doneSkills = append(pr.doneSkills, t.primaries...)
			}
		}
		for _, l := range m.Lessons {
			for _, t := range l.Tasks {
				if pr.isDone(t.ID) {
					pr.doneSkills = append(pr.doneSkills, primaries(t)...)
				}
			}
		}
	}
	for _, s := range in.Summary.Skills {
		if s.Issued {
			pr.issued = append(pr.issued, s.Skill)
		}
		if s.TasksPassed {
			pr.tasksPassed = append(pr.tasksPassed, s.Skill)
		}
	}
	for _, s := range []*[]string{&pr.passed, &pr.running, &pr.passedSkills, &pr.doneSkills, &pr.issued, &pr.tasksPassed} {
		*s = slices.Compact(sortedCopy(*s))
	}
	pr.open = pr.openSkills()
	return pr
}

// isOpen tells whether a skill of the modules of the engine is open.
func (pr prepared) isOpen(id string) bool {
	_, found := slices.BinarySearch(pr.open, id)
	return found
}

func prepare(in Input) (prepared, error) {
	// The tasks of the pools by ID, once: three checks and the reading of P go in that order.
	tasks := tasksByID(in)
	byTasks := func(check func(Input, []at) error) func(Input) error {
		return func(in Input) error { return check(in, tasks) }
	}
	for _, check := range []func(Input) error{
		byTasks(checkIDs), byTasks(checkOwnModule), checkLessonSkills, byTasks(checkTraps), checkRuns, checkSummary, checkResults, checkReadout, checkAnchors,
	} {
		if err := check(in); err != nil {
			return prepared{}, err
		}
	}
	p, err := probabilities(in, tasks)
	if err != nil {
		return prepared{}, err
	}
	pr := readyBy(in, p, tasks)
	if err := pr.checkGoal(); err != nil {
		return prepared{}, err
	}
	return pr, nil
}

// checkIDs refuses a module, a task of the pool or a lesson twice by its full ID, across the
// modules. The tasks come by ID, so the least that comes twice is the first beside its equal.
func checkIDs(in Input, tasks []at) error {
	var modules, lessons []string
	for _, m := range in.Modules {
		modules = append(modules, m.Graph.Module)
		for _, l := range m.Lessons {
			lessons = append(lessons, l.ID)
		}
	}
	taskID := func(a at) string { return in.Modules[a.module].Pool[a.item].Task.ID }
	if id, ok := firstDuplicate(modules); ok {
		return invalid("module " + shown(id) + " comes twice")
	}
	for k := 1; k < len(tasks); k++ {
		if id := taskID(tasks[k]); id == taskID(tasks[k-1]) {
			return invalid("task of the pool " + shown(id) + " comes twice")
		}
	}
	if id, ok := firstDuplicate(lessons); ok {
		return invalid("lesson " + shown(id) + " comes twice")
	}
	return nil
}

// checkOwnModule refuses a skill of a graph, a task of the pool or a lesson whose full ID does not
// begin with its module's: the learner model reads a candidate by the module its ID names, and the
// candidate would get the P of another module's graph; and the rule reads the skills of all the
// modules together — the skill chosen on the map, the anchor skills —, where a skill of two
// modules would be read by the order of the modules.
func checkOwnModule(in Input, tasks []at) error {
	graphs := acrossModules(in, func(m Module) int { return len(m.Graph.Skills) }, func(m Module, j int) string { return m.Graph.Skills[j].ID })
	for _, at := range graphs {
		m := in.Modules[at.module]
		if id := m.Graph.Skills[at.item].ID; !strings.HasPrefix(id, m.Graph.Module+"/") {
			return invalid("skill " + shown(id) + " of the graph of module " + shown(m.Graph.Module) + " is not that module's")
		}
	}
	for _, at := range tasks {
		m := in.Modules[at.module]
		if id := m.Pool[at.item].Task.ID; !strings.HasPrefix(id, m.Graph.Module+"/") {
			return invalid("task " + shown(id) + " of the pool of module " + shown(m.Graph.Module) + " is not that module's")
		}
	}
	for _, at := range lessonsByID(in) {
		m := in.Modules[at.module]
		if id := m.Lessons[at.item].ID; !strings.HasPrefix(id, m.Graph.Module+"/") {
			return invalid("lesson " + shown(id) + " of module " + shown(m.Graph.Module) + " is not that module's")
		}
	}
	return nil
}

// checkLessonSkills refuses a skill of a lesson that the graph of the lesson's module has not.
func checkLessonSkills(in Input) error {
	skills := make([][]string, len(in.Modules))
	for i, m := range in.Modules {
		for _, s := range m.Graph.Skills {
			skills[i] = append(skills[i], s.ID)
		}
		slices.Sort(skills[i])
	}
	for _, at := range lessonsByID(in) {
		m := in.Modules[at.module]
		l := m.Lessons[at.item]
		for _, s := range sortedCopy(l.Skills) {
			if _, found := slices.BinarySearch(skills[at.module], s); !found {
				return invalid("skill " + shown(s) + " of lesson " + shown(l.ID) + " is not in the graph of module " + shown(m.Graph.Module))
			}
		}
	}
	return nil
}

// checkTraps refuses the traps of an item twice for a task of the pool, and traps at a place
// where the task has no item: of each, the least place. A task has the traps of few items as a
// rule, and their places are compared pair by pair, with nothing copied or sorted; past trapsByPair
// of them, they are sorted, so that a task with the traps of many items is not quadratic.
func checkTraps(in Input, tasks []at) error {
	for _, at := range tasks {
		c := &in.Modules[at.module].Pool[at.item]
		if len(c.Traps) > trapsByPair {
			if err := checkManyTraps(c); err != nil {
				return err
			}
			continue
		}
		var twice, missing int32
		hasTwice, hasMissing := false, false
		for k, it := range c.Traps {
			if (!hasTwice || it.Place < twice) && slices.ContainsFunc(c.Traps[k+1:], func(o ItemTraps) bool { return o.Place == it.Place }) {
				twice, hasTwice = it.Place, true
			}
			if (!hasMissing || it.Place < missing) && !slices.ContainsFunc(c.Task.Items, func(i learnermodel.TaskItem) bool { return i.Place == it.Place }) {
				missing, hasMissing = it.Place, true
			}
		}
		if hasTwice {
			return invalid("item " + itoa(int64(twice)) + " of task " + shown(c.Task.ID) + " has its traps twice")
		}
		if hasMissing {
			return invalid("traps of item " + itoa(int64(missing)) + " of task " + shown(c.Task.ID) + ", which has no item there")
		}
	}
	return nil
}

// trapsByPair is the most traps of a task checkTraps compares pair by pair.
const trapsByPair = 16

// checkManyTraps is checkTraps on a task with many traps, by sorted places.
func checkManyTraps(c *Candidate) error {
	var places, items []int32
	for _, it := range c.Traps {
		places = append(places, it.Place)
	}
	for _, it := range c.Task.Items {
		items = append(items, it.Place)
	}
	if p, ok := firstDuplicate(places); ok {
		return invalid("item " + itoa(int64(p)) + " of task " + shown(c.Task.ID) + " has its traps twice")
	}
	slices.Sort(items)
	for _, p := range sortedCopy(places) {
		if _, found := slices.BinarySearch(items, p); !found {
			return invalid("traps of item " + itoa(int64(p)) + " of task " + shown(c.Task.ID) + ", which has no item there")
		}
	}
	return nil
}

// checkRuns refuses a run whose end is not on the list, an open run with a time of its end, and
// two open runs of one lesson: the runs of one lesson repeat by right, but only one of them is
// open at a time.
func checkRuns(in Input) error {
	runs := slices.Clone(in.Runs)
	slices.SortFunc(runs, func(a, b Run) int {
		return cmp.Or(strings.Compare(a.Lesson, b.Lesson), cmp.Compare(a.End, b.End), cmp.Compare(a.EndedAt, b.EndedAt))
	})
	var open []string
	for _, r := range runs {
		if r.End < RunOpen || r.End > RunAbandoned {
			return invalid("run of lesson " + shown(r.Lesson) + " ended by " + itoa(int64(r.End)) + ", which RunEnd does not name")
		}
		if r.End == RunOpen && r.EndedAt != 0 {
			return invalid("open run of lesson " + shown(r.Lesson) + " has a time of its end, " + itoa(r.EndedAt))
		}
		if r.End == RunOpen {
			open = append(open, r.Lesson)
		}
	}
	if id, ok := firstDuplicate(open); ok {
		return invalid("lesson " + shown(id) + " has two open runs")
	}
	return nil
}

// checkSummary refuses a skill, a module or a task twice in the summary, whose every row is the
// one fact of its ID, and a reason code of the summary that is not on the list.
func checkSummary(in Input) error {
	var skillIDs, modules, tasks []string
	for _, s := range in.Summary.Skills {
		skillIDs = append(skillIDs, s.Skill)
	}
	for _, m := range in.Summary.Modules {
		modules = append(modules, m.Module)
	}
	for _, t := range in.Summary.Tasks {
		tasks = append(tasks, t.Task)
	}
	for _, list := range []struct {
		what string
		ids  []string
	}{{"skill", skillIDs}, {"module", modules}, {"task", tasks}} {
		if id, ok := firstDuplicate(list.ids); ok {
			return invalid(list.what + " " + shown(id) + " comes twice in the summary")
		}
	}
	for _, i := range byID(len(in.Summary.Skills), func(i int) string { return in.Summary.Skills[i].Skill }) {
		s := in.Summary.Skills[i]
		if s.HasLast && (s.LastCode < ReasonUnspecified || s.LastCode > ReasonToGoal) {
			return invalid("skill " + shown(s.Skill) + " of the summary has the reason code " + itoa(int64(s.LastCode)) + ", which ReasonCode does not name")
		}
	}
	return nil
}

// checkResults refuses a skill twice in the results of the last attempt, and a result, there or
// in the summary, whose first right verdicts are fewer than none or more than its first verdicts.
// A result is checked where it has a meaning: of the last attempt when HasLast, and of a skill of
// the summary when its HasLast, as the reason code of the summary is.
func checkResults(in Input) error {
	if in.HasLast {
		var skills []string
		for _, r := range in.Last.Results {
			skills = append(skills, r.Skill)
		}
		if id, ok := firstDuplicate(skills); ok {
			return invalid("skill " + shown(id) + " comes twice in the results of the last attempt")
		}
		for _, i := range byID(len(in.Last.Results), func(i int) string { return in.Last.Results[i].Skill }) {
			if err := checkResult("the last attempt", in.Last.Results[i]); err != nil {
				return err
			}
		}
	}
	for _, i := range byID(len(in.Summary.Skills), func(i int) string { return in.Summary.Skills[i].Skill }) {
		if !in.Summary.Skills[i].HasLast {
			continue
		}
		r := in.Summary.Skills[i].LastResult
		r.Skill = in.Summary.Skills[i].Skill
		if err := checkResult("the summary", r); err != nil {
			return err
		}
	}
	return nil
}

func checkResult(where string, r SkillResult) error {
	if r.FirstRight < 0 || r.FirstRight > r.Answered {
		return invalid("result on skill " + shown(r.Skill) + " of " + where + " has " + itoa(int64(r.FirstRight)) +
			" first right verdicts of " + itoa(int64(r.Answered)))
	}
	return nil
}

// checkReadout refuses a module of the engine that the learner model's reading has not read.
func checkReadout(in Input) error {
	read := make([]string, 0, len(in.Readout.Modules))
	for _, m := range in.Readout.Modules {
		read = append(read, m.Module)
	}
	slices.Sort(read)
	for _, i := range byID(len(in.Modules), func(i int) string { return in.Modules[i].Graph.Module }) {
		id := in.Modules[i].Graph.Module
		if _, found := slices.BinarySearch(read, id); !found {
			return invalid("module " + shown(id) + " of the engine has no reading of the learner model")
		}
	}
	return nil
}

// checkAnchors refuses an anchor skill that a graph of a module of the engine names, as a
// prerequisite or as a skill it teaches, with no reading of the learner model, or with a status
// outside its list: the rule would have to guess whether the anchor holds a skill.
func checkAnchors(in Input) error {
	var named []string
	for _, m := range in.Modules {
		for _, s := range m.Graph.Skills {
			for _, id := range slices.Concat(s.Prerequisites, s.Teaches) {
				if strings.HasPrefix(id, anchorPrefix) {
					named = append(named, id)
				}
			}
		}
	}
	anchors := sortedBy(in.Readout.Anchors, func(a learnermodel.AnchorReadout) string { return a.Anchor })
	for _, id := range slices.Compact(sortedCopy(named)) {
		a, ok := lookup(anchors, func(a learnermodel.AnchorReadout) string { return a.Anchor }, id)
		if !ok {
			return invalid("anchor skill " + shown(id) + " has no reading of the learner model")
		}
		if a.Status < learnermodel.AnchorHas || a.Status > learnermodel.AnchorUnknown {
			return invalid("anchor skill " + shown(id) + " has the status " + itoa(int64(a.Status)) + ", which the learner model does not name")
		}
	}
	return nil
}

// probabilities reads the P of every candidate of the pools once, before the rule, by
// Readout.Task: a P outside [0, 1] is an error whichever branch of the rule would come to
// the candidate. The result is by the input's places; the reading goes by ID.
func probabilities(in Input, tasks []at) ([][]learnermodel.TaskReadout, error) {
	p := make([][]learnermodel.TaskReadout, len(in.Modules))
	for i, m := range in.Modules {
		p[i] = make([]learnermodel.TaskReadout, len(m.Pool))
	}
	for _, at := range tasks {
		task := in.Modules[at.module].Pool[at.item].Task
		tr, err := in.Readout.Task(task)
		if err != nil {
			return nil, &detailError{detail: "task " + shown(task.ID) + " of the pool", cause: err}
		}
		if err := checkProbabilities(task.ID, tr); err != nil {
			return nil, err
		}
		p[at.module][at.item] = tr
	}
	return p, nil
}

// checkProbabilities refuses an item with a verdict whose P is outside [0, 1]: a comparison with
// NaN is always false, and the choice would hang on the order of the comparisons.
func checkProbabilities(task string, tr learnermodel.TaskReadout) error {
	for _, it := range tr.Items {
		if it.HasVerdict && !(it.Probability >= 0 && it.Probability <= 1) {
			return invalid("item " + itoa(int64(it.Place)) + " of task " + shown(task) + " has a P outside [0, 1]")
		}
	}
	return nil
}

// firstDuplicate gives the least value that comes twice: an ID byte by byte, a number by value.
func firstDuplicate[T cmp.Ordered](s []T) (T, bool) {
	c := sortedCopy(s)
	for i := 1; i < len(c); i++ {
		if c[i] == c[i-1] {
			return c[i], true
		}
	}
	var zero T
	return zero, false
}

// at is a task of a pool or a lesson by its places: of its module in Input.Modules and of it in
// the module's list.
type at struct{ module, item int }

// tasksByID gives the tasks of the pools of all the modules in the order of their full IDs, byte
// by byte, and lessonsByID the lessons: one module's ID may begin another's, so the order of the
// modules is not the order of their tasks.
func tasksByID(in Input) []at {
	return acrossModules(in, func(m Module) int { return len(m.Pool) }, func(m Module, j int) string { return m.Pool[j].Task.ID })
}

func lessonsByID(in Input) []at {
	return acrossModules(in, func(m Module) int { return len(m.Lessons) }, func(m Module, j int) string { return m.Lessons[j].ID })
}

func acrossModules(in Input, n func(Module) int, id func(Module, int) string) []at {
	size := 0
	for _, m := range in.Modules {
		size += n(m)
	}
	out := make([]at, 0, size)
	for i, m := range in.Modules {
		for j := range n(m) {
			out = append(out, at{i, j})
		}
	}
	slices.SortStableFunc(out, func(a, b at) int {
		return strings.Compare(id(in.Modules[a.module], a.item), id(in.Modules[b.module], b.item))
	})
	return out
}

// byID gives the places of n values in the order of their IDs, byte by byte, with a tie in the
// order of the places.
func byID(n int, id func(int) string) []int {
	places := make([]int, n)
	for i := range places {
		places[i] = i
	}
	slices.SortStableFunc(places, func(a, b int) int { return strings.Compare(id(a), id(b)) })
	return places
}

func sortedCopy[T cmp.Ordered](s []T) []T {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}
