package exportsvc

import (
	"fmt"
	"strings"
)

// The question this file answers is the one an agency gets wrong before it
// gets anything else wrong: is what we invoiced actually an export of service?
//
// Zero-rating is not a reward for having a foreign client. "Export of
// services" is defined in section 2(6) of the Integrated Goods and Services
// Tax Act, 2017 and it has FIVE conditions, every one of which must hold. Miss
// one and the supply is an ordinary taxable supply that should have carried
// GST — and the discovery usually arrives long after the client has paid a
// price that did not include it.
//
// This file states the five conditions, records the owner's answer to each
// with the condition it belongs to, and refuses to call a supply an export
// while any answer is no or missing. It decides nothing by itself: a tool
// cannot know where a recipient is located or what a contract says.

// Answer is the owner's answer to one condition.
type Answer string

const (
	// AnswerUnknown is the state an invoice starts in. It is deliberately not
	// "yes": a condition nobody has looked at is not a condition that is met.
	AnswerUnknown Answer = ""
	AnswerYes     Answer = "yes"
	AnswerNo      Answer = "no"
)

// ParseAnswer reads an answer from the interface or a CSV.
func ParseAnswer(raw string) (Answer, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "unknown", "?", "not checked":
		return AnswerUnknown, nil
	case "yes", "y", "true", "1":
		return AnswerYes, nil
	case "no", "n", "false", "0":
		return AnswerNo, nil
	}
	return AnswerUnknown, fmt.Errorf("%q is not yes, no or unknown", raw)
}

// Conditions holds one answer per condition of section 2(6), plus the two
// questions that decide the third condition for a service supplied to a person
// abroad. They sit on the invoice rather than on the business, because an
// agency can have one client who is plainly abroad and another who turns out
// to be the Indian branch of the same group.
type Conditions struct {
	// SupplierInIndia — section 2(6)(i): the supplier of service is located in
	// India. True for any Indian registered person invoicing from India.
	SupplierInIndia Answer `json:"supplierInIndia"`
	// RecipientOutsideIndia — section 2(6)(ii): the recipient of service is
	// located outside India.
	RecipientOutsideIndia Answer `json:"recipientOutsideIndia"`
	// PlaceOfSupplyOutsideIndia — section 2(6)(iii): the place of supply of
	// service is outside India, determined under section 13.
	PlaceOfSupplyOutsideIndia Answer `json:"placeOfSupplyOutsideIndia"`
	// NotDistinctPerson — section 2(6)(v): the supplier and the recipient are
	// not merely establishments of a distinct person in accordance with
	// Explanation 1 to section 8. Answer yes when they are unconnected
	// parties.
	NotDistinctPerson Answer `json:"notDistinctPerson"`
	// Intermediary — section 2(13) read with section 13(8)(b): for a supply
	// before 30 March 2026 the place of supply of an intermediary service is
	// the location of the supplier, which is in India, so the third condition
	// fails. The clause was omitted from that date and the answer no longer
	// decides anything for a later supply: see IntermediaryRuleEnded.
	// Answer yes only if you are arranging or facilitating a supply between
	// two other persons rather than supplying on your own account.
	Intermediary Answer `json:"intermediary"`
	// PerformanceInIndia — section 13(3): for services requiring goods to be
	// made available to the supplier, or services to an individual requiring
	// their physical presence, the place of supply is where the service is
	// actually performed. Answer yes if your service was performed on goods or
	// on a person in India.
	PerformanceInIndia Answer `json:"performanceInIndia"`
}

// Condition is one line of the test as reported back: what was asked, the
// provision it comes from, what the owner answered and whether that answer
// stops the supply being an export.
type Condition struct {
	Key      string `json:"key"`
	Question string `json:"question"`
	Cite     string `json:"cite"`
	Answer   Answer `json:"answer"`
	// Wanted is the answer that keeps the supply an export. Two of these
	// questions are the other way round: an intermediary service and a service
	// performed in India both want "no". Empty when either answer will do.
	Wanted Answer `json:"wanted"`
	State  string `json:"state"` // met | failed | unanswered | either
	Note   string `json:"note"`
}

// Eligibility is the verdict on one invoice.
type Eligibility struct {
	Verdict    string      `json:"verdict"` // export | not-export | unanswered
	Headline   string      `json:"headline"`
	Conditions []Condition `json:"conditions"`
	// Failed and Unanswered name the keys, so the interface can point at the
	// rows rather than make the reader find them.
	Failed     []string `json:"failed"`
	Unanswered []string `json:"unanswered"`
	Notes      []string `json:"notes"`
}

// Export reports whether every condition is met.
func (e Eligibility) Export() bool { return e.Verdict == "export" }

// intermediaryNotes is what to say beside the supply of an intermediary from
// 30 March 2026, wherever it is judged: the tool only has the invoice date to
// go by, and an old answer on the place of supply may rest on the old rule.
func intermediaryNotes(c Conditions, on Date) []string {
	if c.Intermediary != AnswerYes || on.Before(IntermediaryRuleEnded) {
		return nil
	}
	out := []string{"You answered that you are an intermediary. From 30 March 2026 that no longer stops a supply being an export (section 13(8)(b) was omitted by the Finance Act, 2026), so this one is judged on the other conditions. The tool goes by the date given. If the service was supplied before 30 March 2026, the old rule still holds: the place of supply was India and tax was payable. Take advice on a supply that ran across that date."}
	if c.PlaceOfSupplyOutsideIndia == AnswerNo {
		out = append(out, "You also answered that the place of supply is not outside India. If the only reason was that you are an intermediary, that reason ended on 30 March 2026: look at the answer again.")
	}
	return out
}

// Assess runs the section 2(6) test over one set of answers for a supply on a
// date; for an invoice that is the invoice date. The payment
// condition — section 2(6)(iv) — is not in here: it is answered by the money,
// and the money is in the remittance register, so Realisation answers it and
// Radar brings the two together.
func Assess(c Conditions, on Date) Eligibility {
	intermediary := Condition{
		Key:      "intermediary",
		Question: "Are you an intermediary — arranging or facilitating a supply between two other persons?",
		Cite:     "IGST Act, 2017, section 2(13) with section 13(8)(b), for a supply before 30 March 2026",
		Answer:   c.Intermediary,
		Wanted:   AnswerNo,
		Note:     "This is the trap for a supply before 30 March 2026. The place of supply of an intermediary service was the location of the supplier, which is in India, so the third condition fails however foreign the client is. A person who supplies the main service on their own account is not an intermediary; a person who finds customers for a foreign principal, or arranges a supply between the principal and someone else, may well be. This has been litigated and the dividing line turns on the contract. From 30 March 2026 the rule is gone.",
	}
	if !on.Before(IntermediaryRuleEnded) {
		intermediary.Cite = "IGST Act, 2017, section 2(13) with section 13(2); section 13(8)(b) omitted from 30 March 2026 by the Finance Act, 2026, section 157"
		intermediary.Wanted = AnswerUnknown
		intermediary.Note = "Either answer will do for a supply from 30 March 2026. Until then the place of supply of an intermediary service was India, whoever the client was. That rule was removed, and the general rule now applies: the place of supply is the location of the recipient. The answer is kept as a record, and it still decides a supply made before that date."
	}
	rows := []Condition{
		{
			Key:      "supplierInIndia",
			Question: "Is the supplier of the service located in India?",
			Cite:     "IGST Act, 2017, section 2(6)(i)",
			Answer:   c.SupplierInIndia,
			Wanted:   AnswerYes,
			Note:     "Yes for an Indian registered person invoicing from its own place of business.",
		},
		{
			Key:      "recipientOutsideIndia",
			Question: "Is the recipient of the service located outside India?",
			Cite:     "IGST Act, 2017, section 2(6)(ii)",
			Answer:   c.RecipientOutsideIndia,
			Wanted:   AnswerYes,
			Note:     "The recipient is the person liable to pay for the service under the contract — not whoever the work is about. A foreign parent paying for work done for its Indian subsidiary needs a hard look.",
		},
		{
			Key:      "placeOfSupplyOutsideIndia",
			Question: "Is the place of supply outside India under section 13?",
			Cite:     "IGST Act, 2017, section 2(6)(iii) with section 13",
			Answer:   c.PlaceOfSupplyOutsideIndia,
			Wanted:   AnswerYes,
			Note:     "Section 13(2) is the general rule: the place of supply is the location of the recipient. The sub-sections after it are exceptions. The ones that catch service businesses most often are asked separately below.",
		},
		{
			Key:      "notDistinctPerson",
			Question: "Are you and the client separate persons, rather than two establishments of one?",
			Cite:     "IGST Act, 2017, section 2(6)(v) with Explanation 1 to section 8",
			Answer:   c.NotDistinctPerson,
			Wanted:   AnswerYes,
			Note:     "An Indian branch invoicing its own foreign head office, or a foreign company's project office in India invoicing the company, is caught by this condition. Two separately incorporated companies are not establishments of one person merely because they share a shareholder.",
		},
		intermediary,
		{
			Key:      "performanceInIndia",
			Question: "Was the service performed on goods made available to you, or on a person physically present, in India?",
			Cite:     "IGST Act, 2017, section 13(3)",
			Answer:   c.PerformanceInIndia,
			Wanted:   AnswerNo,
			Note:     "Testing, repair, job work on a client's goods, training delivered in person, a medical or cosmetic service: where the service needs the goods or the person in front of you, the place of supply is where you performed it. Work done remotely on information a client sent you is not caught by this.",
		},
	}

	out := Eligibility{Conditions: make([]Condition, 0, len(rows))}
	for _, row := range rows {
		switch {
		case row.Wanted == AnswerUnknown:
			row.State = "either"
		case row.Answer == AnswerUnknown:
			row.State = "unanswered"
			out.Unanswered = append(out.Unanswered, row.Key)
		case row.Answer == row.Wanted:
			row.State = "met"
		default:
			row.State = "failed"
			out.Failed = append(out.Failed, row.Key)
		}
		out.Conditions = append(out.Conditions, row)
	}

	switch {
	case len(out.Failed) > 0:
		out.Verdict = "not-export"
		out.Headline = "On these answers this is not an export of service under section 2(6). Zero-rating does not apply to it and it should carry GST as an ordinary taxable supply."
		out.Notes = append(out.Notes, "Get this checked before you file. If the supply is taxable, the tax is yours to pay whether or not you charged it to the client, and it is the kind of finding that arrives with interest attached.")
	case len(out.Unanswered) > 0:
		out.Verdict = "unanswered"
		out.Headline = fmt.Sprintf("%d of the %d questions have not been answered, so this tool will not call it an export.", len(out.Unanswered), len(rows))
	default:
		out.Verdict = "export"
		out.Headline = "On these answers the four conditions of section 2(6) that do not depend on the money are met. The fifth — payment in convertible foreign exchange — is answered by the remittance register."
	}

	out.Notes = append(out.Notes, intermediaryNotes(c, on)...)
	out.Notes = append(out.Notes,
		"These are your answers, not findings. The tool cannot know where a recipient is located, what a contract says or whether you act on your own account; it records what you decided and keeps it next to the invoice.",
		"Condition (iv) of section 2(6) — payment received in convertible foreign exchange, or in Indian rupees wherever permitted by the Reserve Bank of India — is tracked per invoice in the remittance register rather than answered here.")
	return out
}

// Defaults are the answers a new invoice starts with for a business that
// supplies its own services to unconnected clients abroad and works remotely.
// Four of the six are the ordinary case for such a business; the two that turn
// on the client stay unanswered on purpose.
func DefaultConditions() Conditions {
	return Conditions{
		SupplierInIndia:           AnswerYes,
		RecipientOutsideIndia:     AnswerUnknown,
		PlaceOfSupplyOutsideIndia: AnswerUnknown,
		NotDistinctPerson:         AnswerYes,
		Intermediary:              AnswerNo,
		PerformanceInIndia:        AnswerNo,
	}
}

// Validate checks that each answer is one this package knows.
func (c Conditions) Validate() error {
	for name, a := range map[string]Answer{
		"supplier in India":                c.SupplierInIndia,
		"recipient outside India":          c.RecipientOutsideIndia,
		"place of supply outside India":    c.PlaceOfSupplyOutsideIndia,
		"not establishments of one person": c.NotDistinctPerson,
		"intermediary":                     c.Intermediary,
		"performed in India":               c.PerformanceInIndia,
	} {
		switch a {
		case AnswerUnknown, AnswerYes, AnswerNo:
		default:
			return fmt.Errorf("the answer to %q is %q, which is not yes, no or unknown", name, a)
		}
	}
	return nil
}
