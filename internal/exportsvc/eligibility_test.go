package exportsvc

import (
	"strings"
	"testing"
)

// allMet is the ordinary case: an Indian agency, an unconnected client abroad,
// work done remotely, on its own account.
func allMet() Conditions {
	return Conditions{
		SupplierInIndia:           AnswerYes,
		RecipientOutsideIndia:     AnswerYes,
		PlaceOfSupplyOutsideIndia: AnswerYes,
		NotDistinctPerson:         AnswerYes,
		Intermediary:              AnswerNo,
		PerformanceInIndia:        AnswerNo,
	}
}

// A day under the rules as they stand, and the last day of the old
// intermediary rule.
var (
	currentDay      = NewDate(2026, 12, 22)
	lastOldRuleDay  = NewDate(2026, 3, 29)
	firstNewRuleDay = NewDate(2026, 3, 30)
)

func TestAssessPassesWhenEveryConditionIsMet(t *testing.T) {
	got := Assess(allMet(), currentDay)
	if !got.Export() {
		t.Fatalf("verdict = %q, want export: %s", got.Verdict, got.Headline)
	}
	if len(got.Failed) != 0 || len(got.Unanswered) != 0 {
		t.Errorf("failed %v, unanswered %v", got.Failed, got.Unanswered)
	}
	if len(got.Conditions) != 6 {
		t.Errorf("the test has %d questions, want 6", len(got.Conditions))
	}
	// The money condition is not decided here and the verdict has to say so.
	joined := strings.Join(got.Notes, " ") + got.Headline
	if !strings.Contains(joined, "convertible foreign exchange") {
		t.Error("the verdict should say that condition (iv) is answered by the remittance register")
	}
}

func TestAnIntermediaryWasNotAnExporterUntil29March2026(t *testing.T) {
	c := allMet()
	c.Intermediary = AnswerYes
	got := Assess(c, lastOldRuleDay)
	if got.Verdict != "not-export" {
		t.Fatalf("verdict = %q, want not-export", got.Verdict)
	}
	if len(got.Failed) != 1 || got.Failed[0] != "intermediary" {
		t.Fatalf("failed = %v, want just the intermediary question", got.Failed)
	}
	for _, row := range got.Conditions {
		if row.Key == "intermediary" {
			if row.State != "failed" || row.Wanted != AnswerNo {
				t.Errorf("the intermediary row = %+v", row)
			}
			if !strings.Contains(row.Cite, "13(8)(b)") {
				t.Errorf("the intermediary row should cite section 13(8)(b), got %q", row.Cite)
			}
		}
	}
}

func TestAnIntermediaryCanBeAnExporterFrom30March2026(t *testing.T) {
	c := allMet()
	c.Intermediary = AnswerYes
	got := Assess(c, firstNewRuleDay)
	if !got.Export() {
		t.Fatalf("verdict = %q: %s", got.Verdict, got.Headline)
	}
	if !strings.Contains(strings.Join(got.Notes, " "), "before 30 March 2026, the old rule still holds") {
		t.Errorf("the notes must say what the date decides: %v", got.Notes)
	}
	// Left blank, the question no longer holds the verdict up.
	c.Intermediary = AnswerUnknown
	if got = Assess(c, firstNewRuleDay); !got.Export() {
		t.Errorf("blank after the change: %q", got.Verdict)
	}
	if got = Assess(c, lastOldRuleDay); got.Verdict != "unanswered" {
		t.Errorf("blank before the change: %q", got.Verdict)
	}
	// The other conditions still decide, and an old "no" is pointed at.
	c.Intermediary, c.PlaceOfSupplyOutsideIndia = AnswerYes, AnswerNo
	got = Assess(c, firstNewRuleDay)
	if got.Verdict != "not-export" || !strings.Contains(strings.Join(got.Notes, " "), "look at the answer again") {
		t.Errorf("verdict %q, notes %v", got.Verdict, got.Notes)
	}
}

func TestAnUnansweredQuestionIsNotAPass(t *testing.T) {
	c := allMet()
	c.RecipientOutsideIndia = AnswerUnknown
	got := Assess(c, currentDay)
	if got.Verdict != "unanswered" {
		t.Fatalf("verdict = %q, want unanswered", got.Verdict)
	}
	if len(got.Unanswered) != 1 || got.Unanswered[0] != "recipientOutsideIndia" {
		t.Fatalf("unanswered = %v", got.Unanswered)
	}
	if got.Export() {
		t.Error("an unanswered test is not a passed test")
	}
}

func TestAFailureBeatsAnUnansweredQuestion(t *testing.T) {
	c := Conditions{PerformanceInIndia: AnswerYes}
	got := Assess(c, currentDay)
	if got.Verdict != "not-export" {
		t.Fatalf("verdict = %q: a condition answered no settles it", got.Verdict)
	}
}

func TestDefaultConditionsLeaveTheClientQuestionsOpen(t *testing.T) {
	d := DefaultConditions()
	if d.RecipientOutsideIndia != AnswerUnknown || d.PlaceOfSupplyOutsideIndia != AnswerUnknown {
		t.Error("the two questions that turn on the client must start unanswered")
	}
	if Assess(d, currentDay).Verdict != "unanswered" {
		t.Error("a new invoice should not start out as a passed test")
	}
}

func TestParseAnswerAndValidate(t *testing.T) {
	for _, raw := range []string{"yes", "Y", "TRUE", "1"} {
		if a, err := ParseAnswer(raw); err != nil || a != AnswerYes {
			t.Errorf("ParseAnswer(%q) = %q, %v", raw, a, err)
		}
	}
	for _, raw := range []string{"no", "N", "false", "0"} {
		if a, err := ParseAnswer(raw); err != nil || a != AnswerNo {
			t.Errorf("ParseAnswer(%q) = %q, %v", raw, a, err)
		}
	}
	if a, err := ParseAnswer(""); err != nil || a != AnswerUnknown {
		t.Errorf("an empty answer is unknown, got %q, %v", a, err)
	}
	if _, err := ParseAnswer("maybe"); err == nil {
		t.Error("\"maybe\" was accepted")
	}
	if err := (Conditions{Intermediary: "perhaps"}).Validate(); err == nil {
		t.Error("an answer the package does not know was accepted")
	}
	if err := allMet().Validate(); err != nil {
		t.Errorf("the ordinary case failed validation: %v", err)
	}
}
