package db

import (
	"context"

	"my-ple-backend/model"
)

type UserMissingAttendance struct {
	ID    string
	Email string
	Name  string
}

const missingAttendanceUsers = `SELECT u.id, u.email, u.name
		FROM users u
		WHERE u.is_active
		  AND u.created_at AT TIME ZONE $2 <= CURRENT_TIMESTAMP AT TIME ZONE $2
		  AND NOT EXISTS (
		    SELECT 1 FROM attendance a
		    WHERE a.user_id = u.id AND a.attendance_date = $1::date
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM leave_requests lr
		    WHERE lr.user_id = u.id
		      AND lr.status = 'APPROVED'
		      AND $1::date BETWEEN lr.start_date AND lr.end_date
		  )`

// GetUsersNotClockInToday returns active users (non-deleted, is_active=true) who haven't clocked in today
// Excludes users on approved leave for today. Only returns on weekdays (Mon-Fri).
func (db *Database) GetUsersNotClockInToday(ctx context.Context) ([]UserMissingAttendance, error) {
	now := db.attendanceNow()
	today := now.Format("2006-01-02")

	// Only trigger on weekdays (1=Mon, 5=Fri)
	weekday := int(now.Weekday())
	if weekday == 0 || weekday == 6 {
		return []UserMissingAttendance{}, nil // Skip Sunday & Saturday
	}

	rows, err := db.Conn.QueryContext(ctx, missingAttendanceUsers+`
        ORDER BY u.name, u.id
	`, today, model.ReportingTimezone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []UserMissingAttendance
	for rows.Next() {
		var user UserMissingAttendance
		if err := rows.Scan(&user.ID, &user.Email, &user.Name); err != nil {
			return nil, err
		}
		result = append(result, user)
	}
	return result, rows.Err()
}

func (db *Database) ClaimAttendanceEmail(ctx context.Context, date string) (UserMissingAttendance, error) {
	var user UserMissingAttendance
	err := db.Conn.QueryRowContext(ctx, `WITH candidate AS (
        `+missingAttendanceUsers+`
        AND NOT EXISTS (SELECT 1 FROM attendance_reminders_log WHERE reminder_date=$1::date)
        AND NOT EXISTS (SELECT 1 FROM attendance_reminder_emails d
            WHERE d.reminder_date=$1::date AND d.user_id=u.id
            AND (d.status <> 'failed' OR d.retry_at > now()))
        ORDER BY u.id LIMIT 1 FOR UPDATE OF u SKIP LOCKED
    ), claimed AS (
        INSERT INTO attendance_reminder_emails(reminder_date,user_id,status)
        SELECT $1::date,id,'sending' FROM candidate
        ON CONFLICT (reminder_date,user_id) DO UPDATE SET status='sending',retry_at=NULL
        WHERE attendance_reminder_emails.status='failed' AND attendance_reminder_emails.retry_at<=now()
        RETURNING user_id
    ) SELECT id,email,name FROM candidate JOIN claimed ON claimed.user_id=candidate.id`,
		date, model.ReportingTimezone).Scan(&user.ID, &user.Email, &user.Name)
	return user, err
}

func (db *Database) FinishAttendanceEmail(ctx context.Context, date, userID, status string) error {
	_, err := db.Conn.ExecContext(ctx, `UPDATE attendance_reminder_emails SET status=$3,
        retry_at=CASE WHEN $3='failed' THEN now()+interval '1 minute' END
        WHERE reminder_date=$1::date AND user_id=$2 AND status='sending'`, date, userID, status)
	return err
}
