package notifier

import (
	"Ticket-app/internal/domain"
	qrpb "Ticket-app/pkg/pb/qr"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"mime/multipart"
	"net/smtp"
	"net/textproto"
	"time"
)

type TicketNotifier struct {
	qrClient qrpb.QRServiceClient
	smtpAddr string
	fromAddr string
}

func NewTicketNotifier(qrClient qrpb.QRServiceClient, smtpAddr, fromAddr string) *TicketNotifier {
	return &TicketNotifier{
		qrClient: qrClient,
		smtpAddr: smtpAddr,
		fromAddr: fromAddr,
	}
}

func (n *TicketNotifier) HandleTicketBooked(ctx context.Context, event domain.TicketBookedEvent) error {
	rpcContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := n.qrClient.GenerateQR(rpcContext, &qrpb.GenerateQRRequest{
		BookingId: event.BookingId,
		UserId:    event.UserId,
		SeatInfo:  event.SeatInfo,
		EventName: event.EventName,
	})
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	headers := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: Your ticket for %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%s\r\n\r\n",
		n.fromAddr, event.UserEmail, event.EventName, w.Boundary())
	buf.WriteString(headers)
	textHeader := make(textproto.MIMEHeader)
	textHeader.Set("Content-Type", "text/plain; charset=utf-8")
	textPart, err := w.CreatePart(textHeader)
	if err != nil {
		return fmt.Errorf("create part failed: %w", err)
	}
	bodyText := fmt.Sprintf("Booking #%d confirmed!\nEvent: %s\nSeat: %s\n\nYour QR ticket is attached.", event.BookingId, event.EventName, event.SeatInfo)
	if _, err := textPart.Write([]byte(bodyText)); err != nil {
		return fmt.Errorf("write text failed: %w", err)
	}
	imgHeader := make(textproto.MIMEHeader)
	imgHeader.Set("Content-Type", "image/png")
	imgHeader.Set("Content-Transfer-Encoding", "base64")
	imgHeader.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ticket-%d.png"`, event.BookingId))
	imgPart, err := w.CreatePart(imgHeader)
	if err != nil {
		return fmt.Errorf("create part failed: %w", err)
	}
	encodedQr := base64.StdEncoding.EncodeToString(resp.QrImage)
	if _, err := imgPart.Write([]byte(encodedQr)); err != nil {
		return fmt.Errorf("write qr failed: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("w close failed: %w", err)
	}
	if err := smtp.SendMail(n.smtpAddr, nil, n.fromAddr, []string{event.UserEmail}, buf.Bytes()); err != nil {
		return fmt.Errorf("send message failed: %w", err)
	}
	return nil
}
