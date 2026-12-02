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

// TestGoldenChooseWithGoal holds every vector of the choice with a goal, its areas and a count of
// the choices across the modules beside the input: Choose does not read them.
func TestGoldenChooseWithGoal(t *testing.T) {
	rel := readRelease(t)
	for _, set := range goldenSets {
		for _, s := range set.scenarios {
			in := s.input(rel).input(t)
			want := vector(t, s, in)
			in = releaseAreas(in)
			in.Goal = []GoalItem{{Area: "logic"}, {Skill: gComparing}, {Area: "numbers"}}
			in.Summary.AcrossChoices = 4
			if got := vector(t, s, in); got != want {
				t.Errorf("%s/%s: with the goal\n%s\nnot\n%s", set.file, s.name, got, want)
			}
		}
	}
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
