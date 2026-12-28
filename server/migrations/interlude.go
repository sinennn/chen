package migrations

import (
	"context"
	"fmt"

	interlude "github.com/quinnn-labs/interlude-go"
)

// ApplyInterlude adds any backend columns that are missing from the imported
// project. Interlude's schema API is additive: it leaves existing columns and
// data untouched. The historical SQL files also contain Postgres-only indexes,
// policies, triggers, and a function; those are not executable through the
// Interlude table API and are not needed by the server's service-key queries.
func ApplyInterlude(ctx context.Context, client *interlude.Client) error {
	migrations := []struct {
		table   string
		columns []interlude.Column
	}{
		{"source_users", []interlude.Column{
			{Name: "email", Type: "text"},
			{Name: "username", Type: "text", Unique: true},
			{Name: "user_tag", Type: "text", Unique: true},
			{Name: "avatar_id", Type: "text"},
			{Name: "is_premium", Type: "boolean", NotNull: true, Default: false},
			{Name: "is_super_user", Type: "boolean", NotNull: true, Default: false},
			{Name: "theme_preference", Type: "text", NotNull: true, Default: "default"},
			{Name: "referral_code", Type: "text", Unique: true},
			{Name: "onboarding_completed_at", Type: "timestamptz"},
			{Name: "expo_push_token", Type: "text"},
		}},
		{"listening_activity", []interlude.Column{
			{Name: "user_id", Type: "uuid"}, {Name: "track_id", Type: "text"},
			{Name: "track_name", Type: "text"}, {Name: "artist", Type: "text"},
			{Name: "artist_name", Type: "text"}, {Name: "album_name", Type: "text"},
			{Name: "album_art_url", Type: "text"}, {Name: "spotify_url", Type: "text"},
			{Name: "preview_url", Type: "text"}, {Name: "platform", Type: "text"},
			{Name: "started_at", Type: "timestamptz"}, {Name: "ended_at", Type: "timestamptz"},
			{Name: "played_at", Type: "timestamptz"}, {Name: "progress_ms", Type: "integer"},
			{Name: "is_playing", Type: "boolean"},
		}},
		{"direct_messages", []interlude.Column{
			{Name: "sender_id", Type: "uuid"}, {Name: "recipient_id", Type: "uuid"},
			{Name: "content", Type: "text"}, {Name: "read_at", Type: "timestamptz"},
			{Name: "message_type", Type: "text", NotNull: true, Default: "text"},
			{Name: "audio_url", Type: "text"}, {Name: "audio_duration_ms", Type: "integer"},
			{Name: "track_metadata", Type: "jsonb"},
		}},
		{"notifications", []interlude.Column{
			{Name: "user_id", Type: "uuid"}, {Name: "actor_id", Type: "uuid"},
			{Name: "type", Type: "text"}, {Name: "title", Type: "text"},
			{Name: "body", Type: "text"}, {Name: "entity_id", Type: "uuid"},
			{Name: "metadata", Type: "jsonb"}, {Name: "read_at", Type: "timestamptz"},
		}},
		{"activity_comments", []interlude.Column{
			{Name: "activity_id", Type: "uuid"}, {Name: "user_id", Type: "uuid"},
			{Name: "content", Type: "text"}, {Name: "parent_comment_id", Type: "uuid"},
		}},
		{"activity_reactions", []interlude.Column{
			{Name: "activity_id", Type: "uuid"}, {Name: "user_id", Type: "uuid"},
			{Name: "reaction_type", Type: "text"},
		}},
		{"user_push_tokens", []interlude.Column{
			{Name: "user_id", Type: "uuid"}, {Name: "expo_push_token", Type: "text", NotNull: true, Unique: true},
			{Name: "platform", Type: "text", NotNull: true, Default: "unknown"},
			{Name: "device_id", Type: "text"}, {Name: "last_seen_at", Type: "timestamptz", NotNull: true},
		}},
		{"referral_completions", []interlude.Column{
			{Name: "referrer_user_id", Type: "uuid"}, {Name: "referred_user_id", Type: "uuid", Unique: true},
			{Name: "referral_code", Type: "text"}, {Name: "perk_key", Type: "text"},
			{Name: "completed_at", Type: "timestamptz"},
		}},
		{"friendships", []interlude.Column{
			{Name: "requester_id", Type: "uuid"}, {Name: "addressee_id", Type: "uuid"}, {Name: "status", Type: "text"},
		}},
		{"compatibility_scores", []interlude.Column{
			{Name: "user_id_1", Type: "uuid"}, {Name: "user_id_2", Type: "uuid"},
			{Name: "score", Type: "integer"}, {Name: "shared_artists", Type: "jsonb"},
			{Name: "last_calculated_at", Type: "timestamptz"},
		}},
		{"spotify_connections", []interlude.Column{
			{Name: "user_id", Type: "uuid", Unique: true}, {Name: "access_token", Type: "text"},
			{Name: "refresh_token", Type: "text"}, {Name: "expires_at", Type: "timestamptz"},
			{Name: "spotify_user_id", Type: "text"},
		}},
	}

	for _, migration := range migrations {
		added, err := client.Table(migration.table).Create(ctx, migration.columns)
		if err != nil {
			return fmt.Errorf("migrate Interlude table %s: %w", migration.table, err)
		}
		if len(added) > 0 {
			fmt.Printf("Interlude migration added %s.%v\n", migration.table, added)
		}
	}
	return nil
}
