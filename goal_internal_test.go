package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"

	learnermodel "github.com/altnovatrail/learner-model"
)

// The rule of the goal for the tutor — the list of its area and the preview — on the examples of
// olympiad maths and school maths for grade 3 and at their edges. The reading of the learner model
// and the P of the candidates are set by hand, as for the rule; every candidate is in the corridor
// unless a test says otherwise.

var (
	goEnum   = sid(olympiadMath, "combinatorics-enumeration")
	goGaps   = sid(olympiadMath, "counting-gaps")
	goPigeon = sid(olympiadMath, "pigeonhole-basic")
	goTimes  = sid(grade3Math, "times-tables")
	goDiv    = sid(grade3Math, "division-with-remainder")
	goFrac   = sid(grade3Math, "fractions-of-a-whole")
	goComp   = sid(grade3Math, "comparing-fractions")
)

// areas gives every skill of a module's graph an area: the one named, or else the fallback.
func areas(m Module, fallback string, own map[string]string) []SkillArea {
	var out []SkillArea
	for _, s := range m.Graph.Skills {
		a, ok := own[s.ID]
		if !ok {
			a = fallback
		}
		out = append(out, SkillArea{Skill: s.ID, Area: a})
	}
	return out
}

// goalWorld is olympiad maths and school maths for grade 3: in olympiad maths,
// combinatorics-enumeration and pigeonhole-basic are of the area logic and counting-gaps of
// numbers; in school maths, every skill is of numbers.
func goalWorld(t *testing.T) *many {
	o, g := olympiad(t), grade3(t)
	o.Areas = areas(o, "numbers", map[string]string{goEnum: "logic", goPigeon: "logic"})
	g.Areas = areas(g, "numbers", nil)
	return newMany(t, o, g)
}

func (w *many) goal(area string) { w.in.Goal = area }

// list gives the IDs of the skills of the area's list in the second pass.
func (w *many) list() []string {
	pr := ready(w.in, w.p)
	ids := []string{}
	for _, s := range pr.areaList(func(i int) []skillView { return pr.skills(i, true) }) {
		ids = append(ids, s.view.id)
	}
	return ids
}

func (w *many) wantList(want ...string) {
	w.t.Helper()
	if got := w.list(); !slices.Equal(got, append([]string{}, want...)) {
		w.t.Errorf("list %q, want %q", got, want)
	}
}

func (w *many) preview() []PreviewSkill { return ready(w.in, w.p).preview() }

func (w *many) wantPreview(want ...PreviewSkill) {
	w.t.Helper()
	if got := w.preview(); !slices.Equal(got, want) {
		w.t.Errorf("preview %+v, want %+v", got, want)
	}
}

func previewed(module, skill string) PreviewSkill {
	return PreviewSkill{Skill: skill, Module: module}
}

func (w *many) practise(skill string) {
	w.skill(learnermodel.SkillReadout{Skill: skill, EvidenceCount: 3})
}

// An area takes its skills from every module, by depth — the tier, then the module's full ID, then
// the skill's —, those in progress first; a mastered skill and one closed by a prerequisite are in
// no list; an area no skill has, and no goal, have an empty list.
func TestGoalArea(t *testing.T) {
	w := goalWorld(t)
	w.wantList()
	w.goal("numbers")
	// Tier 1 of both modules: school maths comes first by its module's ID; the skills of tier 2 wait
	// for times-tables.
	w.wantList(goTimes, goGaps)

	// counting-gaps in progress comes before times-tables, which is not.
	w.practise(goGaps)
	w.wantList(goGaps, goTimes)

	// times-tables mastered leaves the list and opens the skills of tier 2, by ID.
	w.mastered(goTimes)
	w.wantList(goGaps, goDiv, goFrac)

	// In progress too, a skill of tier 2 comes after one of tier 1.
	w.practise(goFrac)
	w.wantList(goGaps, goFrac, goDiv)

	// An area no skill has leads nowhere; logic is olympiad maths' alone.
	w.goal("space")
	w.wantList()
	w.goal("logic")
	w.wantList(goEnum)
}

// Within a tier the skills go by their module's full ID, then by their own — not by the full ID of
// the skill, which would put a module whose ID another's begins with after it.
func TestGoalDepthByModule(t *testing.T) {
	band := learnermodel.BandRef{Place: 1, ID: "b"}
	bands := []learnermodel.Band{{Place: 1, ID: "b"}}
	mod := func(id string, skills ...string) Module {
		var ss []learnermodel.Skill
		var tasks []learnermodel.Task
		for _, s := range skills {
			ss = append(ss, learnermodel.Skill{ID: sid(id, s), Assessability: learnermodel.AssessabilityVerdict, Tier: 1})
			tasks = append(tasks, exampleTask(id, s+"-1", band, 1, sid(id, s)))
		}
		m := exampleModule(t, id, bands, ss, tasks)
		m.Areas = areas(m, "logic", nil)
		return m
	}
	// "novatrail/m-x/…" is less than "novatrail/m/…" byte by byte, but the module "novatrail/m" is
	// less than "novatrail/m-x".
	w := newMany(t, mod("novatrail/m-x", "a"), mod("novatrail/m", "z", "b"))
	w.goal("logic")
	w.wantList(sid("novatrail/m", "b"), sid("novatrail/m", "z"), sid("novatrail/m-x", "a"))
}

// A skill out of reach is in no list: one whose easiest task is below the corridor, one with no task
// in the pool api gives — so the preview leaves out a skill with no tasks —, and one that waits for
// its lesson of the author's order, until it is handed out.
func TestGoalWithinReach(t *testing.T) {
	w := goalWorld(t)
	w.goal("numbers")
	w.probabilities([]px{{"gaps-*", 0.4}})
	w.wantList(goTimes)

	// A probe or a repetition right puts it back within reach, as it does for the choice.
	w.in.Summary.Skills = append(w.in.Summary.Skills, SkillIssue{Skill: goGaps, Issued: true, LastIssued: exampleTime - 100,
		LastCode: ReasonProbe, LastResult: SkillResult{Skill: goGaps, Answered: 1, FirstRight: 1}, HasLast: true})
	w.wantList(goTimes, goGaps)

	w2 := goalWorld(t)
	w2.goal("numbers")
	g := w2.moduleOf(goTimes)
	w2.in.Modules[g].Pool = slices.DeleteFunc(slices.Clone(w2.in.Modules[g].Pool), func(c Candidate) bool {
		return strings.HasPrefix(c.Task.ID, tid(grade3Math, "times-tables"))
	})
	w2.p[g] = w2.p[g][:len(w2.in.Modules[g].Pool)]
	// times-tables, with no task, has nothing to teach it, and holds no skill after it.
	w2.wantList(goGaps, goDiv, goFrac)

	e := essays(t, true)
	e.Areas = areas(e, "language", nil)
	w3 := newMany(t, e)
	w3.goal("language")
	choosing := sid(englishEssays, "choosing-a-first-sentence")
	// choosing-a-first-sentence comes by the lesson first-sentences; the skills with a rubric or none
	// are the author's order's, and no list's.
	w3.wantList()
	w3.issue(choosing, exampleTime-100)
	w3.wantList(choosing)
}

// The preview gives five skills at most, each once, in the order of the area's list; with no goal
// it gives none.
func TestGoalPreview(t *testing.T) {
	w := goalWorld(t)
	w.wantPreview()

	w.goal("numbers")
	w.wantPreview(previewed(grade3Math, goTimes), previewed(olympiadMath, goGaps))

	w.mastered(goTimes)
	w.wantPreview(previewed(olympiadMath, goGaps), previewed(grade3Math, goDiv), previewed(grade3Math, goFrac))

	// Five at most: of six, pigeonhole-basic and comparing-fractions in progress — open by their own
	// evidence — first, and fractions-of-a-whole, the last by depth, left out.
	o, g := olympiad(t), grade3(t)
	o.Areas, g.Areas = areas(o, "numbers", nil), areas(g, "numbers", nil)
	w2 := newMany(t, o, g)
	w2.mastered(goTimes)
	w2.practise(goPigeon)
	w2.practise(goComp)
	w2.goal("numbers")
	w2.wantPreview(previewed(olympiadMath, goPigeon), previewed(grade3Math, goComp), previewed(olympiadMath, goEnum),
		previewed(olympiadMath, goGaps), previewed(grade3Math, goDiv))
}

// With a goal, an empty preview says that the goal has nothing to give now, and the choice
// on the goal's turn is the modules' turn, as with no goal; a skill whose tasks are all on pause
// keeps the preview, though the first pass leaves it out.
func TestGoalNothingWithinReach(t *testing.T) {
	w := goalWorld(t)
	w.goal("logic")
	w.placed(olympiadMath)
	if got := ready(w.in, w.p).choose(); got.Reason != ReasonToGoal {
		t.Fatalf("with enumeration within reach chose %+v", got)
	}
	w.mastered(goEnum)
	w.mastered(goPigeon)
	w.wantPreview()
	none := w.in
	none.Goal = ""
	for _, n := range []int64{0, 1} {
		w.in.Summary.AcrossChoices, none.Summary.AcrossChoices = n, n
		if got, want := ready(w.in, w.p).choose(), ready(none, w.p).choose(); got != want {
			t.Errorf("at %d choices across the modules, the area mastered: chose %+v, with no goal %+v", n, got, want)
		}
	}

	w2 := goalWorld(t)
	w2.goal("numbers")
	w2.mastered(goGaps)
	w2.solutions(TaskSolution{tid(grade3Math, "times-tables-d1"), exampleTime - 10}, TaskSolution{tid(grade3Math, "times-tables-d3"), exampleTime - 10},
		TaskSolution{tid(grade3Math, "times-tables-d5"), exampleTime - 10})
	pr := ready(w2.in, w2.p)
	if first := pr.areaList(func(i int) []skillView { return pr.skills(i, false) }); len(first) != 0 {
		t.Errorf("the first pass, times-tables on pause, lists %d skills", len(first))
	}
	w2.wantPreview(previewed(grade3Math, goTimes))
}

// The goal's checks: the areas of a module each skill of its graph once, and a count of the choices
// across the modules not below zero. An area of no list and a retired skill twice in a graph pass:
// the engine does not know the list of areas, and the rule reads no retired skill.
func TestGoalChecks(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(w *many)
		want string
	}{
		{"area twice in its module", func(w *many) {
			w.in.Modules[0].Areas = append(w.in.Modules[0].Areas, SkillArea{Skill: goGaps, Area: "logic"})
		}, `skill "` + goGaps + `" comes twice in the areas of module "` + olympiadMath + `"`},
		{"area of another module's skill", func(w *many) {
			w.in.Modules[1].Areas = append(w.in.Modules[1].Areas, SkillArea{Skill: goGaps, Area: "logic"})
		}, `skill "` + goGaps + `" of the areas of module "` + grade3Math + `" is not in its graph`},
		{"count below zero", func(w *many) { w.in.Summary.AcrossChoices = -1 }, "the summary counts -1 choices across the modules"},
	} {
		w := goalWorld(t)
		w.goal("numbers")
		c.set(w)
		err := ready(w.in, w.p).checkGoal()
		if !errors.Is(err, ErrInvalid) || !strings.HasSuffix(err.Error(), ": "+c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	w := goalWorld(t)
	w.goal("an-area-of-no-list")
	old := sid(grade3Math, "old")
	w.in.Modules[1].Graph.Retired = []learnermodel.RetiredSkill{{ID: old, ReplacedBy: []string{goTimes}}, {ID: old, ReplacedBy: []string{goDiv}}}
	if err := ready(w.in, w.p).checkGoal(); err != nil {
		t.Errorf("an area unknown and a retired skill twice: %v", err)
	}
}

// The goal steers the choice across the modules alone: with no goal, the areas and the count change
// nothing; nor do the goal and the count on the skill chosen on the map, or in a choice of a
// module's tasks, which api gives the task skill as the skill chosen; and on a turn of the goal
// across the modules the goal gives its skill.
func TestGoalLeavesChooseAlone(t *testing.T) {
	w := goalWorld(t)
	w.issue(goTimes, exampleTime-200)
	before := ready(w.in, w.p).choose()
	w.in.Summary.AcrossChoices = 7
	if got := ready(w.in, w.p).choose(); got != before {
		t.Errorf("with areas and a count but no goal chose %+v, with neither %+v", got, before)
	}

	w.in.MapSkill = goComp
	onMap := ready(w.in, w.p).choose()
	for _, n := range []int64{0, 1, 2} {
		w.in.Summary.AcrossChoices = n
		w.goal("logic")
		if got := ready(w.in, w.p).choose(); got != onMap || got.Reason != ReasonSkillChosen {
			t.Errorf("on the map, at %d choices across the modules, with the goal chose %+v, without %+v", n, got, onMap)
		}
		w.goal("")
	}

	w.in.MapSkill = ""
	w.goal("logic")
	w.in.Summary.AcrossChoices = 0
	w.placed(olympiadMath)
	if got := ready(w.in, w.p).choose(); got.Reason != ReasonToGoal || got == before {
		t.Errorf("on a turn of the goal chose %+v", got)
	}
}

// placed gives a module its trial series over and one choice more than its placement takes.
func (w *many) placed(module string) {
	w.readout(module).TrialOver = true
	w.choices(module, placementChoices+1)
}

// While the module of the goal's skill places the learner — its trial series, then, with at most
// five choices of its own before, its skills of the lowest tier within reach not handed out — a
// turn of the goal is that module's own turn, with its codes; then the goal's skill comes.
func TestGoalWaitsForPlacement(t *testing.T) {
	w := goalWorld(t)
	w.goal("logic")
	w.issue(goEnum, exampleTime-day)
	toGoal := Choice{Kind: ChoiceTask, ID: tid(olympiadMath, "enum-12-d1-1"), Reason: ReasonToGoal}
	ownTurn := Choice{Kind: ChoiceTask, ID: tid(olympiadMath, "gaps-12-d2-1"), Reason: ReasonNewSkill}
	check := func(what string, want Choice) {
		t.Helper()
		if got := ready(w.in, w.p).choose(); got != want {
			t.Errorf("%s: chose %+v, want %+v", what, got, want)
		}
	}
	// In the trial series, olympiad maths takes the goal's turn as its own: counting-gaps, new, where
	// the modules' turn would be school maths', never handed out.
	check("in the trial series", ownTurn)
	w.choices(olympiadMath, placementChoices+1)
	check("in the trial series past five choices", ownTurn)

	// Past the trial series, with at most five choices before, counting-gaps of the lowest tier, not handed out,
	// comes first; once it is handed out, the goal's skill.
	w.readout(olympiadMath).TrialOver = true
	w.choices(olympiadMath, placementChoices)
	check("at most five choices before, a skill of the lowest tier new", ownTurn)
	w.issue(goGaps, exampleTime-2*day)
	check("at most five choices before, the lowest tier handed out", toGoal)

	// Past five choices, the goal's skill, though counting-gaps be new.
	w.in.Summary.Skills = slices.DeleteFunc(w.in.Summary.Skills, func(s SkillIssue) bool { return s.Skill == goGaps })
	w.choices(olympiadMath, placementChoices+1)
	check("past five choices", toGoal)
}

// Of every three choices across the modules, by the count before each, the first two are turns of
// the goal, and the third the modules'.
func TestGoalTurnOf(t *testing.T) {
	var got []bool
	for n := range int64(9) {
		got = append(got, goalTurnOf(n))
	}
	if want := []bool{true, true, false, true, true, false, true, true, false}; !slices.Equal(got, want) {
		t.Errorf("turns %v, want %v", got, want)
	}
	// The largest count api may give still falls in a round.
	if !goalTurnOf(1<<63 - 1) {
		t.Errorf("the largest count is the modules' turn")
	}
}

func (w *many) wantLeft(want bool) {
	w.t.Helper()
	if got := ready(w.in, w.p).areaLeft(); got != want {
		w.t.Errorf("the area %q left: %v, want %v", w.in.Goal, got, want)
	}
}

// The area has a skill left while the goal has nothing to give now: a skill out of the corridor, one
// behind a prerequisite not met, and one waiting for its lesson of the author's order are left,
// though the preview is empty.
func TestAreaLeftWithNothingToGiveNow(t *testing.T) {
	w := goalWorld(t)
	w.goal("logic")
	w.placed(olympiadMath)
	w.probabilities([]px{{"enum-*", 0.4}, {"pigeon-*", 0.4}})
	w.wantPreview()
	w.wantLeft(true)

	o, g := olympiad(t), grade3(t)
	o.Areas = areas(o, "numbers", nil)
	g.Areas = areas(g, "numbers", map[string]string{goComp: "space"})
	w2 := newMany(t, o, g)
	w2.goal("space")
	if w2.open(goComp) {
		t.Fatal("comparing-fractions open before fractions-of-a-whole")
	}
	w2.wantPreview()
	w2.wantLeft(true)

	e := essays(t, true)
	e.Areas = areas(e, "language", nil)
	w3 := newMany(t, e)
	w3.goal("language")
	w3.wantPreview()
	w3.wantLeft(true)
}

// The area has nothing left when each of its skills with a verdict is mastered or has no task of the
// pool, or when no module of the engine has a skill of it; and with no goal there is no area.
func TestAreaLeftNothing(t *testing.T) {
	w := goalWorld(t)
	w.goal("logic")
	w.mastered(goEnum)
	w.wantLeft(true)
	w.mastered(goPigeon)
	w.wantLeft(false)

	w2 := goalWorld(t)
	w2.goal("logic")
	o := w2.moduleOf(goEnum)
	var p []learnermodel.TaskReadout
	pool := slices.Clone(w2.in.Modules[o].Pool)
	w2.in.Modules[o].Pool = nil
	for j, c := range pool {
		if !strings.Contains(c.Task.ID, "/task/enum-") && !strings.Contains(c.Task.ID, "/task/pigeon-") {
			w2.in.Modules[o].Pool = append(w2.in.Modules[o].Pool, c)
			p = append(p, w2.p[o][j])
		}
	}
	w2.p[o] = p
	w2.wantLeft(false)
	w2.goal("numbers")
	w2.wantLeft(true)

	w3 := goalWorld(t)
	w3.goal("space")
	w3.wantLeft(false)
	w3.goal("")
	w3.wantLeft(false)
}

// AreaLeft refuses what PreviewGoal refuses.
func TestAreaLeftRefuses(t *testing.T) {
	rel := readRelease(t)
	in := releaseAreas(olympiadQueue(rel).input(t))
	in.Goal = "logic"
	in.Summary.AcrossChoices = -1
	_, want := PreviewGoal(in)
	if left, err := AreaLeft(in); left || err == nil || !errors.Is(err, ErrInvalid) || err.Error() != want.Error() {
		t.Errorf("a count below zero: %v, %v; the preview %v", left, err, want)
	}
	in = releaseAreas(olympiadQueue(rel).input(t))
	in.Goal = "logic"
	in.Modules = append(in.Modules, in.Modules[0])
	_, want = PreviewGoal(in)
	if _, err := AreaLeft(in); !errors.Is(err, ErrInvalid) || err.Error() != want.Error() {
		t.Errorf("a module twice: %v; the preview %v", err, want)
	}
}
