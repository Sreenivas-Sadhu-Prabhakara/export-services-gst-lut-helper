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

func TestAssessPassesWhenEveryConditionIsMet(t *testing.T) {
	got := Assess(allMet())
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

func TestAnIntermediaryIsNotAnExporterHoweverForeignTheClient(t *testing.T) {
	c := allMet()
	c.Intermediary = AnswerYes
	got := Assess(c)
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

func TestAnUnansweredQuestionIsNotAPass(t *testing.T) {
	c := allMet()
	c.RecipientOutsideIndia = AnswerUnknown
	got := Assess(c)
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
	c := Conditions{Intermediary: AnswerYes}
	got := Assess(c)
	if got.Verdict != "not-export" {
		t.Fatalf("verdict = %q: a condition answered no settles it", got.Verdict)
	}
}

func TestDefaultConditionsLeaveTheClientQuestionsOpen(t *testing.T) {
	d := DefaultConditions()
	if d.RecipientOutsideIndia != AnswerUnknown || d.PlaceOfSupplyOutsideIndia != AnswerUnknown {
		t.Error("the two questions that turn on the client must start unanswered")
	}
	if Assess(d).Verdict != "unanswered" {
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
