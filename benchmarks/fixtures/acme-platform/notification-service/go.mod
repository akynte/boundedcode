module github.com/acme/notification-service

go 1.23

require (
	github.com/acme/events v0.0.0
	github.com/acme/kafkax v0.0.0
)

replace github.com/acme/events => ../events

replace github.com/acme/kafkax => ../kafkax
