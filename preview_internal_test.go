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
// subject — numbers for maths, creativity for drawing — and, as an author would,
// combinatorics-enumeration and pigeonhole-basic of olympiad maths the area logic.

// releaseAreas gives the modules of the input the areas of their skills.
func releaseAreas(in Input) Input {
	in.Modules = slices.Clone(in.Modules)
	for i, m := range in.Modules {
		switch m.Graph.Module {
		case releaseOlympiad:
			in.Modules[i].Areas = areas(m, "numbers", map[string]string{oEnum: "logic", oPigeon: "logic"})
		case releaseGrade3:
			in.Modules[i].Areas = areas(m, "numbers", nil)
		case drawingModule:
			in.Modules[i].Areas = areas(m, "creativity", nil)
		}
	}
	return in
}

type previewScenario struct {
	name  string
	goal  string
	input func(rel map[string]release) golden
}

// withGrade3 adds school maths for grade 3, never practised, to a golden input.
func withGrade3(rel map[string]release, g golden) golden {
	g.modules = append(slices.Clone(g.modules), rel[releaseGrade3].forAge("under_13"))
	return g
}

// scenarioNamed is the input of the scenario of a set by its name.
func scenarioNamed(set []scenario, name string) func(rel map[string]release) golden {
	return set[slices.IndexFunc(set, func(s scenario) bool { return s.name == name })].input
}

var previewScenarios = []previewScenario{
	{"no-goal", "", olympiadQueue},
	{"numbers-across-maths", "numbers", bothMathsNew},
	{"numbers-in-progress-first", "numbers", func(rel map[string]release) golden {
		return withGrade3(rel, olympiadQueue(rel))
	}},
	{"logic-across-maths", "logic", func(rel map[string]release) golden {
		return withGrade3(rel, olympiadQueue(rel))
	}},
	{"numbers-past-the-first-tier", "numbers", grade3Mastered},
	// A skill whose tasks are all on pause after its lesson stays in the preview.
	{"numbers-on-pause", "numbers", scenarioNamed(grade3Scenarios, "after-the-lesson-second-pass")},
	// The goal has nothing to give now: every skill mastered, out of reach, waiting for its
	// lesson of the author's order, or of no module connected.
	{"nothing-the-area-mastered", "numbers", grade3AllMastered},
	{"nothing-within-reach", "logic", olympiadLadder},
	{"nothing-by-the-author-order", "creativity", func(rel map[string]release) golden {
		return golden{modules: []Module{rel[drawingModule].forAge("under_13")}}
	}},
	{"nothing-the-area-not-connected", "space", olympiadQueue},
}

// previewVector writes the line of one vector: its name, the goal, and the preview, each skill by
// its full ID less "novatrail/".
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
		parts = append(parts, strings.TrimPrefix(p.Skill, "novatrail/"))
	}
	if len(parts) == 0 {
		parts = []string{"none"}
	}
	goal := s.goal
	if goal == "" {
		goal = "none"
	}
	return fmt.Sprintf("%s goal=%s preview=%s", s.name, goal, strings.Join(parts, ","))
}

// TestGoldenPreview holds the preview of every scenario to its vector in testdata/preview.
func TestGoldenPreview(t *testing.T) {
	rel := goldenRelease(t)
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
	rel := goldenRelease(t)
	for _, set := range goldenSets {
		for _, s := range set.scenarios {
			in := s.input(rel).input(t)
			if in.Goal != "" {
				continue
			}
			want := vector(t, s, in)
			in = releaseAreas(in)
			in.Goal = "numbers"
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
		in.Goal = ""
		without := vector(t, s, in)
		if took := slices.Contains([]string{"goal", "4", "5"}, s.branch) || strings.HasPrefix(s.name, "placement-"); took != (with != without) {
			t.Errorf("goal/%s: with the goal\n%s\nwith none\n%s", s.name, with, without)
		}
	}
}

// withGoal gives a golden input a goal for the tutor, its modules the areas of their skills, and
// the count of the choices across the modules before it.
func withGoal(g golden, count int64, area string) golden {
	g.modules = releaseAreas(Input{Modules: g.modules}).Modules
	g.in.Goal, g.in.Summary.AcrossChoices = area, count
	return g
}

// comparingInSpace gives comparing-fractions of school maths the area space, as an author could:
// an area of one skill of one module.
func comparingInSpace(g golden) golden {
	g.modules = slices.Clone(g.modules)
	for i, m := range g.modules {
		if m.Graph.Module == releaseGrade3 {
			g.modules[i].Areas = areas(m, "numbers", map[string]string{gComparing: "space"})
		}
	}
	return g
}

// bothMathsNew is olympiad maths and school maths for grade 3, neither practised.
func bothMathsNew(rel map[string]release) golden {
	return golden{modules: []Module{rel[releaseOlympiad].forAge("under_13"), rel[releaseGrade3].forAge("under_13")}, grade: learnerGrade3}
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
// goal's turns, the first two of every three choices by the count; the branches that come before a
// turn of the goal or take it, and the placement of the module of the goal's skill; the modules'
// turn, the third; and an area with nothing within reach. Where a module of the goal's skill is to
// place the learner no more, the vector has it placed.
var goalScenarios = []scenario{
	// An area leads across the modules: logic is olympiad maths', while the modules' turn would give
	// school maths, never handed out.
	{"area-across-the-modules", "goal", func(rel map[string]release) golden {
		return withGoal(placed(bothMathsNew(rel), releaseOlympiad), 0, "logic")
	}},
	// The third choice of three is the modules' turn, as with no goal: school maths', by the bottom
	// of the ladder.
	{"third-choice-the-modules-turn", "9-new", func(rel map[string]release) golden {
		return withGoal(bothMathsNew(rel), 2, "logic")
	}},
	// A skill in progress leads its area: counting-gaps, while times-tables, never practised, is out
	// of reach at the level the model starts from.
	{"area-in-progress-first", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, olympiadQueue(rel)), releaseOlympiad), 1, "numbers")
	}},
	// While the module of the goal's skill places the learner, the goal's turn is that module's own:
	// in its trial series, olympiad maths never practised gives its new skill where the modules' turn
	// would give school maths; past it, with at most five choices before, its skill of the lowest tier
	// not handed out; past five choices, the goal's skill.
	{"placement-in-the-trial-series", "6", func(rel map[string]release) golden {
		return withGoal(bothMathsNew(rel), 0, "logic")
	}},
	{"placement-the-lowest-tier-first", "6", func(rel map[string]release) golden {
		return withGoal(withGrade3(rel, enumerationOnly(rel)), 0, "logic")
	}},
	{"placement-over-past-five-choices", "goal", func(rel map[string]release) golden {
		return withGoal(placed(withGrade3(rel, enumerationOnly(rel)), releaseOlympiad), 0, "logic")
	}},
	// Nothing in the area within reach: the goal's turn is the modules', as with no goal — the
	// bottom of the ladder, and every skill of the area mastered.
	{"nothing-within-reach", "9-new", func(rel map[string]release) golden {
		return withGoal(olympiadLadder(rel), 0, "logic")
	}},
	{"nothing-the-area-mastered", "8", func(rel map[string]release) golden {
		return withGoal(grade3AllMastered(rel), 0, "numbers")
	}},
	// In the module of the goal's skill, the probe and the repetition on their turns come first,
	// though the modules' turn would be the other module's.
	{"probe-in-the-goal-module", "4", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		g.state.Modules[0].Skills[1] = practised(oGaps, -3, 6, goldenTime-2*day)
		g.in.Summary.Modules = []ModuleChoices{{Module: releaseOlympiad, Choices: 11}}
		return withGoal(withGrade3(rel, g), 0, "logic")
	}},
	{"repetition-in-the-goal-module", "5", func(rel map[string]release) golden {
		return comparingInSpace(withGoal(bothMathsMastered(rel, 13), 1, "space"))
	}},
	{"goal-off-the-repetition-turn", "goal", func(rel map[string]release) golden {
		return comparingInSpace(withGoal(bothMathsMastered(rel, 14), 1, "space"))
	}},
	// The lesson of an open run and consolidation take a turn of the goal.
	{"open-run-on-the-goal-turn", "1", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		l := lessonNamed(g.modules[0], "pigeonhole-basic-grades-3-4")
		g.in.Runs = append(g.in.Runs, Run{Lesson: l.ID, Skills: l.Skills})
		return withGoal(g, 0, "numbers")
	}},
	{"consolidation-on-the-goal-turn", "3", func(rel map[string]release) golden {
		g := withGrade3(rel, olympiadQueue(rel))
		g.in.Last, g.in.HasLast = failedOn(tid(releaseOlympiad, "gaps-34-d3-1"), oGaps), true
		return withGoal(g, 0, "numbers")
	}},
	// A skill chosen on the map reads no goal.
	{"map-reads-no-goal", "2", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		g.in.MapSkill = oPigeon
		return withGoal(g, 0, "numbers")
	}},
}

// The properties of the preview, on the random inputs of the choice's properties with a random goal:
//   - it refuses nothing a choice takes, and the same input gives the same preview, in any order of
//     its lists and with a skill chosen on the map or not, and leaves the input as it was;
//   - five skills at most, each once, each of its module and of the goal's area, toward the goal:
//     within reach in the second pass and not mastered, in the order of the area's list;
//   - it is empty when, and only when, no skill of the area with a verdict across the modules is
//     toward the goal in the second pass: with a goal, the area has nothing within reach.
func TestPreviewProperties(t *testing.T) {
	rel := readRelease(t)
	rng := rand.New(rand.NewPCG(35, 2026))
	counts := map[int]int{}
	for k := range propertyInputs {
		in := releaseAreas(randomInput(t, rng, rel))
		in.Goal = randomGoal(rng)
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
		toward := 0
		for i, m := range in.Modules {
			for _, v := range pr.skills(i, true) {
				if towardGoal(v) && slices.Contains(m.Areas, SkillArea{Skill: v.id, Area: in.Goal}) {
					toward++
				}
			}
		}
		if in.Goal == "" {
			toward = 0
		}
		if len(got) != min(toward, previewSkills) {
			t.Fatalf("input %d: %d skills of the area %q toward the goal, the preview %+v", k, toward, in.Goal, got)
		}
		list := pr.areaList(func(i int) []skillView { return pr.skills(i, true) })
		for j, p := range got {
			if slices.ContainsFunc(got[:j], func(q PreviewSkill) bool { return q.Skill == p.Skill }) {
				t.Fatalf("input %d: %s twice in %+v", k, p.Skill, got)
			}
			i := slices.IndexFunc(in.Modules, func(m Module) bool { return m.Graph.Module == p.Module })
			if i < 0 || !strings.HasPrefix(p.Skill, p.Module+"/") {
				t.Fatalf("input %d: %+v is of no module of the engine", k, p)
			}
			if !slices.Contains(in.Modules[i].Areas, SkillArea{Skill: p.Skill, Area: in.Goal}) || list[j].view.id != p.Skill {
				t.Fatalf("input %d: %+v is not the area's %d-th", k, p, j+1)
			}
		}
	}
	if counts[0] == 0 || counts[previewSkills] == 0 || counts[0]+counts[previewSkills] == propertyInputs {
		t.Errorf("previews by their sizes %v: some sizes went unchecked", counts)
	}
}

// randomGoal draws no goal or an area: one of the release's skills, or one none of them has.
func randomGoal(rng *rand.Rand) string {
	return []string{"", "numbers", "logic", "space"}[rng.IntN(4)]
}

// PreviewGoal refuses what Choose refuses, and what the goal's checks refuse, before it reads a list.
func TestPreviewGoalRefuses(t *testing.T) {
	rel := readRelease(t)
	in := releaseAreas(olympiadQueue(rel).input(t))
	in.Goal = "logic"
	in.Modules[0].Areas = append(slices.Clone(in.Modules[0].Areas), SkillArea{Skill: oEnum, Area: "numbers"})
	if _, err := PreviewGoal(in); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), `skill "`+oEnum+`" comes twice in the areas`) {
		t.Errorf("a skill twice in a module's areas: %v", err)
	}
	in = releaseAreas(olympiadQueue(rel).input(t))
	in.Goal = "logic"
	in.Modules = append(in.Modules, in.Modules[0])
	if _, err := PreviewGoal(in); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "comes twice") {
		t.Errorf("a module twice: %v", err)
	}
}

// leftScenarios are the vectors of AreaLeft beside the preview: an area left with the preview empty
// — in a lesson after wrong answers, out of reach, waiting for its lesson of the author's order —,
// and an area with nothing left — mastered, with no task of the pool, of no module connected.
var leftScenarios = []previewScenario{
	{"no-goal", "", olympiadQueue},
	{"left-across-maths", "numbers", bothMathsNew},
	{"left-before-the-lesson", "logic", olympiadQueue},
	// The lesson of combinatorics-enumeration again, its run open, after wrong answers in it that
	// put the skill below the corridor: the preview empties, and the area is left as before.
	{"left-in-a-lesson-after-wrong-answers", "logic", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		l := lessonNamed(g.modules[0], "combinatorics-enumeration-grades-3-4")
		g.state.Modules = slices.Clone(g.state.Modules)
		g.state.Modules[0].Skills = slices.Clone(g.state.Modules[0].Skills)
		g.state.Modules[0].Skills[0] = practised(oEnum, -4, 10, goldenTime-60)
		g.in.Runs = append(slices.Clone(g.in.Runs), Run{Lesson: l.ID, Skills: l.Skills})
		g.in.Last, g.in.HasLast = failedOn(l.Tasks[0].ID, oEnum), true
		g.in.Last.InLesson, g.in.Last.Lesson = true, l.ID
		return g
	}},
	{"left-out-of-reach", "logic", olympiadLadder},
	{"left-by-the-author-order", "creativity", func(rel map[string]release) golden {
		return golden{modules: []Module{rel[drawingModule].forAge("under_13")}}
	}},
	{"none-left-the-area-mastered", "numbers", grade3AllMastered},
	{"none-left-no-task", "logic", func(rel map[string]release) golden {
		g := olympiadQueue(rel)
		g.modules = slices.Clone(g.modules)
		g.modules[0].Pool = slices.DeleteFunc(slices.Clone(g.modules[0].Pool), func(c Candidate) bool {
			return slices.ContainsFunc(primaries(c.Task), func(s string) bool { return s == oEnum || s == oPigeon })
		})
		return g
	}},
	{"none-left-the-area-not-connected", "space", olympiadQueue},
}

// TestGoldenAreaLeft holds AreaLeft of every scenario, beside its preview, to its vector in
// testdata/preview/left.txt.
func TestGoldenAreaLeft(t *testing.T) {
	rel := goldenRelease(t)
	var b strings.Builder
	for _, s := range leftScenarios {
		in := releaseAreas(s.input(rel).input(t))
		in.Goal = s.goal
		left, err := AreaLeft(in)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		word := "no"
		if left {
			word = "yes"
		}
		b.WriteString(previewVector(t, s, in) + " left=" + word + "\n")
	}
	got := b.String()
	path := filepath.Join("testdata", "preview", "left.txt")
	if os.Getenv(updateEnv) == "1" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want := string(readFile(t, path)); got != want {
		t.Fatalf("%s: AreaLeft is\n%s\nnot\n%s", path, got, want)
	}
}
