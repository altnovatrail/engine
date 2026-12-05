package engine

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	learnermodel "github.com/altnovatrail/learner-model"
)

// The properties of the choice that the stand sim would check and that are properties of the code,
// on random inputs over the graphs of the release, drawn by PCG with a pinned seed:
//   - the same input gives the same choice, and so does any order of its lists;
//   - the choice has a code when, and only when, it gives a lesson or a task;
//   - it gives a task of a pool or a lesson of a module of the engine;
//   - it gives nothing only when, in the second pass too, no open skill has a candidate — but one
//     that awaits its lesson of the author's order —, the author's order has nothing to give, and
//     on the map the skill chosen there has no task.
//
// Shares, rhythm and "no less often than" are the stand's.

const propertyInputs = 300

func TestChoiceProperties(t *testing.T) {
	rel := readRelease(t)
	rng := rand.New(rand.NewPCG(21, 2026))
	kinds := map[ChoiceKind]int{}
	for k := range propertyInputs {
		in := randomInput(t, rng, rel)
		c, err := Choose(in)
		if err != nil {
			t.Fatalf("input %d: %v", k, err)
		}
		if again, _ := Choose(in); again != c {
			t.Fatalf("input %d: chose %+v, then %+v", k, c, again)
		}
		if got, _ := Choose(shuffledInput(rng, in)); got != c {
			t.Fatalf("input %d: chose %+v, and %+v in another order", k, c, got)
		}
		kinds[c.Kind]++
		switch c.Kind {
		case ChoiceTask, ChoiceLesson:
			if c.Reason == ReasonUnspecified {
				t.Fatalf("input %d: %+v gives with no code", k, c)
			}
			if !givable(in, c) {
				t.Fatalf("input %d: %+v is no task of a pool or lesson of a module of the engine", k, c)
			}
		case ChoiceNothing:
			if c.Reason != ReasonUnspecified || c.ID != "" {
				t.Fatalf("input %d: nothing to give as %+v", k, c)
			}
			if why := somethingToGive(t, in); why != "" {
				t.Fatalf("input %d: nothing to give, though %s", k, why)
			}
		default:
			t.Fatalf("input %d: chose %+v", k, c)
		}
	}
	for _, kind := range []ChoiceKind{ChoiceLesson, ChoiceTask, ChoiceNothing} {
		if kinds[kind] == 0 {
			t.Errorf("no input of %d gives a choice of kind %d: the properties of that kind went unchecked", propertyInputs, kind)
		}
	}
}

func givable(in Input, c Choice) bool {
	return slices.ContainsFunc(in.Modules, func(m Module) bool {
		if c.Kind == ChoiceTask {
			return slices.ContainsFunc(m.Pool, func(cd Candidate) bool { return cd.Task.ID == c.ID })
		}
		return slices.ContainsFunc(m.Lessons, func(l Lesson) bool { return l.ID == c.ID })
	})
}

// somethingToGive tells, in words, what the rule could have given in the second pass, or "".
func somethingToGive(t *testing.T, in Input) string {
	t.Helper()
	pr, err := prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	if in.MapSkill != "" {
		for i, m := range in.Modules {
			if !slices.ContainsFunc(m.Graph.Skills, func(s learnermodel.Skill) bool { return s.ID == in.MapSkill }) {
				continue
			}
			for _, t := range pr.pools[i] {
				if _, ok := candidateOf(t, in.MapSkill, nil); ok || slices.Contains(pr.mods[i].rubricOf(t.c.Task), in.MapSkill) {
					return "task " + t.c.Task.ID + " is on the skill chosen on the map"
				}
			}
			// A lesson on it with no open run: of a skill with a verdict, one whose skills all have a
			// verdict and that is not passed — with no task on the skill, any band suits —; of one with
			// a rubric or none, any.
			verdict := pr.mods[i].verdict(in.MapSkill)
			for _, l := range m.Lessons {
				if slices.Contains(l.Skills, in.MapSkill) && !pr.isRunning(l.ID) &&
					(!verdict || !pr.mods[i].authorOrder(l.Skills) && !pr.isPassed(l.ID)) {
					return "lesson " + l.ID + " is on the skill chosen on the map"
				}
			}
		}
		return ""
	}
	for i := range in.Modules {
		for _, v := range pr.skills(i, true) {
			if v.open && len(v.candidates) > 0 && !v.awaitsLesson {
				return "skill " + v.id + " is open with a candidate"
			}
		}
		if c, ok := pr.authorOrder(i, true); ok {
			return "the author's order gives " + c.ID
		}
	}
	return ""
}

// randomInput draws an input over one to three modules of the release, as a learner of grade 3
// under 13 gets them: a state of the learner model, a summary, runs, attempts closed by "Done", a
// last attempt, and now and then a skill chosen on the map.
func randomInput(t *testing.T, rng *rand.Rand, rel map[string]release) Input {
	t.Helper()
	ids := []string{releaseOlympiad, releaseGrade3, releaseEssays}
	rng.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	ids = ids[:1+rng.IntN(3)]
	g := golden{grade: learnerGrade3}
	days := func(n int) int64 { return goldenTime - int64(rng.IntN(n*86_400)) }
	var tasks []string
	for _, id := range ids {
		m := rel[id].forAge("under_13")
		if rng.IntN(3) == 0 {
			// The AI closed, or a pool api narrowed: no lessons, and some of the tasks, or none.
			m.Lessons = nil
			m.Pool = slices.DeleteFunc(slices.Clone(m.Pool), func(Candidate) bool { return rng.IntN(4) > 0 })
		}
		g.modules = append(g.modules, m)
		for _, c := range m.Pool {
			tasks = append(tasks, c.Task.ID)
		}
		if rng.IntN(5) > 0 {
			ms := learnermodel.ModuleState{Module: id, Level: float64(rng.Float64()*7) - 3, AnswerWeight: float64(rng.IntN(13)),
				StartBand: learnermodel.BandRef{Place: 1, ID: m.Graph.Bands[0].ID}}
			// In the trial series the last evidence is in it too; past it, it may be the one that ended it.
			ms.LastInTrial = ms.AnswerWeight < 5 || rng.IntN(4) == 0
			for _, s := range m.Graph.Skills {
				if s.Assessability != learnermodel.AssessabilityVerdict || rng.IntN(3) == 0 {
					continue
				}
				ss := practised(s.ID, float64(rng.Float64()*6)-3, 1+int64(rng.IntN(10)), days(30))
				ss.Stability = 1 + float64(rng.Float64()*60)
				if rng.IntN(3) == 0 && len(s.BandsTaught) > 0 {
					ss.Mastered, ss.MasteryBand = true, s.BandsTaught[rng.IntN(len(s.BandsTaught))]
				}
				ms.Skills = append(ms.Skills, ss)
			}
			g.state.Modules = append(g.state.Modules, ms)
		}
		for _, s := range m.Graph.Skills {
			switch rng.IntN(8) {
			case 0, 1, 2, 3:
				g.in.Summary.Skills = append(g.in.Summary.Skills, SkillIssue{Skill: s.ID, Issued: true, LastIssued: days(20), TasksPassed: rng.IntN(4) == 0})
			case 4:
				g.in.Summary.Skills = append(g.in.Summary.Skills, SkillIssue{Skill: s.ID, TasksPassed: true})
			}
		}
		if rng.IntN(3) > 0 {
			g.in.Summary.Modules = append(g.in.Summary.Modules, ModuleChoices{Module: id, Choices: int64(rng.IntN(20))})
		}
		for _, l := range m.Lessons {
			switch rng.IntN(4) {
			case 0:
				g.in.Runs = append(g.in.Runs, passed(l, days(20)))
			case 1:
				g.in.Runs = append(g.in.Runs, Run{Lesson: l.ID, Skills: l.Skills, End: RunEnd(2 + rng.IntN(3)), EndedAt: days(20)})
			}
		}
		if len(m.Lessons) > 0 && rng.IntN(12) == 0 {
			l := m.Lessons[rng.IntN(len(m.Lessons))]
			g.in.Runs = append(g.in.Runs, Run{Lesson: l.ID, Skills: l.Skills})
		}
		ms := newModuleSkills(m.Graph)
		for _, c := range m.Pool {
			if len(ms.rubricOf(c.Task)) > 0 && rng.IntN(2) == 0 {
				g.in.RubricDone = append(g.in.RubricDone, RubricDone{Task: c.Task.ID, At: days(20)})
			}
		}
	}
	for _, task := range tasks {
		if rng.IntN(3) == 0 {
			g.in.Summary.Tasks = append(g.in.Summary.Tasks, TaskSolution{Task: task, SolutionSentAt: days(2)})
		}
	}
	if len(tasks) > 0 && rng.IntN(4) > 0 {
		task := tasks[rng.IntN(len(tasks))]
		g.in.Last, g.in.HasLast = Last{Task: task, Left: rng.IntN(5) == 0}, true
		for _, m := range g.modules {
			for _, c := range m.Pool {
				if c.Task.ID == task {
					for _, s := range slices.Compact(sortedCopy(primaries(c.Task))) {
						n := int32(rng.IntN(4))
						g.in.Last.Results = append(g.in.Last.Results, SkillResult{Skill: s, Answered: n, FirstRight: int32(rng.IntN(int(n) + 1)), SolutionShown: rng.IntN(3) == 0})
					}
				}
			}
		}
	}
	if rng.IntN(5) == 0 {
		m := g.modules[rng.IntN(len(g.modules))]
		g.in.MapSkill = m.Graph.Skills[rng.IntN(len(m.Graph.Skills))].ID
	}
	return g.input(t)
}

// shuffledInput gives the input with its lists, and the lists inside them, in another order.
func shuffledInput(rng *rand.Rand, in Input) Input {
	in.Modules = shuffled(rng, in.Modules)
	for i := range in.Modules {
		m := &in.Modules[i]
		m.Pool, m.Lessons = shuffled(rng, m.Pool), shuffled(rng, m.Lessons)
		m.Graph.Skills = shuffled(rng, m.Graph.Skills)
		for j := range m.Lessons {
			m.Lessons[j].Skills = shuffled(rng, m.Lessons[j].Skills)
		}
	}
	in.Runs, in.RubricDone = shuffled(rng, in.Runs), shuffled(rng, in.RubricDone)
	for i := range in.Runs {
		in.Runs[i].Skills = shuffled(rng, in.Runs[i].Skills)
	}
	in.Last.Results = shuffled(rng, in.Last.Results)
	in.Summary.Skills, in.Summary.Modules, in.Summary.Tasks = shuffled(rng, in.Summary.Skills), shuffled(rng, in.Summary.Modules), shuffled(rng, in.Summary.Tasks)
	return in
}

// The properties of the goal for the tutor in the choice, on the same random inputs with the areas
// of the release's skills, a random goal and three choices in a row by the count — a round:
//   - the same input gives the same choice, in any order of its lists and of the modules' areas;
//   - the third choice of the round, no goal and a skill chosen on the map give the choice with no
//     goal, to the bit;
//   - each of the first two is the choice with no goal, or the probe or the repetition of a module,
//     or the own turn of the module of the goal's skill while it places the learner, or the goal's:
//     a lesson on or a task on the first skill of the area's list, a skill of the area, in the first
//     pass whose list is not empty, with REASON_CODE_TO_GOAL, which comes on no other choice.
func TestGoalChoiceProperties(t *testing.T) {
	rel := readRelease(t)
	rng := rand.New(rand.NewPCG(476, 2026))
	codes := map[ReasonCode]int{}
	for k := range propertyInputs {
		in := releaseAreas(randomInput(t, rng, rel))
		in.Goal = randomGoal(rng)
		none := in
		none.Goal = ""
		without, err := Choose(none)
		if err != nil {
			t.Fatalf("input %d: %v", k, err)
		}
		round := int64(rng.IntN(1000))
		for n := 3 * round; n < 3*round+3; n++ {
			in.Summary.AcrossChoices = n
			c, err := Choose(in)
			if err != nil {
				t.Fatalf("input %d at %d: %v", k, n, err)
			}
			sh := shuffledInput(rng, in)
			for i := range sh.Modules {
				sh.Modules[i].Areas = shuffled(rng, sh.Modules[i].Areas)
			}
			if again, _ := Choose(sh); again != c {
				t.Fatalf("input %d at %d: chose %+v, and %+v in another order", k, n, c, again)
			}
			if c.Reason == ReasonToGoal {
				codes[c.Reason]++
			}
			if !goalTurnOf(n) || in.Goal == "" || in.MapSkill != "" {
				if c != without {
					t.Fatalf("input %d at %d: chose %+v, with no goal %+v", k, n, c, without)
				}
				continue
			}
			switch {
			case c == without, c.Reason == ReasonProbe, c.Reason == ReasonRepetition:
			case c.Reason != ReasonToGoal && placingTurn(t, in, c):
				codes[c.Reason]++
			case c.Reason == ReasonToGoal:
				if why := towardTheArea(t, in, c); why != "" {
					t.Fatalf("input %d at %d: %+v %s", k, n, c, why)
				}
			default:
				t.Fatalf("input %d at %d: chose %+v on a turn of the goal, with no goal %+v", k, n, c, without)
			}
		}
	}
	if codes[ReasonToGoal] == 0 || len(codes) < 2 {
		t.Errorf("codes of the goal's turns %v: a choice toward the goal or a module's placement went unchecked", codes)
	}
}

// placingTurn tells whether a choice is the own turn of the module of the goal's skill while that
// module places the learner: the first pass whose list is not empty takes a skill of a module
// placing the learner, and the choice is a lesson or a task of that module, the one that module's
// own turn gives in that pass.
func placingTurn(t *testing.T, in Input, c Choice) bool {
	t.Helper()
	pr, err := prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, second := range []bool{false, true} {
		skillsOf := func(i int) []skillView { return pr.skills(i, second) }
		list := pr.areaList(skillsOf)
		if len(list) == 0 {
			continue
		}
		s := list[0]
		if !pr.placing(s.module, skillsOf(s.module)) {
			return false
		}
		own, ok := pr.turn(s.module, skillsOf(s.module), second)
		return ok && c == own && c.Kind != ChoiceNothing && strings.HasPrefix(c.ID, in.Modules[s.module].Graph.Module+"/")
	}
	return false
}

// towardTheArea tells, in words, how a choice toward the goal is not the goal's own, or "".
func towardTheArea(t *testing.T, in Input, c Choice) string {
	t.Helper()
	pr, err := prepare(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, second := range []bool{false, true} {
		list := pr.areaList(func(i int) []skillView { return pr.skills(i, second) })
		if len(list) == 0 {
			continue
		}
		s := list[0]
		m := in.Modules[s.module]
		if !slices.Contains(m.Areas, SkillArea{Skill: s.view.id, Area: in.Goal}) {
			return "leads to " + s.view.id + ", of another area"
		}
		if c.Kind == ChoiceTask && slices.ContainsFunc(m.Pool, func(cd Candidate) bool {
			return cd.Task.ID == c.ID && slices.Contains(primaries(cd.Task), s.view.id)
		}) || c.Kind == ChoiceLesson && slices.ContainsFunc(m.Lessons, func(l Lesson) bool {
			return l.ID == c.ID && slices.Contains(l.Skills, s.view.id)
		}) {
			return ""
		}
		return "is on no skill " + s.view.id + " the area's list leads to first"
	}
	return "comes though the area's list is empty"
}

// The properties of AreaLeft, on the same random inputs with the areas of the release's skills and a
// random goal:
//   - the same input gives the same answer, in any order of its lists and of the modules' areas, and
//     leaves the input as it was;
//   - the answer does not change with the count of the choices across the modules, the skill chosen
//     on the map, the summary, the lesson runs, the attempts closed by "Done" and the last attempt;
//   - with no area left, the preview is empty; an empty preview may still have the area left.
func TestAreaLeftProperties(t *testing.T) {
	rel := readRelease(t)
	rng := rand.New(rand.NewPCG(573, 2026))
	seen := map[string]int{}
	for k := range propertyInputs {
		in := releaseAreas(randomInput(t, rng, rel))
		in.Goal = randomGoal(rng)
		in.Summary.AcrossChoices = int64(rng.IntN(1000))
		before := fmt.Sprintf("%#v", in)
		left, err := AreaLeft(in)
		if err != nil {
			t.Fatalf("input %d: %v", k, err)
		}
		if after := fmt.Sprintf("%#v", in); after != before {
			t.Fatalf("input %d: AreaLeft changed its input", k)
		}
		sh := shuffledInput(rng, in)
		for i := range sh.Modules {
			sh.Modules[i].Areas = shuffled(rng, sh.Modules[i].Areas)
		}
		if other, err := AreaLeft(sh); err != nil || other != left {
			t.Fatalf("input %d: %v, and %v (%v) in another order", k, left, other, err)
		}
		bare := in
		bare.Summary, bare.Runs, bare.RubricDone, bare.Last, bare.HasLast, bare.MapSkill = Summary{AcrossChoices: int64(rng.IntN(1000))}, nil, nil, Last{}, false, ""
		if other, err := AreaLeft(bare); err != nil || other != left {
			t.Fatalf("input %d: %v, and %v (%v) with no summary, runs, attempts or skill from the map", k, left, other, err)
		}
		preview, err := PreviewGoal(in)
		if err != nil {
			t.Fatalf("input %d: %v", k, err)
		}
		if !left && len(preview) > 0 {
			t.Fatalf("input %d: the area %q has nothing left, and the preview is %+v", k, in.Goal, preview)
		}
		switch {
		case in.Goal == "":
			if left {
				t.Fatalf("input %d: with no goal, an area left", k)
			}
		case !left:
			seen["none left"]++
		case len(preview) == 0:
			seen["left, the preview empty"]++
		default:
			seen["left, the preview not empty"]++
		}
	}
	if len(seen) < 3 {
		t.Errorf("answers with a goal %v: some went unchecked", seen)
	}
}
