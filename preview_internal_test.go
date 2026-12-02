package engine

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	learnermodel "github.com/altnovatrail/learner-model"
)

// The golden vectors of the preview of the goal for the tutor, on the graphs of the packages of the
// release of modules, read by the learner model's real Read, as the golden vectors of the choice:
// testdata/preview/preview.txt, which ENGINE_UPDATE=1 writes. The packages are of a version of the
// module format before areas, so the test gives each skill the fallback area of its module's
// subject — numbers for maths, language for writing — and, as an author would, combinatorics-
// enumeration and pigeonhole-basic of olympiad maths the area logic.

// releaseAreas gives the modules of the input the areas of their skills.
func releaseAreas(in Input) Input {
	in.Modules = slices.Clone(in.Modules)
	for i, m := range in.Modules {
		switch m.Graph.Module {
		case releaseOlympiad:
			in.Modules[i].Areas = areas(m, "numbers", map[string]string{oEnum: "logic", oPigeon: "logic"})
		case releaseGrade3:
			in.Modules[i].Areas = areas(m, "numbers", nil)
		case releaseEssays:
			in.Modules[i].Areas = areas(m, "language", nil)
		}
	}
	return in
}

type previewScenario struct {
	name  string
	goal  []GoalItem
	input func(rel map[string]release) golden
}

// withGrade3 adds school maths for grade 3, never practised, to a golden input.
func withGrade3(rel map[string]release, g golden) golden {
	g.modules = append(slices.Clone(g.modules), rel[releaseGrade3].forAge("under_13"))
	return g
}

var previewScenarios = []previewScenario{
	{"no-goal", nil, olympiadQueue},
	{"numbers-across-maths", []GoalItem{{Area: "numbers"}}, func(rel map[string]release) golden {
		return golden{modules: []Module{rel[releaseOlympiad].forAge("under_13"), rel[releaseGrade3].forAge("under_13")}, grade: learnerGrade3}
	}},
	{"numbers-in-progress-first", []GoalItem{{Area: "numbers"}}, func(rel map[string]release) golden {
		return withGrade3(rel, olympiadQueue(rel))
	}},
	{"skill-and-its-prerequisites", []GoalItem{{Skill: gComparing}}, func(rel map[string]release) golden {
		return golden{modules: []Module{rel[releaseGrade3].forAge("under_13")}, grade: learnerGrade3}
	}},
	{"skill-prerequisites-mastered", []GoalItem{{Skill: gComparing}}, grade3Mastered},
	{"skill-reached", []GoalItem{{Skill: gComparing}}, grade3AllMastered},
	{"retired-skill", []GoalItem{{Skill: sid(releaseGrade3, "fractions")}}, func(rel map[string]release) golden {
		m := rel[releaseGrade3].forAge("under_13")
		var tasks []learnermodel.Task
		for _, c := range rel[releaseGrade3].module.Pool {
			tasks = append(tasks, c.Task)
		}
		g, err := learnermodel.NewGraph(releaseGrade3, m.Graph.Bands, m.Graph.Skills,
			[]learnermodel.RetiredSkill{{ID: sid(releaseGrade3, "fractions"), ReplacedBy: []string{gFractions, gComparing}}}, tasks)
		if err != nil {
			panic(err)
		}
		m.Graph = g
		gl := grade3Mastered(rel)
		gl.modules = []Module{m}
		gl.state.Modules[0].Skills = slices.DeleteFunc(slices.Clone(gl.state.Modules[0].Skills), func(s learnermodel.SkillState) bool { return s.Skill == gFractions })
		return gl
	}},
	{"three-items-one-empty", []GoalItem{{Area: "logic"}, {Area: "language"}, {Skill: gComparing}}, func(rel map[string]release) golden {
		g := withGrade3(rel, olympiadQueue(rel))
		g.modules = append(g.modules, rel[releaseEssays].forAge("under_13"))
		return g
	}},
	{"one-skill-two-items", []GoalItem{{Area: "numbers"}, {Skill: gTimes}}, func(rel map[string]release) golden {
		return golden{modules: []Module{rel[releaseOlympiad].forAge("under_13"), rel[releaseGrade3].forAge("under_13")}, grade: learnerGrade3}
	}},
	{"nothing-within-reach", []GoalItem{{Area: "logic"}}, olympiadLadder},
	{"module-not-connected", []GoalItem{{Skill: gTimes}, {Area: "space"}}, olympiadQueue},
}

func goalText(goal []GoalItem) string {
	var parts []string
	for _, it := range goal {
		if it.Area != "" {
			parts = append(parts, "area:"+it.Area)
		} else {
			parts = append(parts, "skill:"+strings.TrimPrefix(it.Skill, "novatrail/"))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ",")
}

// previewVector writes the line of one vector: its name, the goal, and the preview, each skill by
// the number of its item and its full ID less "novatrail/".
func previewVector(t *testing.T, s previewScenario, in Input) string {
	t.Helper()
	got, err := PreviewGoal(in)
	if err != nil {
		t.Fatalf("%s: %v", s.name, err)
	}
	var parts []string
	for _, p := range got {
		if !strings.HasPrefix(p.Skill, p.Module+"/skill/") {
			t.Fatalf("%s: skill %s with module %s", s.name, p.Skill, p.Module)
		}
		parts = append(parts, fmt.Sprintf("%d:%s", p.Item, strings.TrimPrefix(p.Skill, "novatrail/")))
	}
	if len(parts) == 0 {
		parts = []string{"none"}
	}
	return fmt.Sprintf("%s goal=%s preview=%s", s.name, goalText(s.goal), strings.Join(parts, ","))
}

// TestGoldenPreview holds the preview of every scenario to its vector in testdata/preview.
func TestGoldenPreview(t *testing.T) {
	rel := readRelease(t)
	var b strings.Builder
	for _, s := range previewScenarios {
		in := releaseAreas(s.input(rel).input(t))
		in.Goal = s.goal
		b.WriteString(previewVector(t, s, in) + "\n")
	}
	got := b.String()
	path := filepath.Join("testdata", "preview", "preview.txt")
	if os.Getenv(updateEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want := string(readFile(t, path)); got != want {
		t.Fatalf("%s: the preview is\n%s\nnot\n%s", path, got, want)
	}
}

// TestGoldenChooseWithGoal holds every vector of the choice with no goal on the modules' turn of a
// goal — the third choice across the modules of three, by the count —, with a goal and its areas
// beside the input: the modules' turn is the choice with no goal. The vectors of the goal, which
// have a goal of their own, are left out.
func TestGoldenChooseWithGoal(t *testing.T) {
	rel := readRelease(t)
	for _, set := range goldenSets {
		for _, s := range set.scenarios {
			in := s.input(rel).input(t)
			if len(in.Goal) > 0 {
				continue
			}
			want := vector(t, s, in)
			in = releaseAreas(in)
			in.Goal = []GoalItem{{Area: "logic"}, {Skill: gComparing}, {Area: "numbers"}}
			for _, n := range []int64{2, 5, 302} {
				in.Summary.AcrossChoices = n
				if got := vector(t, s, in); got != want {
					t.Errorf("%s/%s: with the goal, at %d choices across the modules\n%s\nnot\n%s", set.file, s.name, n, got, want)
				}
			}
		}
	}
	// A vector of the goal whose branch is the goal's, or the probe or the repetition its turn gives
	// in its module, or the placement of that module, is another choice with no goal; one of any
	// other branch is the same.
	for _, s := range goalScenarios {
		in := s.input(rel).input(t)
		with := vector(t, s, in)
		in.Goal = nil
		without := vector(t, s, in)
		if took := slices.Contains([]string{"goal", "4", "5"}, s.branch) || strings.HasPrefix(s.name, "placement-"); took != (with != without) {
			t.Errorf("goal/%s: with the goal\n%s\nwith none\n%s", s.name, with, without)
		}
	}
}

// withGoal gives a golden input a goal for the tutor, its modules the areas of their skills, and
// the count of the choices across the modules before it.
func withGoal(g golden, count int64, goal ...GoalItem) golden {
	g.modules = releaseAreas(Input{Modules: g.modules}).Modules
	g.in.Goal, g.in.Summary.AcrossChoices = goal, count
	return g
}

// bothMathsNew is olympiad maths and school maths for grade 3, neither practised.
func bothMathsNew(rel map[string]release) golden {
	return golden{modules: []Module{rel[releaseOlympiad].forAge("under_13"), rel[releaseGrade3].forAge("under_13")}, grade: learnerGrade3}
}

// timesTablesMastered is olympiad maths in its queue and school maths with times-tables mastered and
// its lesson passed, handed out a day ago, after the olympiad's skills: the next modules' turn is
// olympiad maths'.
func timesTablesMastered(rel map[string]release) golden {
	g := olympiadQueue(rel)
	m := rel[releaseGrade3].forAge("under_13")
	g.modules = append(g.modules, m)
	g.state.Modules = append(g.state.Modules, module(releaseGrade3, 0.5, grade3Band, masteredState(gTimes, 1, 400, goldenTime-day)))
	g.in.Runs = append(g.in.Runs, passed(lessonNamed(m, "times-tables"), goldenTime-day))
	g.in.Summary.Skills = append(g.in.Summary.Skills, issued(goldenTime-day, gTimes)...)
	return g
}

// bothMathsMastered is olympiad maths in its queue and school maths as grade3Mastered has it, with
// the choices of school maths counted before: school maths was handed out last, so the next modules'
// turn is olympiad maths'.
func bothMathsMastered(rel map[string]release, choices int64) golden {
	g := olympiadQueue(rel)
	gr := grade3Mastered(rel)
	g.modules = append(g.modules, gr.modules...)
	g.state.Modules = append(g.state.Modules, gr.state.Modules...)
	g.in.Runs = append(g.in.Runs, gr.in.Runs...)
	g.in.Summary.Skills = append(g.in.Summary.Skills, gr.in.Summary.Skills...)
	g.in.Summary.Modules = []ModuleChoices{{Module: releaseGrade3, Choices: choices}}
	return g
}

// placed gives each module named that has no state a state past its trial series — olympiad maths
// at about the start of grade 3, school maths as its other vectors have it — and, when the summary
// counts none of its choices, one choice more than its placement takes, so that the goal's turn is
// the goal's. A module that has a state or a row keeps it as it is.
func placed(g golden, modules ...string) golden {
	g.state.Modules = slices.Clone(g.state.Modules)
	g.in.Summary.Modules = slices.Clone(g.in.Summary.Modules)
	for _, id := range modules {
		if !slices.ContainsFunc(g.state.Modules, func(m learnermodel.ModuleState) bool { return m.Module == id }) {
			level, band := 2.0, band34
			if id == releaseGrade3 {
				level, band = 0.5, grade3Band
			}
			g.state.Modules = append(g.state.Modules, module(id, level, band))
		}
		if !slices.ContainsFunc(g.in.Summary.Modules, func(m ModuleChoices) bool { return m.Module == id }) {
			g.in.Summary.Modules = append(g.in.Summary.Modules, ModuleChoices{Module: id, Choices: placementChoices + 1})
		}
	}
	return g
}

// enumerationOnly is olympiad maths as olympiadQueue has it, but for counting-gaps, neither
// practised nor handed out: a skill of the lowest tier still new.
func enumerationOnly(rel map[string]release) golden {
	g := olympiadQueue(rel)
	g.state.Modules = slices.Clone(g.state.Modules)
	g.state.Modules[0].Skills = slices.DeleteFunc(slices.Clone(g.state.Modules[0].Skills), func(s learnermodel.SkillState) bool { return s.Skill == oGaps })
	g.in.Runs = slices.DeleteFunc(slices.Clone(g.in.Runs), func(r Run) bool { return slices.Contains(r.Skills, oGaps) })
	g.in.Summary.Skills = slices.DeleteFunc(slices.Clone(g.in.Summary.Skills), func(s SkillIssue) bool { return s.Skill == oGaps })
	return g
}

// goalScenarios are the vectors of the goal for the tutor in the choice across the modules: the
// goal's turns, the first two of every three choices by the count, with the turns of its items; the
// branches that come before a turn of the goal or take it, and the placement of the module of the
// goal's skill; and the modules' turn, the third. Where a module of the goal's skill is to place
// the learner no more, the vector has it placed.
var goalScenarios = []scenario{
	// An area leads across the modules: logic is olympiad maths', while the modules' turn would give
	// school maths, never handed out.
	{"area-across-the-modules", "goal", func(rel map[string]release) golden {
		return withGoal(placed(bothMathsNew(rel), releaseOlympiad), 0, GoalItem{Area: "logic"})
	}},
	// The third choice of three is the modules' turn, as with no goal.
	{"third-choice-the-modules-turn", "6", func(rel map[string]release) golden {
		return withGoal(bothMathsNew(rel), 2, GoalItem{Area: "logic"})
	}},
	// A skill in progress comes first in its area: counting-gaps, before times-tables, never practised.
	{"area-in-progress-first", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, olympiadQueue(rel)), releaseOlympiad), 1, GoalItem{Area: "numbers"})
	}},
	// A skill leads through its prerequisites: comparing-fractions to times-tables first, then to
	// fractions-of-a-whole, with the lesson on the new skill.
	{"skill-its-first-prerequisite", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, olympiadQueue(rel)), releaseGrade3), 3, GoalItem{Skill: gComparing})
	}},
	{"skill-its-next-prerequisite", "goal", func(rel map[string]release) golden {
		return withGoal(timesTablesMastered(rel), 4, GoalItem{Skill: gComparing})
	}},
	// A retired skill leads to the skills that replaced it.
	{"retired-skill", "goal", func(rel map[string]release) golden {
		m := rel[releaseGrade3].forAge("under_13")
		var tasks []learnermodel.Task
		for _, c := range rel[releaseGrade3].module.Pool {
			tasks = append(tasks, c.Task)
		}
		gr, err := learnermodel.NewGraph(releaseGrade3, m.Graph.Bands, m.Graph.Skills,
			[]learnermodel.RetiredSkill{{ID: sid(releaseGrade3, "fractions"), ReplacedBy: []string{gFractions, gComparing}}}, tasks)
		if err != nil {
			panic(err)
		}
		m.Graph = gr
		g := grade3Mastered(rel)
		g.modules = []Module{m}
		g.state.Modules[0].Skills = slices.DeleteFunc(slices.Clone(g.state.Modules[0].Skills), func(s learnermodel.SkillState) bool { return s.Skill == gFractions })
		return withGoal(g, 0, GoalItem{Skill: sid(releaseGrade3, "fractions")})
	}},
	// An item whose list is empty gives its turn to the next: space leads nowhere, logic does.
	{"empty-item-skipped", "goal", func(rel map[string]release) golden {
		return withGoal(placed(bothMathsNew(rel), releaseOlympiad), 0, GoalItem{Area: "space"}, GoalItem{Area: "logic"})
	}},
	// Three items take turns 1, 2, 1, 3: the fourth turn of the goal, at the count 4, is the third
	// item's.
	{"third-item-its-turn", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, olympiadQueue(rel)), releaseGrade3), 4, GoalItem{Area: "logic"}, GoalItem{Area: "space"}, GoalItem{Skill: gComparing})
	}},
	// While the module of the goal's skill places the learner, the goal's turn is that module's own:
	// in its trial series, olympiad maths never practised gives its new skill where the modules' turn
	// would give school maths; past it, with at most five choices before, its skill of the lowest tier
	// not handed out; past five choices, the goal's skill.
	{"placement-in-the-trial-series", "6", func(rel map[string]release) golden {
		return withGoal(bothMathsNew(rel), 0, GoalItem{Area: "logic"})
	}},
	{"placement-the-lowest-tier-first", "6", func(rel map[string]release) golden {
		return withGoal(withGrade3(rel, enumerationOnly(rel)), 0, GoalItem{Area: "logic"})
	}},
	{"placement-over-past-five-choices", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, enumerationOnly(rel)), releaseOlympiad), 0, GoalItem{Area: "logic"})
	}},
	// Every list empty: the goal's turn is the modules', as with no goal — here the bottom of the
	// ladder.
	{"every-list-empty", "9-new", func(rel map[string]release) golden {
		return withGoal(olympiadLadder(rel), 0, GoalItem{Area: "logic"})
	}},
	// In the module of the goal's skill, the probe and the repetition on their turns come first,
	// though the modules' turn would be the other module's.
	{"probe-in-the-goal-module", "4", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		g.state.Modules[0].Skills[1] = practised(oGaps, -3, 6, goldenTime-2*day)
		g.in.Summary.Modules = []ModuleChoices{{Module: releaseOlympiad, Choices: 11}}
		return withGoal(withGrade3(rel, g), 0, GoalItem{Area: "logic"})
	}},
	{"repetition-in-the-goal-module", "5", func(rel map[string]release) golden {
		return withGoal(bothMathsMastered(rel, 13), 1, GoalItem{Skill: gComparing})
	}},
	{"goal-off-the-repetition-turn", "goal", func(rel map[string]release) golden {
		return withGoal(bothMathsMastered(rel, 14), 1, GoalItem{Skill: gComparing})
	}},
	// The lesson of an open run and consolidation take a turn of the goal.
	{"open-run-on-the-goal-turn", "1", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		l := lessonNamed(g.modules[0], "pigeonhole-basic-grades-3-4")
		g.in.Runs = append(g.in.Runs, Run{Lesson: l.ID, Skills: l.Skills})
		return withGoal(g, 0, GoalItem{Area: "numbers"})
	}},
	{"consolidation-on-the-goal-turn", "3", func(rel map[string]release) golden {
		g := withGrade3(rel, olympiadQueue(rel))
		g.in.Last, g.in.HasLast = failedOn(tid(releaseOlympiad, "gaps-34-d3-1"), oGaps), true
		return withGoal(g, 0, GoalItem{Skill: gComparing})
	}},
	// A skill chosen on the map reads no goal.
	{"map-reads-no-goal", "2", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		g.in.MapSkill = oPigeon
		return withGoal(g, 0, GoalItem{Area: "numbers"})
	}},
}

// The properties of the preview, on the random inputs of the choice's properties with a random goal:
//   - it refuses nothing a choice takes, and the same input gives the same preview, in any order of
//     its lists and with a skill chosen on the map or not, and leaves the input as it was;
//   - five skills at most, each once, each of its module, by an item of the goal, and toward the
//     goal: within reach in the second pass, not mastered, and in the list of its item.
func TestPreviewProperties(t *testing.T) {
	rel := readRelease(t)
	rng := rand.New(rand.NewPCG(33, 2026))
	counts := map[int]int{}
	for k := range propertyInputs {
		in := releaseAreas(randomInput(t, rng, rel))
		in.Goal = randomGoal(rng, in)
		before := fmt.Sprintf("%#v", in)
		got, err := PreviewGoal(in)
		if err != nil {
			t.Fatalf("input %d: %v", k, err)
		}
		if after := fmt.Sprintf("%#v", in); after != before {
			t.Fatalf("input %d: the preview changed its input", k)
		}
		if again, _ := PreviewGoal(in); !slices.Equal(again, got) {
			t.Fatalf("input %d: %+v, then %+v", k, got, again)
		}
		if in.MapSkill != "" {
			off := in
			off.MapSkill = ""
			if other, _ := PreviewGoal(off); !slices.Equal(other, got) {
				t.Fatalf("input %d: %+v on the map, %+v off it", k, got, other)
			}
		}
		sh := shuffledInput(rng, in)
		for i := range sh.Modules {
			sh.Modules[i].Areas = shuffled(rng, sh.Modules[i].Areas)
		}
		if other, _ := PreviewGoal(sh); !slices.Equal(other, got) {
			t.Fatalf("input %d: %+v, and %+v in another order", k, got, other)
		}
		counts[len(got)]++
		if len(got) > previewSkills {
			t.Fatalf("input %d: %d skills", k, len(got))
		}
		pr, _ := prepare(in)
		lists := pr.goalLists(func(i int) []skillView { return pr.skills(i, true) })
		for j, p := range got {
			if slices.ContainsFunc(got[:j], func(q PreviewSkill) bool { return q.Skill == p.Skill }) {
				t.Fatalf("input %d: %s twice in %+v", k, p.Skill, got)
			}
			if p.Item < 1 || int(p.Item) > len(in.Goal) {
				t.Fatalf("input %d: item %d of a goal of %d", k, p.Item, len(in.Goal))
			}
			i := slices.IndexFunc(in.Modules, func(m Module) bool { return m.Graph.Module == p.Module })
			if i < 0 || !strings.HasPrefix(p.Skill, p.Module+"/") {
				t.Fatalf("input %d: %+v is of no module of the engine", k, p)
			}
			v := pr.skills(i, true)[slices.IndexFunc(pr.skills(i, true), func(v skillView) bool { return v.id == p.Skill })]
			if !towardGoal(v) || !slices.ContainsFunc(lists[p.Item-1], func(g goalSkill) bool { return g.view.id == p.Skill }) {
				t.Fatalf("input %d: %+v is not toward its item", k, p)
			}
		}
	}
	if counts[0] == 0 || counts[previewSkills] == 0 || counts[0]+counts[previewSkills] == propertyInputs {
		t.Errorf("previews by their sizes %v: some sizes went unchecked", counts)
	}
}

// randomGoal draws up to three items, none twice: an area, a skill of a module of the engine, or a
// skill of a module not there.
func randomGoal(rng *rand.Rand, in Input) []GoalItem {
	var goal []GoalItem
	for range rng.IntN(4) {
		var item GoalItem
		switch rng.IntN(3) {
		case 0:
			item.Area = []string{"numbers", "logic", "language", "space"}[rng.IntN(4)]
		case 1:
			m := in.Modules[rng.IntN(len(in.Modules))]
			item.Skill = m.Graph.Skills[rng.IntN(len(m.Graph.Skills))].ID
		default:
			item.Skill = sid("novatrail/not-connected", "skill")
		}
		if !slices.Contains(goal, item) {
			goal = append(goal, item)
		}
	}
	return goal
}

// PreviewGoal refuses what Choose refuses, and a goal its checks refuse, before it reads a list.
func TestPreviewGoalRefuses(t *testing.T) {
	rel := readRelease(t)
	in := releaseAreas(olympiadQueue(rel).input(t))
	in.Goal = []GoalItem{{Area: "logic"}, {Area: "logic"}}
	if _, err := PreviewGoal(in); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), `area "logic" comes twice in the goal`) {
		t.Errorf("a goal with an item twice: %v", err)
	}
	in.Goal = []GoalItem{{Area: "logic"}}
	in.Modules = append(in.Modules, in.Modules[0])
	if _, err := PreviewGoal(in); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "comes twice") {
		t.Errorf("a module twice: %v", err)
	}
}
