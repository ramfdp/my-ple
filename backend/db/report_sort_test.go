package db

import (
	"testing"

	"my-ple-backend/model"
)

func TestSortReportsOrdersCustomQACategoriesAfterQA2(t *testing.T) {
	reports := []model.WeeklyReport{
		{ID: "1", PrimaryDivision: "Project Engineer", Role: "Quality Assurance", WorkDivision: "Tanpa Kategori", Work: "Internal", Number: 1},
		{ID: "2", PrimaryDivision: "Project Engineer", Role: "Quality Assurance", WorkDivision: "QA 10", Work: "Internal", Number: 1},
		{ID: "3", PrimaryDivision: "Project Engineer", Role: "Quality Assurance", WorkDivision: "QA 3", Work: "Internal", Number: 1},
		{ID: "4", PrimaryDivision: "Project Engineer", Role: "Quality Assurance", WorkDivision: "QA 2", Work: "Internal", Number: 1},
		{ID: "5", PrimaryDivision: "Project Engineer", Role: "Quality Assurance", WorkDivision: "QA 1", Work: "Internal", Number: 1},
	}

	SortReports(reports)

	want := []string{"QA 1", "QA 2", "QA 3", "QA 10", "Tanpa Kategori"}
	for i, w := range want {
		if reports[i].WorkDivision != w {
			t.Fatalf("index %d: got %q, want %q", i, reports[i].WorkDivision, w)
		}
	}
}
