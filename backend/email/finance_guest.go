package email

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
)

func SendFinanceGuest(ctx context.Context, to, project, link string) error {
	if !Enabled() {
		return errors.New("email disabled")
	}
	from := os.Getenv("SMTP_FROM")
	body := fmt.Sprintf("Anda diundang untuk mengakses Finance App untuk proyek %s.\n\nBuka tautan ini untuk langsung masuk ke dashboard Finance App. Simpan tautan ini untuk masuk kembali. Tautan tetap berlaku sampai akses proyek Anda dicabut. Jangan teruskan tautan ini kepada orang lain.\n\n%s", project, link)
	message, err := alternativeMessage(from, to, rand.Text(), "finance-guest.local", "Akses Finance App – "+project, body)
	if err != nil {
		return err
	}
	port := os.Getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	return sendMessage(ctx, os.Getenv("SMTP_HOST"), port, from, to, message)
}
