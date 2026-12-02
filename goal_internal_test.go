package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"

	learnermodel "github.com/altnovatrail/learner-model"
)

// The rule of the goal for the tutor — the lists of its items, their turns and the preview — on
// the examples of olympiad maths and school maths for grade 3 and at their edges. The reading of
// the learner model and the P of the candidates are set by hand, as for the rule; every
// candidate is in the corridor unless a test says otherwise.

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

func area(code string) GoalItem        { return GoalItem{Area: code} }
func toSkill(id string) GoalItem       { return GoalItem{Skill: id} }
func (w *many) goal(items ...GoalItem) { w.in.Goal = items }

// lists gives the IDs of the skills of each item's list in the second pass.
func (w *many) lists() [][]string {
	pr := ready(w.in, w.p)
	var out [][]string
	for _, l := range pr.goalLists(func(i int) []skillView { return pr.skills(i, true) }) {
		ids := []string{}
		for _, s := range l {
			ids = append(ids, s.view.id)
		}
		out = append(out, ids)
	}
	return out
}

func (w *many) wantLists(want ...[]string) {
	w.t.Helper()
	if got := w.lists(); !slices.EqualFunc(got, want, slices.Equal) {
		w.t.Errorf("lists %q, want %q", got, want)
	}
}

func (w *many) preview() []PreviewSkill { return ready(w.in, w.p).preview() }

func (w *many) wantPreview(want ...PreviewSkill) {
	w.t.Helper()
	if got := w.preview(); !slices.Equal(got, want) {
		w.t.Errorf("preview %+v, want %+v", got, want)
	}
}

func previewed(module, skill string, item int32) PreviewSkill {
	return PreviewSkill{Skill: skill, Module: module, Item: item}
}

func (w *many) practise(skill string) {
	w.skill(learnermodel.SkillReadout{Skill: skill, EvidenceCount: 3})
}

// An area takes its skills from every module, by depth — the tier, then the module's full ID, then
// the skill's —, those in progress first; a mastered skill and one closed by a prerequisite are in
// no list.
func TestGoalArea(t *testing.T) {
	w := goalWorld(t)
	w.goal(area("numbers"))
	// Tier 1 of both modules: school maths comes first by its module's ID; the skills of tier 2 wait
	// for times-tables.
	w.wantLists([]string{goTimes, goGaps})

	// counting-gaps in progress comes before times-tables, which is not.
	w.practise(goGaps)
	w.wantLists([]string{goGaps, goTimes})

	// times-tables mastered leaves the list and opens the skills of tier 2, by ID.
	w.mastered(goTimes)
	w.wantLists([]string{goGaps, goDiv, goFrac})

	// In progress too, a skill of tier 2 comes after one of tier 1.
	w.practise(goFrac)
	w.wantLists([]string{goGaps, goFrac, goDiv})

	// An area no skill has leads nowhere; logic is olympiad maths' alone.
	w.goal(area("space"), area("logic"))
	w.wantLists([]string{}, []string{goEnum})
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
	w.goal(area("logic"))
	w.wantLists([]string{sid("novatrail/m", "b"), sid("novatrail/m", "z"), sid("novatrail/m-x", "a")})
}

// A skill leads to its prerequisites of its module not mastered, through theirs too, by depth, then
// to itself, each only once open and within reach; an anchor skill holds a skill as the rule
// "open" has it, and the skills that teach it, in another module, are in no list.
func TestGoalSkillPrerequisites(t *testing.T) {
	grade, olymp := bothModules(t)
	w := newMany(t, olymp, grade)
	w.anchor(fractionsAnchor, learnermodel.AnchorHasNot, learnermodel.AnchorReasonNoEvidence)
	w.goal(toSkill(ratioSkill))
	// fractions-parts waits for arithmetic-tricks and the anchor, ratio-sharing for fractions-parts.
	w.wantLists([]string{tricksSkill})

	w.mastered(tricksSkill)
	w.wantLists([]string{})

	w.anchor(fractionsAnchor, learnermodel.AnchorHas, learnermodel.AnchorReasonNone)
	w.wantLists([]string{partsSkill})

	// The anchor unknown holds nothing either.
	w.anchor(fractionsAnchor, learnermodel.AnchorUnknown, learnermodel.AnchorReasonNoTeacher)
	w.wantLists([]string{partsSkill})

	w.mastered(partsSkill)
	w.wantLists([]string{ratioSkill})

	// Reached, the goal leads nowhere, even when a prerequisite is no longer mastered.
	w.mastered(ratioSkill)
	w.wantLists([]string{})
	w.practise(partsSkill)
	w.wantLists([]string{})

	// The tier orders the prerequisites: comparing-fractions needs fractions-of-a-whole, which needs
	// times-tables, and division-with-remainder is no prerequisite of it.
	w2 := goalWorld(t)
	w2.goal(toSkill(goComp))
	w2.wantLists([]string{goTimes})
	w2.mastered(goTimes)
	w2.wantLists([]string{goFrac})
	w2.mastered(goFrac)
	w2.wantLists([]string{goComp})
}

// A skill the current version of its module retired leads to the skills that replaced it — their
// prerequisites, then them, by depth —, as the learner model carries the progress to them; a skill
// of no module of the engine, and one no version retired, lead nowhere.
func TestGoalRetiredSkill(t *testing.T) {
	const m = "novatrail/retiring"
	band := learnermodel.BandRef{Place: 1, ID: "b"}
	base, first, second := sid(m, "base"), sid(m, "first"), sid(m, "second")
	skills := []learnermodel.Skill{
		{ID: base, Assessability: learnermodel.AssessabilityVerdict, Tier: 1},
		{ID: first, Assessability: learnermodel.AssessabilityVerdict, Prerequisites: []string{base}, Tier: 2},
		{ID: second, Assessability: learnermodel.AssessabilityVerdict, Tier: 1},
	}
	var tasks []learnermodel.Task
	for _, s := range []string{"base", "first", "second"} {
		tasks = append(tasks, exampleTask(m, s+"-1", band, 1, sid(m, s)))
	}
	g, err := learnermodel.NewGraph(m, []learnermodel.Band{{Place: 1, ID: "b"}}, skills,
		[]learnermodel.RetiredSkill{{ID: sid(m, "old"), ReplacedBy: []string{second, first}}}, tasks)
	if err != nil {
		t.Fatal(err)
	}
	mod := Module{Graph: g}
	for _, task := range tasks {
		mod.Pool = append(mod.Pool, Candidate{Task: task})
	}
	w := newMany(t, mod)
	w.goal(toSkill(sid(m, "old")), toSkill(sid(m, "gone")), toSkill(sid("novatrail/elsewhere", "old")))
	// first waits for base; base is its prerequisite, and second a replacement of tier 1.
	w.wantLists([]string{base, second}, []string{}, []string{})
	w.mastered(base)
	w.wantLists([]string{second, first}, []string{}, []string{})
}

// A skill out of reach is in no list: one whose easiest task is below the corridor, one with no task
// in the pool api gives — so the preview leaves out a skill with no tasks —, and one that waits for
// its lesson of the author's order, until it is handed out.
func TestGoalWithinReach(t *testing.T) {
	w := goalWorld(t)
	w.goal(area("numbers"))
	w.probabilities([]px{{"gaps-*", 0.4}})
	w.wantLists([]string{goTimes})

	// A probe or a repetition right puts it back within reach, as it does for the choice.
	w.in.Summary.Skills = append(w.in.Summary.Skills, SkillIssue{Skill: goGaps, Issued: true, LastIssued: exampleTime - 100,
		LastCode: ReasonProbe, LastResult: SkillResult{Skill: goGaps, Answered: 1, FirstRight: 1}, HasLast: true})
	w.wantLists([]string{goTimes, goGaps})

	w2 := goalWorld(t)
	w2.goal(area("numbers"))
	g := w2.moduleOf(goTimes)
	w2.in.Modules[g].Pool = slices.DeleteFunc(slices.Clone(w2.in.Modules[g].Pool), func(c Candidate) bool {
		return strings.HasPrefix(c.Task.ID, tid(grade3Math, "times-tables"))
	})
	w2.p[g] = w2.p[g][:len(w2.in.Modules[g].Pool)]
	// times-tables, with no task, has nothing to teach it, and holds no skill after it.
	w2.wantLists([]string{goGaps, goDiv, goFrac})

	e := essays(t, true)
	e.Areas = areas(e, "language", nil)
	w3 := newMany(t, e)
	w3.goal(area("language"))
	choosing := sid(englishEssays, "choosing-a-first-sentence")
	// choosing-a-first-sentence comes by the lesson first-sentences; the skills with a rubric or none
	// are the author's order's, and no list's.
	w3.wantLists([]string{})
	w3.issue(choosing, exampleTime-100)
	w3.wantLists([]string{choosing})
}

// The items take turns — [1], [1, 2], [1, 2, 1, 3] —, and a turn whose item's list is empty goes to
// the next item in the queue whose list is not; when every list is empty, the goal has no turn.
func TestGoalTurns(t *testing.T) {
	for n, want := range [][]int{nil, {0}, {0, 1}, {0, 1, 0, 2}} {
		if got := goalQueue(n); !slices.Equal(got, want) {
			t.Errorf("queue of %d items %v, want %v", n, got, want)
		}
	}
	full, empty := []goalSkill{{}}, []goalSkill(nil)
	turns := func(lists [][]goalSkill, n int64) []int {
		var out []int
		for k := range n {
			item, ok := goalTurn(lists, k)
			if !ok {
				out = append(out, -1)
				continue
			}
			out = append(out, item)
		}
		return out
	}
	for _, c := range []struct {
		lists [][]goalSkill
		want  []int
	}{
		{[][]goalSkill{full}, []int{0, 0, 0}},
		{[][]goalSkill{full, full}, []int{0, 1, 0, 1}},
		{[][]goalSkill{full, full, full}, []int{0, 1, 0, 2, 0, 1, 0, 2}},
		{[][]goalSkill{full, empty, full}, []int{0, 0, 0, 2}},
		{[][]goalSkill{empty, full, full}, []int{1, 1, 2, 2}},
		{[][]goalSkill{empty, empty, full}, []int{2, 2, 2, 2}},
		{[][]goalSkill{empty, empty}, []int{-1, -1}},
		{nil, []int{-1}},
	} {
		if got := turns(c.lists, int64(len(c.want))); !slices.Equal(got, c.want) {
			t.Errorf("turns of %d lists %v, want %v", len(c.lists), got, c.want)
		}
	}
	// A count from api past the range of an int, or below zero, still falls in the queue.
	if item, ok := goalTurn([][]goalSkill{full, full, full}, 1<<62+3); !ok || item != 2 {
		t.Errorf("turn 2^62+3 gives item %d, %v", item, ok)
	}
	if item, ok := goalTurn([][]goalSkill{full, full, full}, -1); !ok || item != 2 {
		t.Errorf("turn -1 gives item %d, %v", item, ok)
	}
}

// The preview gives five skills at most, each once, by the turns of the items from the first turn,
// each turn the first skill of its item's list not given before; a skill two items lead to is given
// once, by the item whose turn comes to it first; with no goal it gives none.
func TestGoalPreview(t *testing.T) {
	w := goalWorld(t)
	w.wantPreview()

	w.goal(area("numbers"))
	w.wantPreview(previewed(grade3Math, goTimes, 1), previewed(olympiadMath, goGaps, 1))

	w.mastered(goTimes)
	w.goal(area("numbers"), toSkill(goComp), area("logic"))
	// numbers: gaps, div, frac; comparing-fractions: frac; logic: enum. Turns 1, 2, 1, 3, 1, 2, …:
	// fractions-of-a-whole, both items' skill, is given once, by the second item, whose turn comes
	// first; then the second item's list is empty and its turns go on to the next item.
	w.wantPreview(previewed(olympiadMath, goGaps, 1), previewed(grade3Math, goFrac, 2), previewed(grade3Math, goDiv, 1),
		previewed(olympiadMath, goEnum, 3))

	// Five at most: of six, pigeonhole-basic and comparing-fractions in progress — open by their own
	// evidence — first, and fractions-of-a-whole, the last by depth, left out.
	o, g := olympiad(t), grade3(t)
	o.Areas, g.Areas = areas(o, "numbers", nil), areas(g, "numbers", nil)
	w2 := newMany(t, o, g)
	w2.mastered(goTimes)
	w2.practise(goPigeon)
	w2.practise(goComp)
	w2.goal(area("numbers"))
	w2.wantPreview(previewed(olympiadMath, goPigeon, 1), previewed(grade3Math, goComp, 1), previewed(olympiadMath, goEnum, 1),
		previewed(olympiadMath, goGaps, 1), previewed(grade3Math, goDiv, 1))
}

// The goal's checks: three items at most, each an area or a skill, none twice, and the areas of a
// module each skill of its graph once.
func TestGoalChecks(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(w *many)
		want string
	}{
		{"four items", func(w *many) { w.goal(area("a"), area("b"), area("c"), area("d")) }, "the goal has 4 items, more than 3"},
		{"neither", func(w *many) { w.goal(area("a"), GoalItem{}) }, "item 2 of the goal names neither an area nor a skill, or both"},
		{"both", func(w *many) { w.goal(GoalItem{Area: "a", Skill: goGaps}) }, "item 1 of the goal names neither an area nor a skill, or both"},
		{"twice", func(w *many) { w.goal(toSkill(goGaps), area("a"), toSkill(goGaps)) }, `skill "` + goGaps + `" comes twice in the goal`},
		{"area twice in its module", func(w *many) {
			w.in.Modules[0].Areas = append(w.in.Modules[0].Areas, SkillArea{Skill: goGaps, Area: "logic"})
		}, `skill "` + goGaps + `" comes twice in the areas of module "` + olympiadMath + `"`},
		{"area of another module's skill", func(w *many) {
			w.in.Modules[1].Areas = append(w.in.Modules[1].Areas, SkillArea{Skill: goGaps, Area: "logic"})
		}, `skill "` + goGaps + `" of the areas of module "` + grade3Math + `" is not in its graph`},
		{"retired twice", func(w *many) {
			old := sid(grade3Math, "old")
			w.in.Modules[1].Graph.Retired = []learnermodel.RetiredSkill{{ID: old, ReplacedBy: []string{goTimes}}, {ID: old, ReplacedBy: []string{goDiv}}}
		}, `retired skill "` + sid(grade3Math, "old") + `" comes twice in the graph of module "` + grade3Math + `"`},
		{"count below zero", func(w *many) { w.in.Summary.AcrossChoices = -1 }, "the summary counts -1 choices across the modules"},
	} {
		w := goalWorld(t)
		c.set(w)
		err := ready(w.in, w.p).checkGoal()
		if !errors.Is(err, ErrInvalid) || !strings.HasSuffix(err.Error(), ": "+c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
	w := goalWorld(t)
	w.goal(area("numbers"), toSkill(goComp), area("logic"))
	if err := ready(w.in, w.p).checkGoal(); err != nil {
		t.Errorf("a goal of three items: %v", err)
	}
}

// The goal steers the choice across the modules alone: with no goal, the areas and the count change
// nothing; nor do the goal and the count on the skill chosen on the map, or in a choice of a
// module's tasks, which api gives the task skill as the skill chosen; and on a turn of the goal
// across the modules the goal gives its skill with its item.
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
		w.goal(area("logic"), toSkill(goComp))
		if got := ready(w.in, w.p).choose(); got != onMap || got.Reason != ReasonSkillChosen {
			t.Errorf("on the map, at %d choices across the modules, with the goal chose %+v, without %+v", n, got, onMap)
		}
		w.goal()
	}

	w.in.MapSkill = ""
	w.goal(area("logic"), toSkill(goComp))
	w.in.Summary.AcrossChoices = 0
	w.placed(olympiadMath)
	if got := ready(w.in, w.p).choose(); got.Reason != ReasonToGoal || got.Item != 1 || got == before {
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
// turn of the goal is that module's own turn, with its codes; then the goal's skill comes. The
// module of another item's skill does not hold the goal back.
func TestGoalWaitsForPlacement(t *testing.T) {
	w := goalWorld(t)
	w.goal(area("logic"))
	w.issue(goEnum, exampleTime-day)
	toGoal := Choice{Kind: ChoiceTask, ID: tid(olympiadMath, "enum-12-d1-1"), Reason: ReasonToGoal, Item: 1}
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

	// School maths in its trial series, the module of the second item's skill, holds back no turn of
	// the first item; its own item's turn is its own turn.
	if w.readout(grade3Math).TrialOver {
		t.Fatal("school maths is past its trial series")
	}
	w.goal(area("logic"), toSkill(goTimes))
	w.in.Summary.AcrossChoices = 3
	check("the first item's turn, school maths in its trial series", toGoal)
	w.in.Summary.AcrossChoices = 1
	if got := ready(w.in, w.p).choose(); got.Reason == ReasonToGoal || got.Item != 0 ||
		!strings.HasPrefix(got.ID, grade3Math+"/") {
		t.Errorf("the second item's turn, school maths in its trial series: chose %+v", got)
	}
}

// Of every three choices across the modules, by the count before each, the first two are turns of
// the goal, counted from zero across the rounds, and the third the modules'.
func TestGoalTurnOf(t *testing.T) {
	type turn struct {
		k    int64
		goal bool
	}
	var got []turn
	for n := range int64(9) {
		k, goal := goalTurnOf(n)
		if !goal {
			k = -1
		}
		got = append(got, turn{k, goal})
	}
	want := []turn{{0, true}, {1, true}, {-1, false}, {2, true}, {3, true}, {-1, false}, {4, true}, {5, true}, {-1, false}}
	if !slices.Equal(got, want) {
		t.Errorf("turns %v, want %v", got, want)
	}
	// The largest count api may give still falls in a round, with no overflow.
	if k, goal := goalTurnOf(1<<63 - 1); !goal || k != 2*((1<<63-1)/3)+1 {
		t.Errorf("turn of the largest count: %d, %v", k, goal)
	}
}
