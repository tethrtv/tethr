-- name: CalendarToken :one
UPDATE profiles SET calendar_token = coalesce(calendar_token, sqlc.arg(fresh)::text)
WHERE id = sqlc.arg(id)
RETURNING calendar_token::text;

-- name: ResetCalendarToken :one
UPDATE profiles SET calendar_token = sqlc.arg(fresh)::text
WHERE id = sqlc.arg(id)
RETURNING calendar_token::text;

-- name: ProfileByCalendarToken :one
SELECT id, name FROM profiles WHERE calendar_token = $1;
