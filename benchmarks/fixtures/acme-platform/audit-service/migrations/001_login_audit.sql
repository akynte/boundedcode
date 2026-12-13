CREATE TABLE login_audit (
  user_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  ip INET,
  at BIGINT NOT NULL
);
