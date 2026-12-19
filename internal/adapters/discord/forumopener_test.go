package discord_test

import (
	"fmt"
	"slices"
	"testing"

	"vacant/internal/adapters/discord"
	"vacant/internal/app"
	"vacant/internal/testkit"
)

func TestForumOpenerOpensTheForumByItsId(t *testing.T) {
	server := newTagServer(tagRecord{ID: "11", Name: "backend"})
	server.t = t
	srv := testkit.NewServer(t, server)
	client := clientFor(srv.URL)
	opener, err := discord.NewForumOpener(botID, client, client, client)
	if err != nil {
		t.Fatalf("NewForumOpener: %v", err)
	}

	inspector, tags, err := opener.OpenForum(fmt.Sprint(forumID))
	if err != nil || inspector == nil {
		t.Fatalf("OpenForum = %v, %v, %v; want an inspector and tags", inspector, tags, err)
	}

	got, err := tags.Tags(t.Context())
	if err != nil || !slices.Equal(got, []app.ForumTag{{Name: "backend"}}) {
		t.Fatalf("Tags = %v, %v; want the tags of the forum", got, err)
	}
}

func TestForumOpenerRefusesAnIdThatIsNotASnowflake(t *testing.T) {
	client := clientFor("http://127.0.0.1:1")
	opener, err := discord.NewForumOpener(botID, client, client, client)
	if err != nil {
		t.Fatalf("NewForumOpener: %v", err)
	}

	if inspector, tags, err := opener.OpenForum("not-an-id"); err == nil {
		t.Fatalf("OpenForum = %v, %v; want an error", inspector, tags)
	}
}

func TestForumOpenerNeedsItsClients(t *testing.T) {
	if opener, err := discord.NewForumOpener(botID, nil, nil, nil); err == nil {
		t.Fatalf("NewForumOpener = %v, want an error", opener)
	}
}
