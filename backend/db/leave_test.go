package db

import (
	"strings"
	"testing"

	"my-ple-backend/model"
)

func TestValidateLeave(t *testing.T) {
	valid := func() model.LeaveInput {
		return model.LeaveInput{
			RequestID:   "11111111-2222-3333-4444-555555555555",
			RequestType: "CUTI",
			StartDate:   "2026-05-01",
			EndDate:     "2026-05-03",
			Reason:      "Keperluan keluarga",
		}
	}
	in := valid()
	if err := ValidateLeave(&in); err != nil {
		t.Fatalf("valid leave rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*model.LeaveInput)
	}{
		{"invalid uuid", func(l *model.LeaveInput) { l.RequestID = "not-a-uuid" }},
		{"invalid type", func(l *model.LeaveInput) { l.RequestType = "SAKIT" }},
		{"end before start", func(l *model.LeaveInput) { l.EndDate = "2026-04-30" }},
		{"invalid calendar date", func(l *model.LeaveInput) { l.StartDate = "2025-02-29" }},
		{"empty reason", func(l *model.LeaveInput) { l.Reason = "   " }},
		{"too long reason", func(l *model.LeaveInput) { l.Reason = strings.Repeat("a", 4001) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := valid()
			tc.mutate(&bad)
			if err := ValidateLeave(&bad); err != ErrLeaveInvalid {
				t.Fatalf("got %v, want ErrLeaveInvalid", err)
			}
		})
	}
}
