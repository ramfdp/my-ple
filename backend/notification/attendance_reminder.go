package notification

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"my-ple-backend/db"
	"my-ple-backend/email"
	"my-ple-backend/model"
	"time"
)

// AttendanceReminderService sends email reminders to users who haven't clocked in by 08:15 WIB
type AttendanceReminderService struct {
	DB        *db.Database
	SendEmail func(context.Context, string, string, string, string) error
}

// NewAttendanceReminderService creates a new attendance reminder service
func NewAttendanceReminderService(database *db.Database) *AttendanceReminderService {
	return &AttendanceReminderService{
		DB:        database,
		SendEmail: email.SendAttendanceReminder,
	}
}

// Start begins the background reminder service. It checks at 08:16 WIB every weekday if users haven't clocked in
func (s *AttendanceReminderService) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		s.checkAndSendReminders(ctx)

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.checkAndSendReminders(ctx)
			}
		}
	}()
}

func (s *AttendanceReminderService) now() time.Time {
	now := time.Now()
	if s.DB.Now != nil {
		now = s.DB.Now()
	}
	location, _ := time.LoadLocation(model.ReportingTimezone)
	return now.In(location)
}

func reminderDue(now time.Time) bool {
	return now.Weekday() != time.Saturday && now.Weekday() != time.Sunday && now.Hour() == 8 && now.Minute() >= 16
}

func (s *AttendanceReminderService) checkAndSendReminders(ctx context.Context) {
	now := s.now()
	if !reminderDue(now) {
		return
	}
	pushEnabled := DesktopPublicKey() != ""
	if pushEnabled {
		users, err := s.DB.GetUsersNotClockInToday(ctx)
		if err != nil {
			log.Printf("attendance reminder: desktop recipients failed: %v", err)
		} else {
			ids := make([]string, 0, len(users))
			for _, user := range users {
				ids = append(ids, user.ID)
			}
			_, err = s.DB.Conn.ExecContext(ctx, `WITH due AS (
				UPDATE desktop_subscriptions d SET last_reminder=$1::date FROM sessions s
				WHERE d.session_id=s.id AND s.revoked_at IS NULL AND s.expires_at>now()
				AND s.user_id=ANY($2::uuid[]) AND last_reminder IS DISTINCT FROM $1::date RETURNING d.id
			) INSERT INTO desktop_deliveries(subscription_id,event_key,reminder_date)
			SELECT id,'attendance-'||$1::date::text,$1::date FROM due`, now.Format("2006-01-02"), ids)
			if err != nil {
				log.Printf("attendance reminder: desktop enqueue failed: %v", err)
			}
		}
	}
	if !email.Enabled() {
		return
	}

	date := now.Format("2006-01-02")
	for ctx.Err() == nil && reminderDue(s.now()) {
		user, err := s.DB.ClaimAttendanceEmail(ctx, date)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			log.Printf("attendance reminder: claim failed: %v", err)
			return
		}

		status := "failed_permanent"
		if email.ValidAddress(user.Email) {
			status = "sent"
			if err := s.SendEmail(ctx, user.Email, user.ID+"-"+date, user.Name, date); err != nil {
				var category string
				status, category = email.Failure(err)
				log.Printf("attendance reminder: user=%s status=%s category=%s", user.ID, status, category)
			}
		}
		if err := s.DB.FinishAttendanceEmail(ctx, date, user.ID, status); err != nil {
			log.Printf("attendance reminder: record delivery failed: %v", err)
			return
		}
	}
}

// Stop gracefully stops the reminder service
func (s *AttendanceReminderService) Stop() {
	// Ticker is already managed by Start() via context
}
