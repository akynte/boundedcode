package events

// Topic names shared by all services.
const (
	TopicUserRegistered = "user.registered.v1"
	TopicUserLoggedIn   = "user.logged_in.v1"
	TopicPaymentCreated = "payment.created.v1"
)

// UserRegistered is published by auth-service when a new account is created.
type UserRegistered struct {
	UserID    string `json:"user_id"`
	Email     string `json:"email"`
	CreatedAt int64  `json:"created_at"`
}

// UserLoggedIn is published by auth-service after a successful login.
type UserLoggedIn struct {
	UserID    string `json:"user_id"`
	SessionID string `json:"session_id"`
	IP        string `json:"ip"`
	At        int64  `json:"at"`
}
