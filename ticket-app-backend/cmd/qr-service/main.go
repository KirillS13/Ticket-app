package main

import (
	qrpb "Ticket-app/pkg/pb/qr"
	"context"
	"fmt"
	"log"
	"net"

	"github.com/skip2/go-qrcode"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type QRService struct {
	qrpb.UnimplementedQRServiceServer
}

func (s *QRService) GenerateQR(ctx context.Context, req *qrpb.GenerateQRRequest) (*qrpb.GenerateQRResponse, error) {
	userID := req.GetUserId()
	eventID := req.GetEventName()
	bookingID := req.GetBookingId()
	seatInfo := req.GetSeatInfo()

	payload := fmt.Sprintf("%v,%v,%v,%v", userID, eventID, bookingID, seatInfo)
	pngBytes, err := qrcode.Encode(payload, qrcode.Medium, 256)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &qrpb.GenerateQRResponse{QrImage: pngBytes}, nil
}

func main() {
	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("failed to listen: %v", err)
	}

	srv := grpc.NewServer()
	qrpb.RegisterQRServiceServer(srv, &QRService{})
	log.Printf("server listening at %v", lis.Addr())
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("failed to serve: %v", err)
	}
}
