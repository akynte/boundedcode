package main

import (
	"log"
	"net/http"
	"time"

	"github.com/acme/auth-service/internal/auth"
	"github.com/acme/auth-service/internal/httpapi"
	"github.com/acme/auth-service/internal/store"
	"github.com/acme/kafkax"
)

func main() {
	svc := auth.NewService(store.NewMemStore(), kafkax.NewMemProducer(), auth.HMACIssuer{Secret: []byte("dev"), TTL: time.Hour})
	srv := &httpapi.Server{Auth: svc}
	log.Fatal(http.ListenAndServe(":8081", srv.Routes()))
}
