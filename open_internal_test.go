package engine

import (
	"testing"

	learnermodel "github.com/altnovatrail/learner-model"
)

// A prerequisite with its tasks passed, on the example of a module of grade 1 whose first skill a
// learner has answered many times, the first few wrong, without the model mastering it.

// tasksPassed sets whether the summary has a skill's tasks passed.
func (w *world) tasksPassed(skill string, passed bool) {
	for i := range w.in.Summary.Skills {
		if w.in.Summary.Skills[i].Skill == skill {
			w.in.Summary.Skills[i].TasksPassed = passed
			return
		}
	}
	w.in.Summary.Skills = append(w.in.Summary.Skills, SkillIssue{Skill: skill, TasksPassed: passed})
}

// A skill after a prerequisite with a verdict that the model has not mastered opens once the
// summary has the prerequisite's tasks passed, and the prerequisite, not mastered, is still given
// in the queue.
func TestTasksPassedOpens(t *testing.T) {
	module := "example/grade-1"
	band := learnermodel.BandRef{Place: 1, ID: "b"}
	count, posts := sid(module, "count-objects"), sid(module, "posts-and-gaps")
	m := exampleModule(t, module, []learnermodel.Band{{Place: 1, ID: "b"}}, []learnermodel.Skill{
		{ID: count, Assessability: learnermodel.AssessabilityVerdict, Tier: 1},
		{ID: posts, Assessability: learnermodel.AssessabilityVerdict, Prerequisites: []string{count}, Tier: 2},
	}, []learnermodel.Task{
		exampleTask(module, "count-1", band, 1, count), exampleTask(module, "count-2", band, 2, count),
		exampleTask(module, "posts-1", band, 1, posts),
	})
	w := newWorld(t, m)
	w.probabilities([]px{{"*", 0.8}})
	w.skill(learnermodel.SkillReadout{Skill: count, EvidenceCount: 43})
	w.issue(count, exampleTime-100)

	if v := w.view(posts, false); v.open {
		t.Fatalf("%s is open with %s neither mastered nor passed, want it closed", posts, count)
	}
	w.want("count-1", ReasonQueue)

	w.tasksPassed(count, true)
	if v := w.view(posts, false); !v.open || !v.reachable {
		t.Fatalf("%s is open %v, reachable %v with the tasks of %s passed, want both", posts, v.open, v.reachable, count)
	}
	w.want("posts-1", ReasonNewSkill)

	// Passed is not mastered: once the next skill is given, the prerequisite comes again by the queue.
	w.issue(posts, exampleTime-10)
	if v := w.view(count, false); v.masteredForQueue {
		t.Errorf("%s with its tasks passed is mastered for the queue, want it not", count)
	}
	w.want("count-1", ReasonQueue)
}

// Tasks passed count for a prerequisite with a verdict alone: one with a rubric has no first
// verdict to pass by, and is counted by its lesson passed or its "Done".
func TestTasksPassedRubric(t *testing.T) {
	module := "example/grade-1"
	band := learnermodel.BandRef{Place: 1, ID: "b"}
	essay, after := sid(module, "essay"), sid(module, "after-essay")
	m := exampleModule(t, module, []learnermodel.Band{{Place: 1, ID: "b"}}, []learnermodel.Skill{
		{ID: essay, Assessability: learnermodel.AssessabilityRubric, Tier: 1},
		{ID: after, Assessability: learnermodel.AssessabilityVerdict, Prerequisites: []string{essay}, Tier: 2},
	}, []learnermodel.Task{exampleTask(module, "after-1", band, 1, after)})
	m.Lessons = []Lesson{{ID: module + "/lesson/essay", Skills: []string{essay}}}
	w := newWorld(t, m)
	w.tasksPassed(essay, true)
	if v := w.view(after, false); v.open {
		t.Errorf("%s is open by the tasks passed of %s, a skill with a rubric, want it held", after, essay)
	}
}

// Tasks passed on a skill that teaches an anchor skill do not count the anchor: "does not know"
// holds a skill after it as before.
func TestTasksPassedAnchor(t *testing.T) {
	module := "example/grade-1"
	band := learnermodel.BandRef{Place: 1, ID: "b"}
	teacher, after := sid(module, "teacher"), sid(module, "after-anchor")
	m := exampleModule(t, module, []learnermodel.Band{{Place: 1, ID: "b"}}, []learnermodel.Skill{
		{ID: teacher, Assessability: learnermodel.AssessabilityVerdict, Teaches: []string{"core.counting"}, Tier: 1},
		{ID: after, Assessability: learnermodel.AssessabilityVerdict, Prerequisites: []string{"core.counting"}, Tier: 2},
	}, []learnermodel.Task{exampleTask(module, "teacher-1", band, 1, teacher), exampleTask(module, "after-1", band, 1, after)})
	w := newWorld(t, m)
	w.in.Readout.Anchors = []learnermodel.AnchorReadout{{Anchor: "core.counting", Status: learnermodel.AnchorHasNot, Reason: learnermodel.AnchorReasonNotMastered}}
	w.skill(learnermodel.SkillReadout{Skill: teacher, EvidenceCount: 30})
	w.tasksPassed(teacher, true)
	if v := w.view(after, false); v.open {
		t.Errorf("%s is open by the tasks passed of %s, which teaches the anchor, want it held", after, teacher)
	}
}
