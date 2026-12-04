package main

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestScoringMatchesWorkbookExamples(t *testing.T) {
	indicators := map[string]any{"learningEligible": 75.0, "roleRange": 100.0, "professionCount": 100.0, "assessment": 75.0, "performance": 100.0, "certificationEligible": 0.0, "attendance": 100.0, "disciplinary": 100.0}
	got := score(indicators)
	if math.Abs(got["K"].(float64)-91.66666666666667) > 1e-10 || math.Abs(got["S"].(float64)-58.333333333333336) > 1e-10 || got["A"] != 100.0 || math.Abs(got["final"].(float64)-80.0) > 1e-10 || got["classification"] != "II" {
		t.Fatalf("workbook example mismatch: %#v", got)
	}
}

func TestClassificationBoundaries(t *testing.T) {
	base := map[string]any{"learningEligible": 100.0, "roleRange": 100.0, "professionCount": 100.0, "assessment": 100.0, "performance": 100.0, "certificationEligible": 100.0, "attendance": 100.0, "disciplinary": 100.0}
	got := score(base)
	if got["classification"] != "I" {
		t.Fatalf("100 should be category I: %#v", got)
	}
	for k := range base {
		base[k] = 65.0
	}
	got = score(base)
	if got["classification"] != "II" {
		t.Fatalf("65 should be category II: %#v", got)
	}
	for k := range base {
		base[k] = 64.0
	}
	got = score(base)
	if got["classification"] != "III" {
		t.Fatalf("64 should be category III: %#v", got)
	}
}

func TestClassificationUsesUnroundedScore(t *testing.T) {
	values := map[string]any{"learningEligible": 84.999, "roleRange": 84.999, "professionCount": 84.999, "assessment": 84.999, "performance": 84.999, "certificationEligible": 84.999, "attendance": 84.999, "disciplinary": 84.999}
	if got := score(values); got["classification"] != "II" || math.Abs(num(got["final"])-84.999) > 1e-10 {
		t.Fatalf("threshold must apply to unrounded score: %#v", got)
	}
	for key := range values {
		values[key] = 64.999
	}
	if got := score(values); got["classification"] != "III" {
		t.Fatalf("64.999 must be category III: %#v", got)
	}
}

func TestDescriptiveStatisticsKeepsMissingSeparate(t *testing.T) {
	got := descriptiveStatistics([]float64{2, 4}, 3)
	if got["n"] != 2 || got["missing"] != 1 || got["denominator"] != 3 || got["mean"] != 3.0 || got["median"] != 3.0 || got["min"] != 2.0 || got["max"] != 4.0 || got["sdPopulation"] != 1.0 {
		t.Fatalf("unexpected descriptive statistics: %#v", got)
	}
	empty := descriptiveStatistics(nil, 3)
	if empty["mean"] != nil || empty["median"] != nil || empty["missing"] != 3 {
		t.Fatalf("empty values must stay unavailable: %#v", empty)
	}
}

func TestScoringIncompleteDoesNotTreatMissingAsZero(t *testing.T) {
	got := score(map[string]any{"learningEligible": 50.0})
	if got["complete"] != false {
		t.Fatalf("expected incomplete score: %#v", got)
	}
	missing, ok := got["missing"].([]string)
	if !ok || len(missing) != 7 {
		t.Fatalf("expected missing indicator list: %#v", got)
	}
}

func TestScoringRejectsOutOfRangeInputs(t *testing.T) {
	values := map[string]any{"learningEligible": 100, "roleRange": 100, "professionCount": 100, "assessment": 100, "performance": 151, "certificationEligible": 100, "attendance": 100, "disciplinary": 100}
	got := scoreWithCriteria(values, map[string]float64{"K": .4, "S": .4, "A": .2}, map[string]float64{"I": 85, "II": 65})
	if got["complete"] != false || got["invalid"] == nil {
		t.Fatalf("out-of-range input must not be scored: %#v", got)
	}
}

func TestNIPIsNotNumeric(t *testing.T) {
	var employee Employee
	employee.NIP = "7194982JA"
	if employee.NIP != "7194982JA" {
		t.Fatal("NIP must remain an exact string")
	}
}

func TestScoringParityForWorkbookRecords(t *testing.T) {
	data, err := os.ReadFile("../source-data.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Employees []employeeSeed `json:"employees"`
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Employees) != 61 {
		t.Fatalf("expected 61 source records, got %d", len(snapshot.Employees))
	}
	incomplete := 0
	for _, employee := range snapshot.Employees {
		got := score(employee.Indicators)
		if got["complete"] != true {
			incomplete++
			continue
		}
		for _, key := range []string{"K", "S", "A", "final"} {
			if math.Abs(num(got[key])-num(employee.Scoring[key])) > 1e-8 {
				t.Errorf("%s %s mismatch: calculated %v workbook %v", employee.Name, key, got[key], employee.Scoring[key])
			}
		}
		if got["classification"] != employee.Scoring["classification"] {
			t.Errorf("%s classification mismatch: %v vs %v", employee.Name, got["classification"], employee.Scoring["classification"])
		}
	}
	if incomplete != 0 {
		t.Fatalf("Excel AVERAGE ignores blank cells; found %d incomplete rows", incomplete)
	}
}

func TestAverageMatchesExcelBlankCells(t *testing.T) {
	indicators := map[string]any{
		"learningEligible": 50.0, "roleRange": 100.0, "professionCount": 50.0,
		"assessment": 50.0, "performance": 112.5, "certificationEligible": nil,
		"attendance": 100.0, "disciplinary": 100.0,
	}
	got := score(indicators)
	if got["complete"] != true || math.Abs(got["K"].(float64)-200.0/3) > 1e-10 || got["S"] != 81.25 || got["A"] != 100.0 || math.Abs(got["final"].(float64)-79.16666666666667) > 1e-10 || got["classification"] != "II" {
		t.Fatalf("blank indicator must be ignored like Excel AVERAGE: %#v", got)
	}
}

func TestStructuredEmployeeFieldsDeriveScoresAndCounts(t *testing.T) {
	attended := true
	employee := Employee{}
	applyEmployeeInput(&employee, employeeInput{
		AssessmentAttended: &attended,
		AssessmentDate:     "2023-05-11",
		PerformanceRatings: []string{"C", "B"},
		CertificationItems: []string{" Sertifikasi A ", "2. Sertifikasi B", "-"},
		Indicators:         map[string]any{"performance": 100.0},
	})
	if employee.AssessmentHistory != "Pernah Ikut, 11 Mei 2023" || employee.AssessmentDate != "2023-05-11" {
		t.Fatalf("assessment details were not normalized: %#v", employee)
	}
	var indicators map[string]any
	if err := json.Unmarshal([]byte(employee.Indicators), &indicators); err != nil {
		t.Fatal(err)
	}
	if indicators["performance"] != 112.5 {
		t.Fatalf("performance score was not derived from semester ratings: %#v", indicators)
	}
	if num(employee.CertCount) != 2 || len(parseCertificationItems(employee.Certifications)) != 2 {
		t.Fatalf("certification count was not derived from the list: %#v", employee)
	}
	public := publicEmployee(employee)
	if public["assessmentAttended"] != true || public["assessmentDate"] != "2023-05-11" || len(public["certificationItems"].([]string)) != 2 {
		t.Fatalf("structured employee details missing from API response: %#v", public)
	}
}

func TestStructuredEmployeeInputRequiresAssessmentDateAndValidRatings(t *testing.T) {
	attended := true
	if err := validateStructuredEmployeeInput(employeeInput{AssessmentAttended: &attended}); err == nil {
		t.Fatal("attended assessment without date should be rejected")
	}
	if err := validateStructuredEmployeeInput(employeeInput{AssessmentHistory: "Belum Pernah Ikut", PerformanceRatings: []string{"A", "E"}}); err == nil {
		t.Fatal("unsupported performance rating should be rejected")
	}
	if err := validateStructuredEmployeeInput(employeeInput{AssessmentHistory: "Belum Pernah Ikut", PerformanceRatings: []string{"A", "D"}}); err != nil {
		t.Fatalf("valid performance ratings rejected: %v", err)
	}
}

func TestPerformanceGradeAUses150AndGradeDUses85(t *testing.T) {
	got, ok := performanceScore([]string{"A", "D"})
	if !ok || got != 117.5 {
		t.Fatalf("expected average of A=150 and D=85 to be 117.5, got %v", got)
	}
}

func TestPerformanceRatingsMatchStoredIndicatorValues(t *testing.T) {
	data, err := os.ReadFile("../source-data.json")
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Employees []employeeSeed `json:"employees"`
	}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	for _, employee := range snapshot.Employees {
		got, ok := performanceScore(parsePerformanceRatings(employee.PerformanceSource))
		want := num(employee.Indicators["performance"])
		if !ok || math.Abs(got-want) > 1e-8 {
			t.Errorf("performance ratings do not match stored score for source row %d: got %v, want %v", employee.Source.Row, got, want)
		}
	}
}

func TestAssessmentDateRejectsInvalidCalendarDay(t *testing.T) {
	attended, date := assessmentHistoryFields("Pernah Ikut, 31 Feb 2024")
	if !attended || date != "" {
		t.Fatalf("invalid assessment date accepted: attended=%v date=%q", attended, date)
	}
}
