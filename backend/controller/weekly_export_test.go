package controller

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"my-ple-backend/model"
)

func docxDocumentXML(t *testing.T, data []byte) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open docx zip: %v", err)
	}
	for _, f := range reader.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open document.xml: %v", err)
			}
			defer rc.Close()
			body, err := io.ReadAll(rc)
			if err != nil {
				t.Fatalf("read document.xml: %v", err)
			}
			return string(body)
		}
	}
	t.Fatal("word/document.xml not found in docx")
	return ""
}

func TestWeeklyExportMirrorsEditedReport(t *testing.T) {
	loc, _ := time.LoadLocation(model.ReportingTimezone)
	start := time.Date(2026, 12, 18, 0, 0, 0, 0, loc)
	end, label := model.ReportingPeriodDates(start, start.AddDate(0, 0, 7))
	period := model.ReportingPeriod{Start: start, End: end, Label: label, Status: "active"}

	typo := "Koordinasi proyekk dengan klien"
	fixed := "Koordinasi proyek dengan klien"
	report := model.WeeklyReport{
		ID:              "r-1",
		PrimaryDivision: "PMO",
		WorkDivision:    "Tanpa Kategori",
		Role:            "PMO",
		Work:            "Monitoring Mingguan",
		Number:          1,
		Description:     typo,
		CompletedAt:     start.Add(10 * time.Hour),
	}

	// Before edit: website groups, PDF, and DOCX contain original text.
	groupsBefore := exportGroups([]model.WeeklyReport{report})
	if got := groupsBefore[0].Categories[0].Jobs[0].Progress[0].Content; got != typo {
		t.Fatalf("website before edit = %q, want %q", got, typo)
	}
	docxBefore, err := weeklyDOCX("PMO", period, []model.WeeklyReport{report})
	if err != nil {
		t.Fatalf("weeklyDOCX before edit: %v", err)
	}
	if xml := docxDocumentXML(t, docxBefore); !strings.Contains(xml, typo) {
		t.Fatalf("docx before edit missing %q", typo)
	}
	pdfBefore, err := weeklyPDFDocument("PMO", period, []model.WeeklyReport{report}, false)
	if err != nil {
		t.Fatalf("weeklyPDF before edit: %v", err)
	}
	if !validPDF(pdfBefore) {
		t.Fatal("pdf before edit invalid")
	}

	// After edit: website groups, PDF, and DOCX mirror the updated description.
	report.Description = fixed
	groupsAfter := exportGroups([]model.WeeklyReport{report})
	if got := groupsAfter[0].Categories[0].Jobs[0].Progress[0].Content; got != fixed {
		t.Fatalf("website after edit = %q, want %q", got, fixed)
	}
	docxAfter, err := weeklyDOCX("PMO", period, []model.WeeklyReport{report})
	if err != nil {
		t.Fatalf("weeklyDOCX after edit: %v", err)
	}
	xmlAfter := docxDocumentXML(t, docxAfter)
	if !strings.Contains(xmlAfter, fixed) || strings.Contains(xmlAfter, typo) {
		t.Fatalf("docx after edit did not mirror update: containsFixed=%v containsTypo=%v", strings.Contains(xmlAfter, fixed), strings.Contains(xmlAfter, typo))
	}
	pdfAfter, err := weeklyPDFDocument("PMO", period, []model.WeeklyReport{report}, false)
	if err != nil {
		t.Fatalf("weeklyPDF after edit: %v", err)
	}
	if !validPDF(pdfAfter) || bytes.Equal(pdfBefore, pdfAfter) {
		t.Fatal("pdf after edit must be valid and updated")
	}
}
